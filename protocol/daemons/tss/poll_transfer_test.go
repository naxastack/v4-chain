package tss

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/cosmos/gogoproto/jsonpb"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/service"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func TestPollStopsImmediatelyAfterAdmittingWorker(t *testing.T) {
	// This is a scheduler-only fixture; the injected verifier does not exercise
	// chain/cryptographic authorization, which has separate real-node coverage.
	m := manifest.Manifest{Version: 1, NetworkID: [32]byte{1}, SessionID: [32]byte{1}, Operation: manifest.DKG, Attempt: 1, NextEpoch: 1, ProtocolVersion: "/naxa/tss/1.0.0", Limits: manifest.DefaultLimits()}
	m.Next.RequiredSigners = 2
	for i, name := range []string{"A", "B"} {
		id, e := store.InitIdentity(filepath.Join(t.TempDir(), "identity"))
		if e != nil {
			t.Fatal(e)
		}
		d := id.Descriptor()
		slot := uint16(i + 1)
		m.Next.Members = append(m.Next.Members, manifest.Member{NodeID: name, Slot: slot, PeerID: d.PeerID, IdentityPublic: d.IdentityPublic, Addresses: []string{fmt.Sprintf("/ip4/127.0.0.1/tcp/%d", 21000+i)}})
		m.Participants = append(m.Participants, manifest.RoleMember{NodeID: name, RouteSlot: slot, NextSlot: slot, NewReceiver: true})
	}
	raw, e := json.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = manifest.Decode(raw); e != nil {
		t.Fatal(e)
	}
	tasks := []types.TSSCeremony{{TaskId: bytes.Repeat([]byte{1}, 32), Sequence: 1, Status: "Authorized", Manifest: raw}, {TaskId: bytes.Repeat([]byte{2}, 32), Sequence: 2, Status: "Active", ActivationCertificate: []byte{1}}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		out := types.QueryTSSStateResponse{Height: 10, LastSequence: 2}
		if s := r.URL.Query().Get("task_id"); s != "" {
			id, _ := base64.StdEncoding.DecodeString(s)
			for _, task := range tasks {
				if bytes.Equal(id, task.TaskId) {
					out.Tasks = []types.TSSCeremony{task}
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if e := (&jsonpb.Marshaler{OrigName: true}).Marshal(w, &out); e != nil {
			t.Error(e)
		}
	}))
	defer server.Close()
	state, e := NewStateClient(server.URL)
	if e != nil {
		t.Fatal(e)
	}
	defer state.Close()
	discoveryHome := filepath.Join(t.TempDir(), "discovery")
	if _, e = store.InitIdentity(discoveryHome); e != nil {
		t.Fatal(e)
	}
	discovery, e := OpenDiscovery(discoveryHome)
	if e != nil {
		t.Fatal(e)
	}
	defer discovery.Close()
	for _, task := range tasks {
		if e = discovery.Append(task); e != nil {
			t.Fatal(e)
		}
	}
	executionHome := filepath.Join(t.TempDir(), "execution")
	if _, e = store.InitIdentity(executionHome); e != nil {
		t.Fatal(e)
	}
	execution, e := store.OpenJournal(executionHome, manifest.DefaultLimits())
	if e != nil {
		t.Fatal(e)
	}
	defer execution.Close()
	var old [32]byte
	copy(old[:], tasks[1].TaskId)
	if e = execution.ReserveSession(old, [32]byte{2}); e != nil {
		t.Fatal(e)
	}
	if e = execution.Finish(old, store.Completed, store.Summary{}); e != nil {
		t.Fatal(e)
	}
	f := ownedStoreRunner{make(chan struct{})}
	s, e := service.New(f, f)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	r := &Runtime{config: Config{Node: "A"}, state: state, discovery: discovery, execution: execution, service: s}
	if e = r.poll(context.Background()); e != nil {
		t.Fatal("historical reconciliation continued after store ownership transferred", e)
	}
	select {
	case <-f.entered:
	case <-time.After(time.Second):
		t.Fatal("worker not admitted")
	}
}

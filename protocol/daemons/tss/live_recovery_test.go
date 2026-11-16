package tss

import (
	"context"
	"encoding/hex"
	"testing"
	"time"

	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func (n *liveNetwork) waitTaskStatus(t *testing.T, id []byte, want string) types.TSSCeremony {
	t.Helper()
	reader, e := NewStateClient("http://127.0.0.1:" + n.nodes[0].api)
	if e != nil {
		t.Fatal(e)
	}
	defer reader.Close()
	deadline := time.Now().Add(65 * time.Second)
	for time.Now().Before(deadline) {
		state, e := reader.State(context.Background(), 0, id, 0)
		if e == nil && len(state.Tasks) == 1 && state.Tasks[0].Status == want {
			return state.Tasks[0]
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatal("task did not reach expected status", want, n.work)
	return types.TSSCeremony{}
}

func TestLiveGovernedTSSCancelRecovery(t *testing.T) {
	n := newLiveNetwork(t)
	_, cert, id, raw := prepareGovernedDKG(t, n)
	n.govern(t, 2, &types.MsgCancelTSSCeremony{Authority: n.authority(t), TaskId: id})
	cancelled := n.waitTaskStatus(t, id, "Cancelled")
	if len(cancelled.ActivationCertificate) != 0 {
		t.Fatal("cancelled task activated")
	}
	for _, node := range n.committee() {
		deadline := time.Now().Add(15 * time.Second)
		observed := false
		for time.Now().Before(deadline) {
			keys, e := keystore.Open(node.tssHome)
			if e != nil {
				time.Sleep(200 * time.Millisecond)
				continue
			}
			status, e := keys.Status(cert.Root.RootID)
			closeErr := keys.Close()
			if e != nil || closeErr != nil || status.State == keystore.Active {
				t.Fatal("cancelled preparation activated locally", e, closeErr)
			}
			observed = true
			break
		}
		if !observed {
			t.Fatal("cancelled worker did not release local store")
		}
	}
	// Governance executes at the end of voting. The recovery window starts in
	// the future, so it cannot expire or become invalid while votes are pending.
	from := uint64(n.height(n.nodes[0]) + 100)
	before := make(map[string]store.SessionRecord)
	for _, node := range n.committee() {
		j, e := store.OpenJournal(node.tssHome, manifest.DefaultLimits())
		if e != nil {
			t.Fatal(e)
		}
		record, found, e := j.FindSession(cert.Manifest.SessionID)
		closeErr := j.Close()
		if e != nil || closeErr != nil || !found || record.Status == store.Active {
			t.Fatal("cancelled SDK session still running", e, closeErr)
		}
		before[node.member.NodeId] = record
	}
	n.govern(t, 3, &types.MsgAuthorizeTSSRecovery{Authority: n.authority(t), TaskId: id, OriginalCertificate: raw, ValidFromHeight: from, ValidUntilHeight: from + 500})
	recovery := n.waitTaskStatus(t, id, "RecoveryAuthorized")
	if recovery.RecoveryFromHeight != from || recovery.RecoveryPriorStatus != "Cancelled" {
		t.Fatal("recovery changed original authorization")
	}
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) && uint64(n.height(n.nodes[0])) < from {
		time.Sleep(300 * time.Millisecond)
	}
	if uint64(n.height(n.nodes[0])) < from {
		t.Fatal("recovery window did not open")
	}
	t.Log("RECOVERY_ACTIVATION_TX", n.broadcast(n.nodes[0], "tx", "btcbridge", "submit-tss-activation", hex.EncodeToString(id), hex.EncodeToString(raw)))
	n.waitTaskStatus(t, id, "Active")
	n.waitLocalDKG(t, raw)
	for _, node := range n.committee() {
		j, e := store.OpenJournal(node.tssHome, manifest.DefaultLimits())
		if e != nil {
			t.Fatal(e)
		}
		record, found, e := j.FindSession(cert.Manifest.SessionID)
		closeErr := j.Close()
		if e != nil || closeErr != nil || !found || record != before[node.member.NodeId] {
			t.Fatal("recovery changed original SDK journal", e, closeErr)
		}
	}
	t.Logf("CANCEL_RECOVERY_PASS root=%x epoch=%d original_session=%x", cert.Root.RootID, cert.Root.Epoch, cert.Manifest.SessionID)
}

package tss

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/service"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/keeper"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"path/filepath"
	"testing"
)

type readinessState struct{ task types.TSSCeremony }

func (s readinessState) State(context.Context, uint64, []byte, int64) (*types.QueryTSSStateResponse, error) {
	return &types.QueryTSSStateResponse{Height: 10, Tasks: []types.TSSCeremony{s.task}}, nil
}

func TestMaintenanceMissingLocalEpochRejectedBeforeReservation(t *testing.T) {
	wallet := bytes.Repeat([]byte{9}, 32)
	chain := "readiness-test"
	home := filepath.Join(t.TempDir(), "A")
	next := types.TSSCommittee{Version: 2, WalletId: wallet, BitcoinGenesis: chaincfg.RegressionNetParams.GenesisHash[:], Algorithm: "secp256k1-schnorr", RequiredSigners: 2, Epoch: 2, RootId: bytes.Repeat([]byte{8}, 32), Status: "Candidate"}
	point, _ := hex.DecodeString("0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798")
	m := manifest.Manifest{Version: 1, NetworkID: keeper.TSSNetworkID(chain, next.BitcoinGenesis, wallet), SessionID: [32]byte{1}, Operation: manifest.Refresh, Attempt: 1, OldEpoch: 1, NextEpoch: 2, RootPoint: point, ChainCode: bytes.Repeat([]byte{1}, 32), ProtocolVersion: "/naxa/tss/1.0.0", Limits: manifest.DefaultLimits()}
	for i, name := range []string{"A", "B", "C"} {
		dir := home
		if i != 0 {
			dir = filepath.Join(t.TempDir(), name)
		}
		p, e := InitNode(dir, chain, wallet, name, uint32(i+1), fmt.Sprintf("/ip4/127.0.0.1/tcp/%d", 23000+i))
		if e != nil {
			t.Fatal(e)
		}
		next.Members = append(next.Members, p)
		member := manifest.Member{NodeID: p.NodeId, Slot: uint16(p.Slot), PeerID: p.PeerId, DKGAuthPublic: p.DkgAuthPublic, Addresses: p.Addresses}
		copy(member.IdentityPublic[:], p.IdentityPublic)
		m.Old.Members = append(m.Old.Members, member)
		m.Next.Members = append(m.Next.Members, member)
		m.Participants = append(m.Participants, manifest.RoleMember{NodeID: name, RouteSlot: uint16(i + 1), OldSlot: uint16(i + 1), NextSlot: uint16(i + 1), OldDealer: true, NewReceiver: true})
	}
	m.Old.RequiredSigners = 2
	m.Next.RequiredSigners = 2
	raw, e := json.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	task := types.TSSCeremony{TaskId: bytes.Repeat([]byte{7}, 32), Attempt: 1, SessionId: m.SessionID[:], WalletId: wallet, Operation: "Refresh", OldVersion: 1, Next: &next, Manifest: raw, ValidFromHeight: 1, ValidUntilHeight: 100}
	if e = keeper.VerifyTSSManifest(chain, task); e != nil {
		t.Fatal("invalid public test contract", e)
	}
	task.Sequence = 1
	task.Status = "Authorized"
	payload, e := task.Marshal()
	if e != nil {
		t.Fatal(e)
	}
	var id [32]byte
	copy(id[:], task.TaskId)
	runner := ProtocolRunner{Config: Config{Home: home, Node: "A", ChainID: chain}, State: readinessState{task}}
	request := service.Request{ID: id, Operation: manifest.Refresh, Payload: payload}
	if e = runner.Verify(context.Background(), request); e != nil {
		t.Fatal("public authorization depends on private readiness", e)
	}
	if e = runner.PrepareExecution(context.Background(), request); !errors.Is(e, ErrLocalRecoveryRequired) {
		t.Fatal("missing local epoch must wait without consuming SDK session", e)
	}
}

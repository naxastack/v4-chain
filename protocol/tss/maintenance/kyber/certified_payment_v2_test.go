package kyber

import (
	"bytes"
	"encoding/json"
	"github.com/btcsuite/btcd/chaincfg"
	btcwire "github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"github.com/taurusgroup/multi-party-sig/pkg/taproot"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
	"testing"
	"time"
)

type paymentContractStore map[string][]byte

func (m paymentContractStore) Get(k []byte) ([]byte, error) { return bytes.Clone(m[string(k)]), nil }
func (m paymentContractStore) Put(k, v []byte) error        { m[string(k)] = bytes.Clone(v); return nil }
func (m paymentContractStore) Delete(k []byte) error        { delete(m, string(k)); return nil }

// This unit fixture begins with synthetic shares, then runs the actual Reshare
// protocol replacing C with D. It does not stand in for a real chain permit.
func TestResharedPaymentV2CompleteMultiInput(t *testing.T) {
	initial, configs := bridgeFixture(t)
	transition, initial, auth := driverManifest(t, initial, []int{0, 1, 3}, 2, []int{0, 1, 2})
	configs, current := runDrivers(t, transition, initial, auth, configs, true)
	if current.Epoch != 2 || current.RootPoint != initial.RootPoint {
		t.Fatal("reshare changed root")
	}
	r := redemption.Request{ChainID: "naxa-reshare-sign-unit", Genesis: *chaincfg.RegressionNetParams.GenesisHash, Owner: "unit-only", Script: append([]byte{0x51, 32}, bytes.Repeat([]byte{9}, 32)...), GrossSat: 10000, MinReceiveSat: 8000, MaxFeeSat: 1000, Policy: redemption.DefaultPolicy(), PolicyVersion: 1, CreatedHeight: 1, State: redemption.Locked}
	r.Policy.Enabled = true
	r.ClientID[0] = 1
	r.ID = redemption.RequestID(r)
	in := []redemption.UTXO{}
	for i := 0; i < 2; i++ {
		path := []uint32{0, uint32(i + 1)}
		derived, e := bitcoin.DerivePath(bitcoin.PublicRoot{Point: current.RootPoint, ChainCode: current.ChainCode}, path)
		if e != nil {
			t.Fatal(e)
		}
		out, e := bitcoin.BuildOutput(derived)
		if e != nil {
			t.Fatal(e)
		}
		u := redemption.UTXO{AmountSat: 9000, Script: out.Script, RootID: current.RootID, WalletID: [32]byte{3}, CommitteeHash: [32]byte{4}, Epoch: current.Epoch, Path: path}
		u.Outpoint.Genesis = r.Genesis
		u.Outpoint.TxID[0] = byte(i + 1)
		u.Ref.Genesis = r.Genesis
		u.Ref.TxID = u.Outpoint.TxID
		u.Ref.BlockHash[0] = 5
		in = append(in, u)
	}
	p, e := redemption.BuildUnsignedPlan(r, in, 1, 2)
	if e != nil {
		t.Fatal(e)
	}
	memory := paymentContractStore{}
	if _, _, e = redemption.CreateLocked(memory, r, func() error { return nil }); e != nil {
		t.Fatal(e)
	}
	if e = redemption.ReservePlan(memory, r.ID, p); e != nil {
		t.Fatal(e)
	}
	permit, e := redemption.Authorize(memory, r.ID, p.ID, 2, 3)
	if e != nil {
		t.Fatal(e)
	}
	attempt, e := redemption.StartSignAttempt(memory, r.ID, []uint16{1, 3}, 3, func(s uint16) bool { return s <= 3 })
	if e != nil {
		t.Fatal(e)
	}
	contract, _, e := redemption.ValidateAuthorizedContract(memory, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	var tx btcwire.MsgTx
	if e = tx.Deserialize(bytes.NewReader(p.UnsignedTx)); e != nil {
		t.Fatal(e)
	}
	for input := range in {
		payment := bitcoin.PaymentV2{Version: 2, Contract: contract, Permit: permit, Attempt: attempt, InputIndex: uint32(input)}
		raw, e := bitcoin.EncodePaymentV2(payment)
		if e != nil {
			t.Fatal(e)
		}
		digest, e := redemption.InputDigest(contract, uint32(input))
		if e != nil {
			t.Fatal(e)
		}
		m := manifest.Manifest{Version: 1, NetworkID: current.NetworkID, SessionID: attempt.SessionIDs[input], Operation: manifest.Sign, Attempt: 1, Old: current.Committee, Next: current.Committee, OldEpoch: current.Epoch, NextEpoch: current.Epoch, RootPoint: current.RootPoint[:], ChainCode: current.ChainCode[:], Signers: []uint16{1, 3}, Path: in[input].Path, MessageDigest: digest[:], Payment: raw, ProtocolVersion: tss.TransportProtocolID, Limits: manifest.DefaultLimits()}
		m.Participants = []manifest.RoleMember{{RouteSlot: 1, NodeID: m.Old.Members[0].NodeID, OldDealer: true, OldSlot: 1}, {RouteSlot: 2, NodeID: m.Old.Members[2].NodeID, OldDealer: true, OldSlot: 3}}
		sig := runPaymentV2Handlers(t, m, configs, current.RootID)
		tx.TxIn[input].Witness = btcwire.TxWitness{sig}
	}
	var raw bytes.Buffer
	if e = tx.Serialize(&raw); e != nil {
		t.Fatal(e)
	}
	if _, e = redemption.VerifySignedTransaction(contract, raw.Bytes()); e != nil {
		t.Fatal("reshared multi-input script failure", e)
	}
}
func runPaymentV2Handlers(t *testing.T, m manifest.Manifest, configs []*frost.Config, root [32]byte) []byte {
	t.Helper()
	handlers := map[party.ID]*protocol.MultiHandler{}
	for route, slot := range m.Signers {
		h, _, _, e := adapter.NewSigningSession(m, uint16(route+1), configs[slot-1], root)
		if e != nil {
			t.Fatal(e)
		}
		handlers[configs[slot-1].ID] = h
		t.Cleanup(h.Stop)
	}
	closed := map[party.ID]bool{}
	deadline := time.Now().Add(10 * time.Second)
	for len(closed) < len(handlers) {
		if time.Now().After(deadline) {
			t.Fatal("reshared v2 signing timeout")
		}
		progress := false
		for id, h := range handlers {
			if closed[id] {
				continue
			}
			select {
			case message, ok := <-h.Listen():
				progress = true
				if !ok {
					closed[id] = true
					continue
				}
				for target, other := range handlers {
					if target != id && (message.To == "" || message.To == target) {
						other.Accept(message)
					}
				}
			default:
			}
		}
		if !progress {
			time.Sleep(time.Millisecond)
		}
	}
	var signature []byte
	for _, h := range handlers {
		result, e := h.Result()
		h.Stop()
		if e != nil {
			t.Fatal(e)
		}
		sig, ok := result.(taproot.Signature)
		if !ok {
			b, _ := json.Marshal(result)
			t.Fatal("unexpected signing result", len(b))
		}
		if signature != nil && !bytes.Equal(signature, sig) {
			t.Fatal("reshared signer disagreement")
		}
		signature = bytes.Clone(sig)
	}
	return signature
}

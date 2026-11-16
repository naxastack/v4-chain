package tss

import (
	"bytes"
	"context"
	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/tss/authorization"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/service"
	"testing"
	"time"
)

func signedRecoveryView(t *testing.T) (signingJob, authorization.View) {
	t.Helper()
	policy := redemption.DefaultPolicy()
	policy.Enabled = true
	req := redemption.Request{ChainID: "naxa-test", Genesis: *chaincfg.RegressionNetParams.GenesisHash, Owner: "owner", GrossSat: 10000, MinReceiveSat: 8000, MaxFeeSat: 1000, Script: append([]byte{0x51, 32}, bytes.Repeat([]byte{2}, 32)...), Policy: policy, PolicyVersion: 1, CreatedHeight: 1, State: redemption.Locked}
	req.ClientID[0] = 1
	req.ID = redemption.RequestID(req)
	key, _ := btcec.PrivKeyFromBytes(bytes.Repeat([]byte{7}, 32))
	script, err := txscript.PayToTaprootScript(txscript.ComputeTaprootKeyNoScript(key.PubKey()))
	if err != nil {
		t.Fatal(err)
	}
	u := redemption.UTXO{AmountSat: 15000, Script: script, Path: []uint32{0, 1}, Epoch: 1}
	u.Outpoint = classification.Outpoint{Genesis: req.Genesis, Vout: 1}
	u.Outpoint.TxID[0] = 1
	u.CommitteeHash[0] = 4
	u.Ref.Genesis = req.Genesis
	u.Ref.TxID = u.Outpoint.TxID
	u.Ref.BlockHash[0] = 5
	u.RootID[0] = 2
	u.WalletID[0] = 3
	plan, err := redemption.BuildUnsignedPlan(req, []redemption.UTXO{u}, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	var tx wire.MsgTx
	if err = tx.Deserialize(bytes.NewReader(plan.UnsignedTx)); err != nil {
		t.Fatal(err)
	}
	fetch := txscript.NewMultiPrevOutFetcher(nil)
	fetch.AddPrevOut(wire.OutPoint{Hash: u.Outpoint.TxID, Index: u.Outpoint.Vout}, wire.NewTxOut(int64(u.AmountSat), u.Script))
	digest, err := txscript.CalcTaprootSignatureHash(txscript.NewTxSigHashes(&tx, fetch), txscript.SigHashDefault, &tx, 0, fetch)
	if err != nil {
		t.Fatal(err)
	}
	signature, err := schnorr.Sign(txscript.TweakTaprootPrivKey(*key, nil), digest)
	if err != nil {
		t.Fatal(err)
	}
	tx.TxIn[0].Witness = wire.TxWitness{signature.Serialize()}
	var raw bytes.Buffer
	if err = tx.Serialize(&raw); err != nil {
		t.Fatal(err)
	}
	req.State = redemption.Signed
	req.Revision = plan.Revision
	plan.State = redemption.Signed
	contract := redemption.SigningContract{Version: 2, Request: req, Plan: plan}
	checked, err := redemption.VerifySignedTransaction(contract, raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	q := signingJob{RequestID: req.ID, PermitID: [32]byte{9}, Attempt: 1}
	// The real keeper returns Signed before filling the active attempt/public
	// fields. A verified terminal signature, not an executable attempt, is the
	// authority to acknowledge this historical job's diagnostic.
	view := authorization.View{ChainID: req.ChainID, Genesis: [32]byte{3}, CommitID: [32]byte{4}, Height: 20, Contract: contract, Permit: redemption.SignPermit{ID: q.PermitID, RequestID: req.ID, PlanID: plan.ID}}
	view.Signed = &redemption.SignedWithdrawal{PermitID: q.PermitID, PlanID: plan.ID, SignedTx: raw.Bytes(), TxID: checked.TxID, WTxID: checked.WTxID, AcceptedHeight: 10}
	return q, view
}

func TestSigningCompletedJobRecoversOnlyFromVerifiedCommittedResult(t *testing.T) {
	for _, kind := range []string{"valid", "missing", "bad_signature", "wrong_permit", "wrong_domain", "future_height", "other_failure"} {
		t.Run(kind, func(t *testing.T) {
			q, view := signedRecoveryView(t)
			switch kind {
			case "missing":
				view.Signed = nil
			case "bad_signature":
				view.Signed.SignedTx[len(view.Signed.SignedTx)-5] ^= 1
			case "wrong_permit":
				view.Signed.PermitID[0] ^= 1
			case "wrong_domain":
				view.ChainID = "another"
			case "future_height":
				view.Signed.AcceptedHeight = 21
			}
			failure := reportFailure{}
			s, err := service.NewWithSigning(failure, failure, failure, failure)
			if err != nil {
				t.Fatal(err)
			}
			if err = s.Start(context.Background()); err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			id := signingJobID(q)
			if kind == "other_failure" {
				id[0] ^= 1
			}
			if err = s.Submit(context.Background(), service.Request{ID: id, Operation: manifest.Sign, Payload: []byte{1}}); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(time.Second)
			for !s.Failed() && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			if !s.Failed() {
				t.Fatal("failure not exercised")
			}
			reader := &rejectedSigningReader{view: view}
			r := &Runtime{service: s, lastSigning: &q, signing: &SigningRunner{Config: Config{Enabled: true, SigningEnabled: true, ChainID: "naxa-test", GenesisID: [32]byte{3}}, State: reader}}
			err = r.reconcileSigningResult(context.Background())
			if kind == "valid" {
				if err != nil || s.Failed() || r.lastSigning != nil {
					t.Fatal("verified completed job remained failed", err)
				}
			} else if !s.Failed() {
				t.Fatal("unproven or unrelated failure hidden", kind, err)
			}
		})
	}
}

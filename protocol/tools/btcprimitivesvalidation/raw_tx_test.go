package btcprimitivesvalidation

import (
	"bytes"
	"testing"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
)

func transactionFixture() *wire.MsgTx {
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: chainhash.Hash{1}}, []byte{0x51, 0x51, 0x51, 0x51}, nil))
	tx.AddTxOut(wire.NewTxOut(1000, nil))
	return tx
}

func serializeTransaction(t *testing.T, tx *wire.MsgTx) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := tx.Serialize(&out); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestExactRawTransactionRequirements(t *testing.T) {
	raw := serializeTransaction(t, transactionFixture())
	if len(raw) != 64 {
		t.Fatalf("fixture length %d; want 64", len(raw))
	}
	if tx, err := parseCandidateTransaction(raw); err != nil || tx.TxOut[0].Value != 1000 {
		t.Fatalf("valid structural fixture: %v", err)
	}
	oversized := transactionFixture()
	oversized.TxIn[0].SignatureScript = make([]byte, 100*1024)
	negative := transactionFixture()
	negative.TxOut[0].Value = -1
	overSupply := transactionFixture()
	overSupply.TxOut[0].Value = 21_000_000*100_000_000 + 1
	for _, tc := range []struct {
		name string
		raw  []byte
	}{
		{"trailing-byte", append(append([]byte{}, raw...), 0)},
		{"truncated", raw[:len(raw)-1]},
		{"empty", nil},
		{"oversized", serializeTransaction(t, oversized)},
		{"negative-output", serializeTransaction(t, negative)},
		{"over-bitcoin-supply", serializeTransaction(t, overSupply)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseCandidateTransaction(tc.raw); err == nil {
				t.Fatal("invalid transaction candidate accepted")
			}
		})
	}
}

func TestTransactionIDAndWitnessScope(t *testing.T) {
	a := transactionFixture()
	a.TxIn[0].Witness = wire.TxWitness{[]byte{1}}
	b := a.Copy()
	b.TxIn[0].Witness[0] = []byte{2}
	parsedA, err := parseCandidateTransaction(serializeTransaction(t, a))
	if err != nil {
		t.Fatal(err)
	}
	parsedB, err := parseCandidateTransaction(serializeTransaction(t, b))
	if err != nil {
		t.Fatal(err)
	}
	if parsedA.TxHash() != parsedB.TxHash() || parsedA.WitnessHash() == parsedB.WitnessHash() {
		t.Fatal("txid/witness distinction lost")
	}
	sibling := chainhash.DoubleHashH([]byte("fixture sibling"))
	leaf := parsedA.TxHash()
	root := blockchain.HashMerkleBranches(&leaf, &sibling)
	if !candidateMerklePath(parsedA.TxHash(), []chainhash.Hash{sibling}, 0, root) || !candidateMerklePath(parsedB.TxHash(), []chainhash.Hash{sibling}, 0, root) {
		t.Fatal("witness-only change unexpectedly changed txid inclusion")
	}
	parsedB.TxOut[0].Value++
	if candidateMerklePath(parsedB.TxHash(), []chainhash.Hash{sibling}, 0, root) {
		t.Fatal("modified output retained inclusion")
	}
}

func TestTransactionLeafDomainBoundary(t *testing.T) {
	// This synthetic root is NOT a real mined header or a forgery against one.
	// It demonstrates that hash membership alone does not carry a node/leaf tag.
	raw := serializeTransaction(t, transactionFixture())
	tx, err := parseCandidateTransaction(raw)
	if err != nil || len(raw) != 64 {
		t.Fatalf("64-byte structural fixture: %v", err)
	}
	var left, right chainhash.Hash
	copy(left[:], raw[:32])
	copy(right[:], raw[32:])
	internal := blockchain.HashMerkleBranches(&left, &right)
	if internal != tx.TxHash() {
		t.Fatal("expected 64-byte node/transaction hash equality")
	}
	sibling := chainhash.DoubleHashH([]byte("fixture sibling"))
	root := blockchain.HashMerkleBranches(&internal, &sibling)
	if !candidateMerklePath(tx.TxHash(), []chainhash.Hash{sibling}, 0, root) {
		t.Fatal("expected hash-domain limitation not reproduced")
	}
	t.Log("structural sanity plus hash membership is not full transaction validity or unique leaf-position authentication")
}

package tssvalidation

import (
	"encoding/hex"
	"testing"

	"github.com/btcsuite/btcd/btcec/v2/schnorr"
)

// Bitcoin BIPs bip-0340/test-vectors.csv, vector 0, Git blob
// 672339129a844a060591bb22f444158ff45438ed;
// file SHA256 34c9d1d9c3a88d524bc80778540dc43f8306ec249a7485293063c376db851c2d.
// Public verification material only; no reference private key is imported.
func TestBIP340VectorZero(t *testing.T) {
	pkBytes, _ := hex.DecodeString("F9308A019258C31049344F85F89D5229B531C845836F99B08601F113BCE036F9")
	sigBytes, _ := hex.DecodeString("E907831F80848D1069A5371B402410364BDF1C5F8307B0084C55F1CE2DCA821525F66A4A85EA8B71E482A74F382D2CE5EBEEE8FDB2172F477DF4900D310536C0")
	pk, e := schnorr.ParsePubKey(pkBytes)
	if e != nil {
		t.Fatal(e)
	}
	sig, e := schnorr.ParseSignature(sigBytes)
	if e != nil {
		t.Fatal(e)
	}
	msg := make([]byte, 32)
	if !sig.Verify(msg, pk) {
		t.Fatal("standard vector rejected")
	}
	msg[0] = 1
	if sig.Verify(msg, pk) {
		t.Fatal("wrong message accepted")
	}
}

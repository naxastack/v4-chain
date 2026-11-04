package tssvalidation

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
)

func TestOfflinePublicEvidence(t *testing.T) {
	r, e := RunOffline(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Results) != 8 {
		t.Fatal("wrong case count")
	}
	expectedEpoch := []uint64{0, 1, 2, 1, 1, 0, 1, 2}
	for i, result := range r.Results {
		members := 3
		if i == 6 {
			members = 4
		}
		subsets := members * (members - 1) / 2
		if result.Epoch != expectedEpoch[i] || result.PublicRoot != r.Results[0].PublicRoot || result.ChainCode != r.Results[0].ChainCode || !reflect.DeepEqual(result.Addresses, r.Results[0].Addresses) || len(result.Addresses) != 10 || len(result.Members) != members || len(result.VerificationShares) != members || len(result.Proofs) != 10*subsets || result.Signatures != 10*subsets {
			t.Fatal("public receipt invariant")
		}
		paths := map[string]int{}
		for _, proof := range result.Proofs {
			if len(proof.Signers) != 2 || proof.Signers[0] == proof.Signers[1] {
				t.Fatal("wrong signer subset")
			}
			for _, id := range proof.Signers {
				if _, ok := result.VerificationShares[id]; !ok {
					t.Fatal("nonmember receipt")
				}
			}
			key, e := hex.DecodeString(proof.OutputKey)
			if e != nil {
				t.Fatal(e)
			}
			pk, e := schnorr.ParsePubKey(key)
			if e != nil {
				t.Fatal(e)
			}
			signature, e := hex.DecodeString(proof.Signature)
			if e != nil {
				t.Fatal(e)
			}
			sig, e := schnorr.ParseSignature(signature)
			if e != nil {
				t.Fatal(e)
			}
			message, e := hex.DecodeString(proof.Message)
			if e != nil || !sig.Verify(message, pk) {
				t.Fatal("receipt signature mismatch")
			}
			pathBytes, _ := json.Marshal(proof.Path)
			paths[string(pathBytes)]++
			slot := -1
			for j, p := range demoPaths() {
				if reflect.DeepEqual(p, proof.Path) {
					slot = j
				}
			}
			if slot < 0 {
				t.Fatal("unexpected path")
			}
			address, e := btcutil.NewAddressTaproot(key, &chaincfg.RegressionNetParams)
			if e != nil || address.EncodeAddress() != result.Addresses[slot] {
				t.Fatal("receipt address mismatch")
			}
		}
		for _, path := range demoPaths() {
			encoded, _ := json.Marshal(path)
			if paths[string(encoded)] != subsets {
				t.Fatal("subset/path coverage")
			}
		}
	}
	for _, i := range []int{1, 2} {
		if reflect.DeepEqual(r.Results[i-1].VerificationShares, r.Results[i].VerificationShares) {
			t.Fatal("refresh public shares unchanged")
		}
	}
	if !reflect.DeepEqual(r.Results[0].VerificationShares, r.Results[5].VerificationShares) {
		t.Fatal("legacy state changed")
	}
	raw, e := json.Marshal(r)
	if e != nil {
		t.Fatal(e)
	}
	for _, field := range [][]byte{[]byte(`"PrivateShare":`), []byte(`"nonce":`), []byte(`"Delta":`), []byte(`"Sigma":`)} {
		if bytes.Contains(raw, field) {
			t.Fatal("secret report field")
		}
	}
}

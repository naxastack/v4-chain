package evidence

import (
	"bytes"
	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"testing"
)

func TestCandidateRequestOwnsRawBytesAndMerklePath(t *testing.T) {
	req, h, cfg := fixture(t)
	sibling := chainhash.Hash{8}
	head := h[req.BlockHash]
	head.MerkleRoot = blockchain.HashMerkleBranches(&head.MerkleRoot, &sibling)
	h[req.BlockHash] = head
	req.Siblings = []chainhash.Hash{sibling}
	candidate, e := Verify(req, h, cfg)
	if e != nil {
		t.Fatal(e)
	}
	first := candidate.Request()
	first.RawTx[0] ^= 1
	first.Siblings[0][0] ^= 1
	first.Genesis[0] ^= 1
	second := candidate.Request()
	if !bytes.Equal(second.RawTx, req.RawTx) || second.Siblings[0] != sibling || second.Genesis != cfg.Genesis {
		t.Fatal("audit request aliases candidate")
	}
}

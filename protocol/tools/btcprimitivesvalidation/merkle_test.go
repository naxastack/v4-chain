package btcprimitivesvalidation

// The upstreamMerklePath function below is adapted from Summa's
// VerifyHash256Merkle at commit fb2a61e7a941d421ae833789d97ed10d2ad79cfe,
// golang/btcspv/bitcoin_spv.go (Apache-2.0). The original license is retained
// in testdata/summa/LICENSE.txt. Changes: btcd hash type and hash primitive;
// no Cosmos SDK import. This is a TEST-ONLY comparison, not production code.

import (
	"bytes"
	"testing"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
)

func upstreamMerklePath(proof []byte, index uint32) bool {
	var current chainhash.Hash
	idx := index
	proofLength := len(proof)
	if proofLength%32 != 0 {
		return false
	}
	if proofLength == 32 {
		return true
	}
	if proofLength == 64 {
		return false
	}
	root := proof[proofLength-32:]
	copy(current[:], proof[:32:32])
	numSteps := (proofLength / 32) - 1
	for i := 1; i < numSteps; i++ {
		var next chainhash.Hash
		copy(next[:], proof[i*32:i*32+32])
		if idx%2 == 1 {
			current = blockchain.HashMerkleBranches(&next, &current)
		} else {
			current = blockchain.HashMerkleBranches(&current, &next)
		}
		idx >>= 1
	}
	return bytes.Equal(current[:], root)
}

// Candidate shape guards do NOT authenticate a block's transaction count or
// resolve Bitcoin's odd-leaf position alias. This function verifies hashes only.
func candidateMerklePath(leaf chainhash.Hash, siblings []chainhash.Hash, index uint32, root chainhash.Hash) bool {
	if len(siblings) > 32 || (len(siblings) < 32 && uint64(index)>>uint(len(siblings)) != 0) {
		return false
	}
	if len(siblings) == 0 {
		return index == 0 && leaf == root
	}
	proof := append([]byte{}, leaf[:]...)
	for _, sibling := range siblings {
		proof = append(proof, sibling[:]...)
	}
	proof = append(proof, root[:]...)
	return upstreamMerklePath(proof, index)
}

// Use btcd's complete tree as the independent branch source, not the verifier.
func fixtureBranch(t *testing.T, block *btcutil.Block, index int) []chainhash.Hash {
	t.Helper()
	tree := blockchain.BuildMerkleTreeStore(block.Transactions(), false)
	width, offset := (len(tree)+1)/2, 0
	var branch []chainhash.Hash
	for width > 1 {
		sibling := tree[offset+(index^1)]
		if sibling == nil {
			sibling = tree[offset+index]
		}
		if sibling == nil {
			t.Fatal("unexpected empty fixture tree node")
		}
		branch = append(branch, *sibling)
		offset += width
		width /= 2
		index /= 2
	}
	return branch
}

func oddHistoricalBlock(t *testing.T) *btcutil.Block {
	t.Helper()
	for _, block := range historicalBlocks(t) {
		if count := len(block.Transactions()); count >= 3 && count%2 == 1 {
			t.Logf("odd historical fixture block=%s transactions=%d", block.Hash(), count)
			return block
		}
	}
	t.Fatal("historical fixture has no nontrivial odd tree")
	return nil
}

func TestHistoricalMerkleBranches(t *testing.T) {
	block := oddHistoricalBlock(t)
	root := block.MsgBlock().Header.MerkleRoot
	for index, tx := range block.Transactions() {
		branch := fixtureBranch(t, block, index)
		if !candidateMerklePath(*tx.Hash(), branch, uint32(index), root) {
			t.Fatalf("valid index %d rejected", index)
		}
		bad := append([]chainhash.Hash{}, branch...)
		bad[0][0] ^= 1
		if candidateMerklePath(*tx.Hash(), bad, uint32(index), root) {
			t.Fatalf("modified sibling at %d accepted", index)
		}
		wrongLeaf, wrongRoot := *tx.Hash(), root
		wrongLeaf[0] ^= 1
		wrongRoot[0] ^= 1
		if candidateMerklePath(wrongLeaf, branch, uint32(index), root) || candidateMerklePath(*tx.Hash(), branch, uint32(index), wrongRoot) {
			t.Fatalf("modified leaf/root at %d accepted", index)
		}
		if candidateMerklePath(*tx.Hash(), branch[:len(branch)-1], uint32(index), root) || candidateMerklePath(*tx.Hash(), append(append([]chainhash.Hash{}, branch...), chainhash.Hash{}), uint32(index), root) {
			t.Fatalf("missing/extra proof level at %d accepted", index)
		}
	}
}

func TestMerkleShapeGuards(t *testing.T) {
	leaf := chainhash.DoubleHashH([]byte("leaf"))
	sibling := chainhash.DoubleHashH([]byte("sibling"))
	root := blockchain.HashMerkleBranches(&leaf, &sibling)
	if !candidateMerklePath(leaf, []chainhash.Hash{sibling}, 0, root) {
		t.Fatal("valid two-leaf fixture rejected")
	}
	if candidateMerklePath(leaf, []chainhash.Hash{sibling}, 2, root) {
		t.Fatal("unconsumed high index bit accepted")
	}
	if candidateMerklePath(leaf, []chainhash.Hash{sibling}, 1, root) {
		t.Fatal("wrong left/right orientation accepted")
	}
	if !candidateMerklePath(leaf, nil, 0, leaf) || candidateMerklePath(leaf, nil, 1, leaf) {
		t.Fatal("invalid single-leaf handling")
	}
	if candidateMerklePath(leaf, make([]chainhash.Hash, 33), 0, root) {
		t.Fatal("oversized branch accepted")
	}
}

func TestUpstreamIndexAndOddLeafLimitations(t *testing.T) {
	leaf := chainhash.DoubleHashH([]byte("leaf"))
	sibling := chainhash.DoubleHashH([]byte("sibling"))
	root := blockchain.HashMerkleBranches(&leaf, &sibling)
	proof := append(append(append([]byte{}, leaf[:]...), sibling[:]...), root[:]...)
	if !upstreamMerklePath(proof, 0) || !upstreamMerklePath(proof, 2) {
		t.Fatal("expected upstream high-bit alias not reproduced")
	}
	block := oddHistoricalBlock(t)
	index := len(block.Transactions()) - 1
	branch := fixtureBranch(t, block, index)
	leaf = *block.Transactions()[index].Hash()
	root = block.MsgBlock().Header.MerkleRoot
	if !candidateMerklePath(leaf, branch, uint32(index), root) || !candidateMerklePath(leaf, branch, uint32(index+1), root) {
		t.Fatal("expected odd-leaf adjacent position alias not reproduced")
	}
	t.Log("shape guards reject excess bits but do not prove exact transaction position")
}

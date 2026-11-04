package admission

import (
	"bytes"
	"errors"
	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/blockwire"
)

// BindCompleteBlock checks actual non-witness leaves, not script/UTXO validity.
// The caller must independently authenticate the expected header on its chain.
func BindCompleteBlock(raw []byte, expected Hash, needs []Need) ([]Binding, error) {
	good, rejected, err := BindCompleteBlockPartial(raw, expected, needs)
	if err != nil {
		return nil, err
	}
	if len(rejected) > 0 {
		return nil, errors.New("actual transaction mismatch")
	}
	return good, nil
}

// BindCompleteBlockPartial isolates bad demands without weakening whole-block
// validation. It never expands input, output or witness vectors into objects.
func BindCompleteBlockPartial(raw []byte, expected Hash, needs []Need) (good []Binding, rejected []Ref, err error) {
	if len(raw) < 81 || len(raw) > blockwire.MaxBlockBytes || len(needs) > 128 {
		return nil, nil, errors.New("block binding budget")
	}
	var header wire.BlockHeader
	if e := header.Deserialize(bytes.NewReader(raw[:80])); e != nil || Hash(header.BlockHash()) != expected {
		return nil, nil, errors.New("invalid complete block header")
	}
	wanted := make(map[uint32]bool, len(needs))
	for _, n := range needs {
		if n.Ref.Block == expected {
			wanted[n.Ref.Index] = true
		}
	}
	targets := make(map[uint32]blockwire.Transaction, len(needs))
	seen := make(map[chainhash.Hash]struct{})
	var leaves []chainhash.Hash
	_, count, e := blockwire.Scan(raw, func(tx blockwire.Transaction) error {
		if _, ok := seen[tx.ID]; ok {
			return errors.New("ambiguous duplicate transaction")
		}
		seen[tx.ID] = struct{}{}
		leaves = append(leaves, tx.ID)
		if wanted[tx.Index] {
			targets[tx.Index] = tx
		}
		return nil
	})
	if e != nil {
		return nil, nil, e
	}
	for len(leaves) > 1 {
		length := (len(leaves) + 1) / 2
		for i := 0; i < len(leaves); i += 2 {
			right := leaves[i]
			if i+1 < len(leaves) {
				right = leaves[i+1]
				if leaves[i] == right {
					return nil, nil, errors.New("mutated merkle tree")
				}
			}
			leaves[i/2] = blockchain.HashMerkleBranches(&leaves[i], &right)
		}
		leaves = leaves[:length]
	}
	if leaves[0] != header.MerkleRoot {
		return nil, nil, errors.New("wrong block merkle root")
	}
	result := make([]Binding, 0, len(needs))
	for _, n := range needs {
		tx, ok := targets[n.Ref.Index]
		if !ok || n.Ref.Block != expected || Hash(tx.ID) != n.Ref.TxID || tx.Size != n.Size || tx.Digest != n.Digest {
			rejected = append(rejected, n.Ref)
			continue
		}
		result = append(result, Binding{Need: n, ActualIndex: n.Ref.Index, TxCount: count})
	}
	return result, rejected, nil
}

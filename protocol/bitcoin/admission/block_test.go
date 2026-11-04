package admission

import (
	"bytes"
	"crypto/sha256"
	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/wire"
	"testing"
)

func TestCompleteBlockBindings(t *testing.T) {
	block := wire.MsgBlock{}
	for i := 0; i < 3; i++ {
		tx := wire.NewMsgTx(2)
		tx.AddTxIn(&wire.TxIn{Sequence: uint32(i)})
		tx.AddTxOut(&wire.TxOut{Value: 1000 + int64(i), PkScript: []byte{0x51}})
		block.AddTransaction(tx)
	}
	a, b, c := block.Transactions[0].TxHash(), block.Transactions[1].TxHash(), block.Transactions[2].TxHash()
	left, right := blockchain.HashMerkleBranches(&a, &b), blockchain.HashMerkleBranches(&c, &c)
	block.Header.MerkleRoot = blockchain.HashMerkleBranches(&left, &right)
	var raw, txraw bytes.Buffer
	block.Serialize(&raw)
	block.Transactions[2].SerializeNoWitness(&txraw)
	need := Need{Ref: Ref{Block: Hash(block.BlockHash()), TxID: Hash(c), Index: 2}, Digest: sha256.Sum256(txraw.Bytes()), Size: uint32(txraw.Len())}
	got, err := BindCompleteBlock(raw.Bytes(), need.Ref.Block, []Need{need})
	if err != nil || len(got) != 1 {
		t.Fatalf("%v %v", got, err)
	}
	need.Ref.Index = 3
	if _, err := BindCompleteBlock(raw.Bytes(), need.Ref.Block, []Need{need}); err == nil {
		t.Fatal("odd leaf alias accepted")
	}
	need.Ref.Index = 2
	need.Digest[0] ^= 1
	if _, err := BindCompleteBlock(raw.Bytes(), need.Ref.Block, []Need{need}); err == nil {
		t.Fatal("wrong actual bytes accepted")
	}
	if _, err := BindCompleteBlock(append(raw.Bytes(), 0), need.Ref.Block, nil); err == nil {
		t.Fatal("trailing block bytes")
	}
	if _, err := BindCompleteBlock(raw.Bytes()[:raw.Len()-1], need.Ref.Block, nil); err == nil {
		t.Fatal("truncated block")
	}
	need.Digest[0] ^= 1
	block.Transactions[2].TxIn[0].Witness = wire.TxWitness{[]byte{1, 2}}
	var witness bytes.Buffer
	block.Serialize(&witness)
	if _, err := BindCompleteBlock(witness.Bytes(), need.Ref.Block, []Need{need}); err != nil {
		t.Fatal("witness must not change non-witness binding", err)
	}
	duplicate := wire.MsgBlock{Header: block.Header, Transactions: []*wire.MsgTx{block.Transactions[0], block.Transactions[0]}}
	leaf := duplicate.Transactions[0].TxHash()
	duplicate.Header.MerkleRoot = blockchain.HashMerkleBranches(&leaf, &leaf)
	var duplicated bytes.Buffer
	duplicate.Serialize(&duplicated)
	if _, err := BindCompleteBlock(duplicated.Bytes(), Hash(duplicate.BlockHash()), nil); err == nil {
		t.Fatal("duplicate txid mutation")
	}
}

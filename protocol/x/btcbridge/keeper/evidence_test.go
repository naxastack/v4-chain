package keeper

import (
	"bytes"
	"errors"
	"testing"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func evidenceFixture(t *testing.T) (sdk.Context, Keeper, *types.MsgSubmitTxEvidence) {
	t.Helper()
	ctx, k := fixture(t)
	g := types.DefaultGenesis()
	g.Params.Enabled = true
	g.Params.Evidence = types.DefaultEvidenceParams()
	g.Params.Evidence.Enabled = true
	if e := k.InitModuleGenesis(ctx, *g); e != nil {
		t.Fatal(e)
	}
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: chainhash.Hash{9}}, nil, nil))
	tx.AddTxOut(wire.NewTxOut(1000, []byte{0x51}))
	var body bytes.Buffer
	if e := tx.Serialize(&body); e != nil {
		t.Fatal(e)
	}
	a := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	a.MerkleRoot = tx.TxHash()
	a.Nonce = 0
	for {
		hash := a.BlockHash()
		if blockchain.HashToBig(&hash).Cmp(blockchain.CompactToBig(a.Bits)) <= 0 {
			break
		}
		a.Nonce++
	}
	b := mine(a, 2)
	if _, e := k.SubmitHeaders(ctx, [][]byte{raw(a), raw(b)}); e != nil {
		t.Fatal(e)
	}
	hash := a.BlockHash()
	genesis := chaincfg.RegressionNetParams.GenesisHash
	msg := &types.MsgSubmitTxEvidence{Sender: sdk.AccAddress(bytes.Repeat([]byte{7}, 20)).String(), Network: "regtest", RuleVersion: 1, BitcoinGenesis: bytes.Clone(genesis[:]), BlockHash: hash[:], RawTx: body.Bytes()}
	return ctx.WithBlockHeight(2), k, msg
}

func evidenceQuery(m *types.MsgSubmitTxEvidence, txid []byte) *types.QueryTxEvidenceRequest {
	return &types.QueryTxEvidenceRequest{Network: m.Network, Ref: &types.TxEvidenceRef{BitcoinGenesis: m.BitcoinGenesis, BlockHash: m.BlockHash, TxIndex: m.TxIndex, Txid: txid}}
}

func TestEvidenceSubmitQueryDuplicateAndGenesis(t *testing.T) {
	ctx, k, msg := evidenceFixture(t)
	server := NewMsgServerImpl(k)
	q := NewQueryServer(k)
	result, e := server.SubmitTxEvidence(ctx, msg)
	if e != nil || result.Duplicate || !result.Evidence.Confirmed || result.Evidence.Confirmations != 2 || result.Evidence.IssuanceReady || result.Evidence.PositionBinding != "UNBOUND_INCLUSION_CANDIDATE" {
		t.Fatal(result, e)
	}
	ref := result.Evidence.Ref
	found, e := q.TxEvidence(ctx, evidenceQuery(msg, ref.Txid))
	if e != nil || !bytes.Equal(found.Evidence.RawTx, msg.RawTx) {
		t.Fatal(found, e)
	}
	before := len(ctx.EventManager().Events())
	dup, e := server.SubmitTxEvidence(ctx, msg)
	if e != nil || !dup.Duplicate || len(ctx.EventManager().Events()) != before {
		t.Fatal("duplicate mutated events", e)
	}
	exported, e := k.ExportModuleGenesis(ctx)
	if e != nil {
		t.Fatal(e)
	}
	other, copy := fixture(t)
	if e = copy.InitModuleGenesis(other, *exported); e != nil {
		t.Fatal(e)
	}
	restored, e := NewQueryServer(copy).TxEvidence(other, evidenceQuery(msg, ref.Txid))
	if e != nil || !bytes.Equal(restored.Evidence.RawTx, msg.RawTx) {
		t.Fatal(restored, e)
	}
	again, e := copy.ExportModuleGenesis(other)
	if e != nil || !bytes.Equal(again.Evidence.Snapshot, exported.Evidence.Snapshot) {
		t.Fatal("evidence genesis not reproducible", e)
	}
}

func TestEvidenceInvalidProofAndOuterTransactionRollback(t *testing.T) {
	ctx, k, msg := evidenceFixture(t)
	server := NewMsgServerImpl(k)
	before, e := k.ExportModuleGenesis(ctx)
	if e != nil {
		t.Fatal(e)
	}
	cache, _ := ctx.CacheContext()
	good, e := server.SubmitTxEvidence(cache, msg)
	if e != nil {
		t.Fatal(e)
	}
	bad := *msg
	bad.TxIndex = 1
	if _, e = server.SubmitTxEvidence(cache, &bad); !errors.Is(e, types.ErrInvalidEvidence) {
		t.Fatal(e)
	}
	// Deliberately discard the outer SDK transaction, including successful earlier messages.
	after, e := k.ExportModuleGenesis(ctx)
	if e != nil || !bytes.Equal(before.Evidence.Snapshot, after.Evidence.Snapshot) {
		t.Fatal("partial evidence transaction", e)
	}
	if _, e = NewQueryServer(k).TxEvidence(ctx, evidenceQuery(msg, good.Evidence.Ref.Txid)); status.Code(e) != codes.NotFound {
		t.Fatal(e)
	}
}

func TestEvidenceBadDomainsDepthAndMixedHeaderBlock(t *testing.T) {
	ctx, k, msg := evidenceFixture(t)
	server := NewMsgServerImpl(k)
	if _, e := server.SubmitTxEvidence(ctx.WithBlockHeight(1), msg); !errors.Is(e, types.ErrMixedBTCBlock) {
		t.Fatal("same block headers/proof accepted", e)
	}
	for _, kind := range []string{"sender", "network", "genesis", "rule", "root", "short", "nil"} {
		t.Run(kind, func(t *testing.T) {
			m := *msg
			m.BitcoinGenesis = bytes.Clone(msg.BitcoinGenesis)
			m.RawTx = bytes.Clone(msg.RawTx)
			switch kind {
			case "sender":
				m.Sender = "bad"
			case "network":
				m.Network = "mainnet"
			case "genesis":
				m.BitcoinGenesis[0] ^= 1
			case "rule":
				m.RuleVersion = 2
			case "root":
				m.RawTx[len(m.RawTx)-5] ^= 1
			case "short":
				m.RawTx = []byte{1}
			case "nil":
				if _, e := server.SubmitTxEvidence(ctx, nil); e == nil {
					t.Fatal("nil accepted")
				}
				return
			}
			if _, e := server.SubmitTxEvidence(ctx, &m); e == nil {
				t.Fatal("invalid evidence accepted")
			}
		})
	}
	g := types.DefaultGenesis()
	g.Params.Enabled = true
	fresh, disabled := fixture(t)
	if e := disabled.InitModuleGenesis(fresh, *g); e != nil {
		t.Fatal(e)
	}
	if _, e := NewMsgServerImpl(disabled).SubmitTxEvidence(fresh, msg); !errors.Is(e, types.ErrEvidenceDisabled) {
		t.Fatal(e)
	}
	// The opposite order (proof first, headers later in this height) also fails.
	if _, e := server.SubmitTxEvidence(ctx, msg); e != nil {
		t.Fatal(e)
	}
	p := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 77)
	if _, e := k.SubmitHeaders(ctx, [][]byte{raw(p)}); !errors.Is(e, types.ErrMixedBTCBlock) {
		t.Fatal(e)
	}
}

func TestEvidenceGenesisFailureIsAtomicAndQueriesAreReadOnly(t *testing.T) {
	ctx, k, msg := evidenceFixture(t)
	out, e := NewMsgServerImpl(k).SubmitTxEvidence(ctx, msg)
	if e != nil {
		t.Fatal(e)
	}
	before, e := k.ExportModuleGenesis(ctx)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 3; i++ {
		if _, e := NewQueryServer(k).TxEvidence(ctx, evidenceQuery(msg, out.Evidence.Ref.Txid)); e != nil {
			t.Fatal(e)
		}
	}
	after, e := k.ExportModuleGenesis(ctx)
	if e != nil || !bytes.Equal(before.Evidence.Snapshot, after.Evidence.Snapshot) {
		t.Fatal("query mutated state", e)
	}
	bad := *before
	bad.Evidence = &types.EvidenceGenesis{Snapshot: []byte("bad")}
	other, copy := fixture(t)
	if e = copy.InitModuleGenesis(other, bad); e == nil {
		t.Fatal("invalid evidence genesis accepted")
	}
	if _, e = copy.Status(other); !errors.Is(e, ErrUninitialized) {
		t.Fatal("partial header genesis", e)
	}
	if e = copy.InitModuleGenesis(other, *before); e != nil {
		t.Fatal("failed genesis prevented valid retry", e)
	}
}

func TestEvidenceQueryKeepsOrphanAuditWithoutPermission(t *testing.T) {
	ctx, k, msg := evidenceFixture(t)
	out, e := NewMsgServerImpl(k).SubmitTxEvidence(ctx, msg)
	if e != nil {
		t.Fatal(e)
	}
	a := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 40)
	b := mine(a, 41)
	c := mine(b, 42)
	if _, e = k.SubmitHeaders(ctx.WithBlockHeight(3), [][]byte{raw(a), raw(b), raw(c)}); e != nil {
		t.Fatal(e)
	}
	got, e := NewQueryServer(k).TxEvidence(ctx, evidenceQuery(msg, out.Evidence.Ref.Txid))
	if e != nil || got.Evidence.Canonical || got.Evidence.Confirmed || got.Evidence.Confirmations != 0 || got.Evidence.IssuanceReady {
		t.Fatal(got, e)
	}
	if _, e = NewMsgServerImpl(k).SubmitTxEvidence(ctx.WithBlockHeight(4), msg); !errors.Is(e, types.ErrEvidenceNotConfirmed) {
		t.Fatal("orphan resubmitted", e)
	}
}

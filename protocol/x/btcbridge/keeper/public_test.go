package keeper

import (
	"bytes"
	"errors"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func publicFixture(t *testing.T, enabled bool, cap uint32) (sdk.Context, Keeper) {
	ctx, k := fixture(t)
	g := types.DefaultGenesis()
	g.Params.Enabled = enabled
	g.Params.MaxRecords = cap
	if e := k.InitModuleGenesis(ctx, *g); e != nil {
		t.Fatal(e)
	}
	return ctx, k
}
func request(h []byte) *types.MsgSubmitHeaders {
	return &types.MsgSubmitHeaders{Sender: sdk.AccAddress(bytes.Repeat([]byte{7}, 20)).String(), Network: "regtest", RuleVersion: 1, Headers: [][]byte{h}}
}
func TestPublicMessageDisabledAndDomains(t *testing.T) {
	ctx, k := publicFixture(t, false, 100)
	a := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	msg := request(raw(a))
	server := NewMsgServerImpl(k)
	if _, e := server.SubmitHeaders(ctx, msg); e == nil {
		t.Fatal("disabled module accepted headers")
	}
	ctx, k = publicFixture(t, true, 100)
	server = NewMsgServerImpl(k)
	for _, kind := range []string{"sender", "network", "rule", "length", "nil"} {
		t.Run(kind, func(t *testing.T) {
			m := request(raw(a))
			switch kind {
			case "sender":
				m.Sender = "bad"
			case "network":
				m.Network = "mainnet"
			case "rule":
				m.RuleVersion++
			case "length":
				m.Headers[0] = m.Headers[0][:79]
			case "nil":
				m = nil
			}
			if _, e := server.SubmitHeaders(ctx, m); e == nil {
				t.Fatal("invalid request accepted")
			}
			s, _ := k.Status(ctx)
			if s.Tip.Height != 0 || len(ctx.EventManager().Events()) != 0 {
				t.Fatal("invalid request changed state/events")
			}
		})
	}
}
func TestPublicUninitializedUsesStateUnavailableCode(t *testing.T) {
	ctx, k := fixture(t)
	a := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	_, err := NewMsgServerImpl(k).SubmitHeaders(ctx, request(raw(a)))
	if !errors.Is(err, types.ErrStateUnavailable) {
		t.Fatalf("expected stable state-unavailable error, got %v", err)
	}
	if _, err = k.Status(ctx); !errors.Is(err, ErrUninitialized) || len(ctx.EventManager().Events()) != 0 {
		t.Fatal("uninitialized request changed state or events", err)
	}
}
func TestPublicRecoveryResponseAndHeaderQuery(t *testing.T) {
	ctx, k := publicFixture(t, true, 1)
	a := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	tx, write := ctx.CacheContext()
	r, e := NewMsgServerImpl(k).SubmitHeaders(tx, request(raw(a)))
	if e != nil || !r.RecoveryRequired || r.Selected {
		t.Fatal("new recovery must be successful safety response", e)
	}
	write()
	q := NewQueryServer(k)
	s, e := q.Status(ctx, &types.QueryStatusRequest{})
	if e != nil || s.Ready || !s.RecoveryRequired || s.IssuanceReady {
		t.Fatal("wrong safety status", e)
	}
	g := a.PrevBlock
	info, e := q.Header(ctx, &types.QueryHeaderRequest{Hash: g[:]})
	if e != nil || !info.Canonical || info.Ready || info.Confirmations != 0 {
		t.Fatal("recovery query returned usable confirmations", e)
	}
	exported, e := k.ExportModuleGenesis(ctx)
	if e != nil {
		t.Fatal(e)
	}
	other, copy := fixture(t)
	if e = copy.InitModuleGenesis(other, *exported); e != nil {
		t.Fatal(e)
	}
	s, e = NewQueryServer(copy).Status(other, &types.QueryStatusRequest{})
	if e != nil || !s.RecoveryRequired {
		t.Fatal("public genesis lost recovery")
	}
}
func TestPublicSelectionAndMalformedQueries(t *testing.T) {
	ctx, k := publicFixture(t, true, 100)
	a := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	msg := request(raw(a))
	r, e := NewMsgServerImpl(k).SubmitHeaders(ctx, msg)
	if e != nil || !r.Selected || r.RecoveryRequired || r.Tip.Height != 1 {
		t.Fatal("selection", e)
	}
	q := NewQueryServer(k)
	hash := a.BlockHash()
	h, e := q.Header(ctx, &types.QueryHeaderRequest{Hash: hash[:]})
	if e != nil || !bytes.Equal(h.Header, raw(a)) || h.Confirmations != 1 || len(h.CumulativeWork) != 32 {
		t.Fatal("header query", e)
	}
	if _, e = q.Header(ctx, &types.QueryHeaderRequest{Hash: []byte{1}}); e == nil {
		t.Fatal("invalid hash")
	}
	if _, e = q.Status(ctx, nil); e == nil {
		t.Fatal("nil query")
	}
	unknown := make([]byte, 32)
	if _, e = q.Header(ctx, &types.QueryHeaderRequest{Hash: unknown}); e == nil {
		t.Fatal("unknown header")
	}
	before := r.Tip.Revision
	r, e = NewMsgServerImpl(k).SubmitHeaders(ctx, msg)
	if e != nil || r.Selected || r.Tip.Revision != before {
		t.Fatal("duplicate changed revision")
	}
}

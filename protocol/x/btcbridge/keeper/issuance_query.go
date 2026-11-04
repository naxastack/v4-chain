package keeper

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func queryOutpoint(req *types.QueryCreditRequest) (classification.Outpoint, error) {
	var p classification.Outpoint
	cfg := types.EvidenceConfig()
	if req == nil || len(req.BitcoinGenesis) != 32 || len(req.Txid) != 32 {
		return p, status.Error(codes.InvalidArgument, "permanent regtest outpoint required")
	}
	copy(p.Genesis[:], req.BitcoinGenesis)
	copy(p.TxID[:], req.Txid)
	p.Vout = req.Vout
	if p.Genesis != cfg.Genesis || p.TxID == (chainhash.Hash{}) {
		return p, status.Error(codes.InvalidArgument, "wrong Bitcoin domain")
	}
	return p, nil
}
func (q queryServer) Credit(goCtx context.Context, req *types.QueryCreditRequest) (*types.QueryCreditResponse, error) {
	p, e := queryOutpoint(req)
	if e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	var c issuance.CreditRecord
	var found bool
	e = newSDKStore(ctx, q.storeKey, true).View(func(r kv.Reader) error { var e error; c, found, e = issuance.GetCredit(r, p); return e })
	if e != nil {
		return nil, status.Error(codes.Internal, e.Error())
	}
	if !found || c.State != "committed" {
		return nil, status.Error(codes.NotFound, "credit not committed")
	}
	return &types.QueryCreditResponse{Credit: creditView(c)}, nil
}
func (q queryServer) Source(goCtx context.Context, req *types.QuerySourceRequest) (*types.QuerySourceResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request required")
	}
	p, e := queryOutpoint(&types.QueryCreditRequest{BitcoinGenesis: req.BitcoinGenesis, Txid: req.Txid, Vout: req.Vout})
	if e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	var s issuance.Source
	var found bool
	e = newSDKStore(ctx, q.storeKey, true).View(func(r kv.Reader) error { var e error; s, found, e = issuance.GetSource(r, p); return e })
	if e != nil {
		return nil, status.Error(codes.Internal, e.Error())
	}
	if !found {
		return nil, status.Error(codes.NotFound, "source not booked")
	}
	return &types.QuerySourceResponse{AmountSat: uint64(s.AmountSat), Active: s.Active, Credited: s.Credited, Restricted: s.Restricted, Reason: s.Reason}, nil
}
func (q queryServer) ReserveSummary(goCtx context.Context, req *types.QueryReserveSummaryRequest) (*types.QueryReserveSummaryResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request required")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	var s issuance.ReserveSummary
	e := newSDKStore(ctx, q.storeKey, true).View(func(r kv.Reader) error { var e error; s, e = issuance.Summary(r); return e })
	if e != nil {
		return nil, e
	}
	hs, e := q.Keeper.Status(ctx)
	if e != nil {
		return nil, e
	}
	tip := protoTip(hs.Tip)
	return &types.QueryReserveSummaryResponse{ReserveSat: uint64(s.ReserveSat), SupplySat: uint64(s.SupplySat), UnissuedSat: uint64(s.UnissuedSat), UnissuedAvailableSat: uint64(s.UnissuedSat - s.RestrictedSat), UnissuedRestrictedSat: uint64(s.RestrictedSat), DeficitSat: uint64(s.DeficitSat), Paused: s.Paused, Reconciling: s.Reconciling, Reason: s.Reason, ObservedReserveStatus: "NOT_INDEPENDENTLY_OBSERVED", Tip: &tip}, nil
}
func (q queryServer) Journal(goCtx context.Context, req *types.QueryJournalRequest) (*types.QueryJournalResponse, error) {
	if req == nil || req.Limit > 100 || req.AfterId == math.MaxUint64 {
		return nil, status.Error(codes.InvalidArgument, "bounded journal cursor required")
	}
	limit := req.Limit
	if limit == 0 {
		limit = 50
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	s, e := issuance.Summary(sdkReader{ctx.KVStore(q.storeKey)})
	if e != nil {
		return nil, e
	}
	out := &types.QueryJournalResponse{}
	for id := req.AfterId + 1; id <= s.JournalSequence && uint32(len(out.Entries)) < limit; id++ {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], id)
		b := ctx.KVStore(q.storeKey).Get(append([]byte(issuance.Prefix+"journal/"), n[:]...))
		var j issuance.Journal
		if len(b) == 0 || json.Unmarshal(b, &j) != nil || j.ID != id || j.AmountSat < 0 || j.AmountSat > classification.MaxMoneySat {
			return nil, types.ErrStateUnavailable
		}
		out.Entries = append(out.Entries, types.JournalEntry{Id: id, Operation: j.Operation, Txid: append([]byte(nil), j.Outpoint.TxID[:]...), Vout: j.Outpoint.Vout, AmountSat: uint64(j.AmountSat), Height: j.Height})
		out.NextId = id
	}
	return out, nil
}

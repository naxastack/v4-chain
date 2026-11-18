package keeper

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/gogoproto/proto"
	ante_types "github.com/dydxprotocol/v4-chain/protocol/app/ante/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	btc "github.com/dydxprotocol/v4-chain/protocol/indexer/btc/v1"
	manager "github.com/dydxprotocol/v4-chain/protocol/indexer/indexer_manager"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"sort"
	"strconv"
)

// BTCIndexerEvents is an optional, rollback-aware public event sink. It has no
// Kafka, local scanner, network-health or private-share capability.
type BTCIndexerEvents interface {
	Enabled() bool
	AddTxnEvent(sdk.Context, string, uint32, []byte)
	AddBlockEvent(sdk.Context, string, manager.IndexerTendermintEvent_BlockEvent, uint32, []byte)
}

func (k Keeper) WithIndexerEvents(s BTCIndexerEvents) Keeper { k.indexerEvents = s; return k }
func (k Keeper) btcIndexerEnabled() bool                     { return k.indexerEvents != nil && k.indexerEvents.Enabled() }
func (k Keeper) addBTCEvent(ctx sdk.Context, kind string, m proto.Message, block bool) {
	if !k.btcIndexerEnabled() {
		return
	}
	data := manager.GetBytes(m)
	if block {
		k.indexerEvents.AddBlockEvent(ctx, kind, manager.IndexerTendermintEvent_BLOCK_EVENT_END_BLOCK, 1, data)
	} else {
		k.indexerEvents.AddTxnEvent(ctx, kind, 1, data)
	}
}
func btcHash(b []byte) string {
	if len(b) != 32 {
		return ""
	}
	var h chainhash.Hash
	copy(h[:], b)
	return h.String()
}
func (k Keeper) emitBTCAddress(ctx sdk.Context, v types.DepositAddressView) {
	if !k.btcIndexerEnabled() {
		return
	}
	root := v.CustodyKeyId
	if len(v.RootId) > 0 {
		root = hex.EncodeToString(v.RootId)
	}
	k.addBTCEvent(ctx, "btc_address", &btc.BTCAddressEventV1{Owner: v.Recipient, Network: v.Network, GenesisHash: btcHash(v.BitcoinGenesis), RootId: root, InitialKeyEpoch: v.InitialKeyEpoch, DerivationPath: append([]uint32(nil), v.DerivationPath...), Script: bytes.Clone(v.Script), Address: v.DisplayAddress, Transition: v.Status, ScanStartHash: btcHash(v.ScanStartBlock.Hash), ScanStartHeight: v.ScanStartBlock.Height}, false)
}

// btcEventContext excludes bounded presentation reads from consensus gas.
func btcEventContext(ctx sdk.Context) sdk.Context {
	return ctx.WithGasMeter(ante_types.NewFreeInfiniteGasMeter())
}

// A changes object belongs to one outer cache. Internal calls receive it
// explicitly; it is never stored on Keeper or shared across transactions.
type btcEventChanges struct {
	block       bool
	deposits    map[classification.Outpoint][]byte
	withdrawals map[[32]byte][]byte
	summary     []byte
}

func (k Keeper) newBTCEventChanges(ctx sdk.Context, block bool) (*btcEventChanges, error) {
	ctx = btcEventContext(ctx)
	c := &btcEventChanges{block: block, deposits: map[classification.Outpoint][]byte{}, withdrawals: map[[32]byte][]byte{}}
	{
		s, e := k.btcSummary(ctx)
		if e != nil {
			return nil, e
		}
		c.summary = manager.GetBytes(s)
	}
	return c, nil
}
func changeSet(c []*btcEventChanges) *btcEventChanges {
	if len(c) > 0 {
		return c[0]
	}
	return nil
}
func (k Keeper) watchBTCDeposit(ctx sdk.Context, c *btcEventChanges, op classification.Outpoint) error {
	if c == nil {
		return nil
	}
	if _, ok := c.deposits[op]; ok {
		return nil
	}
	m, e := k.btcDeposit(ctx, op)
	if e != nil {
		return e
	}
	if m == nil {
		c.deposits[op] = nil
	} else {
		c.deposits[op] = manager.GetBytes(m)
	}
	return nil
}
func (k Keeper) watchBTCWithdrawal(ctx sdk.Context, c *btcEventChanges, id [32]byte) error {
	if c == nil {
		return nil
	}
	if _, ok := c.withdrawals[id]; ok {
		return nil
	}
	m, e := k.btcWithdrawal(ctx, id)
	if e != nil {
		return e
	}
	if m == nil {
		c.withdrawals[id] = nil
	} else {
		c.withdrawals[id] = manager.GetBytes(m)
	}
	return nil
}
func (k Keeper) btcSummary(ctx sdk.Context) (*btc.BTCBridgeSummaryEventV1, error) {
	ctx = btcEventContext(ctx)
	r := sdkReader{ctx.KVStore(k.storeKey)}
	s, e := issuance.Summary(r)
	if e != nil {
		return nil, e
	}
	t, e := redemption.GetTotals(r)
	if e != nil {
		return nil, e
	}
	return &btc.BTCBridgeSummaryEventV1{ReserveSat: strconv.FormatInt(s.ReserveSat, 10), SupplySat: strconv.FormatInt(s.SupplySat, 10), UnissuedSat: strconv.FormatInt(s.UnissuedSat, 10), LockedSat: strconv.FormatUint(t.LockedSat, 10), DeficitSat: strconv.FormatInt(s.DeficitSat, 10), Paused: s.Paused, PauseReason: s.Reason, Reconciling: s.Reconciling}, nil
}
func (k Keeper) btcDeposit(ctx sdk.Context, op classification.Outpoint) (*btc.BTCDepositEventV1, error) {
	ctx = btcEventContext(ctx)
	r := sdkReader{ctx.KVStore(k.storeKey)}
	s, source, e := issuance.GetSource(r, op)
	if e != nil {
		return nil, e
	}
	credit, credited, e := issuance.GetCredit(r, op)
	if e != nil {
		return nil, e
	}
	out, found, e := classification.LoadOutput(r, op)
	if e != nil {
		return nil, e
	}
	if !source && !credited && !found {
		return nil, nil
	}
	m := &btc.BTCDepositEventV1{GenesisHash: op.Genesis.String(), Txid: op.TxID.String(), Vout: op.Vout, Transition: "Observed", Active: source && s.Active, Reason: s.Reason, CreditPresent: credited, CreditedAmountSat: "0"}
	if found {
		m.AmountSat = strconv.FormatInt(out.AmountSat, 10)
	} else if source {
		m.AmountSat = strconv.FormatInt(s.AmountSat, 10)
	}
	if credited {
		m.Recipient = credit.Plan.Recipient
		m.CreditedAmountSat = strconv.FormatInt(credit.Plan.AmountSat, 10)
		m.Transition = "Credited"
		m.BlockHash = credit.Plan.Ref.BlockHash.String()
		m.TxIndex = credit.Plan.Ref.TxIndex
	}
	if source && !s.Active {
		m.Transition = "Inactive"
	}
	// Positions are inclusion candidates, not a claim of unique transaction index.
	// Choose a stable accepted position; old credit history remains explicit.
	if found {
		positions := append([]classification.PositionRef(nil), out.Positions...)
		sort.Slice(positions, func(i, j int) bool {
			a, b := positions[i], positions[j]
			if a.Height != b.Height {
				return a.Height < b.Height
			}
			if a.Evidence.BlockHash != b.Evidence.BlockHash {
				return a.Evidence.BlockHash.String() < b.Evidence.BlockHash.String()
			}
			return a.Evidence.TxIndex < b.Evidence.TxIndex
		})
		h, e := k.evidenceHeaders(ctx)
		if e != nil {
			return nil, e
		}
		for _, p := range positions {
			v, e := h.Lookup(p.Evidence.BlockHash)
			if e != nil {
				return nil, e
			}
			if v.Canonical {
				m.BlockHash = p.Evidence.BlockHash.String()
				m.BlockHeight = p.Height
				m.TxIndex = p.Evidence.TxIndex
				break
			}
		}
		// Resolve only the touched script through the committed registry.
		reg, e := k.committedRegistry(ctx, h)
		if e == nil {
			binding, bound, e := reg.Lookup(out.Script)
			if e != nil {
				return nil, e
			}
			if bound {
				m.Recipient = binding.Recipient
			}
		}
	}
	return m, nil
}
func (k Keeper) btcWithdrawal(ctx sdk.Context, id [32]byte) (*btc.BTCWithdrawalEventV1, error) {
	ctx = btcEventContext(ctx)
	r := sdkReader{ctx.KVStore(k.storeKey)}
	req, ok, e := redemption.GetRequest(r, id)
	if e != nil || !ok {
		return nil, e
	}
	m := &btc.BTCWithdrawalEventV1{RequestId: fmtID(id), Revision: req.Revision, Owner: req.Owner, Transition: req.State, BurnDeltaSat: "0"}
	if req.Revision > 0 {
		p, ok, e := redemption.GetPlan(r, id, req.Revision)
		if e != nil {
			return nil, e
		}
		if ok {
			m.PlanId = fmtID(p.ID)
			m.DestinationAmountSat = strconv.FormatUint(p.ReceiveSat, 10)
			m.FeeSat = strconv.FormatUint(p.FeeSat, 10)
			m.ChangeSat = strconv.FormatUint(p.ChangeSat, 10)
		}
	}
	p, ok, e := redemption.LoadPermit(r, id)
	if e != nil {
		return nil, e
	}
	if !ok {
		return m, nil
	}
	m.PermitId = fmtID(p.ID)
	a, ok, e := redemption.LatestSignAttempt(r, id)
	if e != nil {
		return nil, e
	}
	if ok {
		m.Attempt = uint64(a.Number)
		if req.State != redemption.Signed {
			m.Transition = "Signing"
		}
	}
	// This is already authenticated public state, not another signing operation.
	raw, e := r.Get(redemption.SignedKey(id))
	if e != nil {
		return nil, e
	}
	if raw != nil {
		var signed redemption.SignedWithdrawal
		if json.Unmarshal(raw, &signed) != nil {
			return nil, types.ErrStateUnavailable
		}
		m.Txid = btcHash(signed.TxID[:])
	}
	s, settled, e := redemption.GetSettlement(r, p.ID)
	if e != nil {
		return nil, e
	}
	in, included, e := redemption.GetInclusion(r, p.ID)
	if e != nil {
		return nil, e
	}
	if settled {
		m.Transition = "Settled"
		m.Displaced = s.Displaced
		m.Txid = btcHash(s.TxID[:])
		m.BlockHash = s.Inclusion.Ref.BlockHash.String()
		if s.Displaced {
			m.Transition = "Restricted"
			m.Reason = "settlement_displaced"
		}
	}
	if !settled && included {
		h, e := k.evidenceHeaders(ctx)
		if e != nil {
			return nil, e
		}
		head, e := h.Lookup(in.Ref.BlockHash)
		if e != nil {
			return nil, e
		}
		if head.Canonical {
			m.IncludedOnly = true
			m.Transition = "Included"
			m.BlockHash = in.Ref.BlockHash.String()
			m.Txid = btcHash(in.TxID[:])
		}
	}
	return m, nil
}
func (k Keeper) flushBTCEvents(ctx sdk.Context, c *btcEventChanges) error {
	if c == nil {
		return nil
	}
	ops := make([]classification.Outpoint, 0, len(c.deposits))
	for op := range c.deposits {
		ops = append(ops, op)
	}
	sort.Slice(ops, func(i, j int) bool {
		return bytes.Compare(classification.OutpointKey(ops[i]), classification.OutpointKey(ops[j])) < 0
	})
	for _, op := range ops {
		m, e := k.btcDeposit(ctx, op)
		if e != nil {
			return e
		}
		if m != nil && !bytes.Equal(c.deposits[op], manager.GetBytes(m)) {
			k.addBTCEvent(ctx, "btc_deposit", m, c.block)
		}
	}
	ids := make([][32]byte, 0, len(c.withdrawals))
	for id := range c.withdrawals {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return bytes.Compare(ids[i][:], ids[j][:]) < 0 })
	for _, id := range ids {
		m, e := k.btcWithdrawal(ctx, id)
		if e != nil {
			return e
		}
		if m == nil || bytes.Equal(c.withdrawals[id], manager.GetBytes(m)) {
			continue
		}
		var before btc.BTCWithdrawalEventV1
		if len(c.withdrawals[id]) > 0 {
			if e = proto.Unmarshal(c.withdrawals[id], &before); e != nil {
				return e
			}
		}
		if (m.Transition == "Settled" || m.Transition == "Restricted") && before.Transition != "Settled" && before.Transition != "Restricted" {
			req, _, e := redemption.GetRequest(sdkReader{ctx.KVStore(k.storeKey)}, id)
			if e != nil {
				return e
			}
			m.BurnDeltaSat = strconv.FormatUint(req.GrossSat, 10)
		}
		k.addBTCEvent(ctx, "btc_withdrawal", m, c.block)
	}
	summary, e := k.btcSummary(ctx)
	if e != nil {
		return e
	}
	if !bytes.Equal(c.summary, manager.GetBytes(summary)) {
		k.addBTCEvent(ctx, "btc_bridge_summary", summary, c.block)
	}
	return nil
}

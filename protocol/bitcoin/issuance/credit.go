// Package issuance owns bounded regtest credit plans and provenance accounting.
// The host authenticates evidence and supplies one atomic transaction shared
// with its bank adapter. This package never scans, signs or makes network calls.
package issuance

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

const Prefix = "btc/issuance/v1/"
const RestrictedDenom = "naxabtc"

var (
	ErrConfig     = errors.New("invalid isolated BTC issuance configuration")
	ErrPermission = errors.New("BTC issuance capability is not authorized")
	ErrState      = errors.New("invalid BTC issuance state")
	ErrLimit      = errors.New("BTC issuance limit exceeded")
	ErrPaused     = errors.New("BTC issuance is paused or reconciling")
)

type AssetBinding struct {
	Genesis                         chainhash.Hash
	AssetID                         uint32
	Denom, Symbol                   string
	DenomExponent, AtomicResolution int32
}
type Limits struct {
	PerOutputSat, PerBlockSat, WindowSat int64
	WindowBlocks                         uint64
	MaxCredits                           uint64
}
type Config struct {
	Enabled bool
	Binding AssetBinding
	Limits  Limits
}

func TestConfig() Config {
	return Config{Binding: AssetBinding{*chaincfg.RegressionNetParams.GenesisHash, 2, RestrictedDenom, "TBTC", -8, -8}, Limits: Limits{100000000, 100000000, 1000000000, 100, 8192}}
}
func (c Config) Validate() error {
	b, l := c.Binding, c.Limits
	if b.Genesis != *chaincfg.RegressionNetParams.GenesisHash || b.AssetID != 2 || b.Denom != RestrictedDenom || b.Symbol != "TBTC" || b.DenomExponent != -8 || b.AtomicResolution != -8 {
		return ErrConfig
	}
	if l.PerOutputSat <= 0 || l.PerOutputSat > classification.MaxMoneySat || l.PerBlockSat < l.PerOutputSat || l.PerBlockSat > classification.MaxMoneySat || l.WindowSat < l.PerBlockSat || l.WindowSat > classification.MaxMoneySat || l.WindowBlocks == 0 || l.WindowBlocks > 10000 || l.MaxCredits == 0 || l.MaxCredits > 8192 {
		return ErrConfig
	}
	return nil
}

type Plan struct {
	Outpoint    classification.Outpoint
	Recipient   string
	AmountSat   int64
	Ref         evidence.Ref
	RuleVersion uint32
}

func (p Plan) Validate(c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if p.Outpoint.Genesis != c.Binding.Genesis || p.Ref.Genesis != p.Outpoint.Genesis || p.Ref.TxID != p.Outpoint.TxID || p.Outpoint.TxID == (chainhash.Hash{}) || p.Ref.BlockHash == (chainhash.Hash{}) || p.RuleVersion != 1 || p.Recipient == "" || len(p.Recipient) > 128 || p.AmountSat <= 0 || p.AmountSat > classification.MaxMoneySat {
		return ErrConfig
	}
	return nil
}

type CreditRecord struct {
	Plan            Plan
	Height          uint64
	JournalID       uint64
	State           string
	MintConsumed    bool
	AlreadyCredited bool `json:"-"`
}
type Source struct {
	Outpoint                     classification.Outpoint
	AmountSat                    int64
	Active, Credited, Restricted bool
	Reason                       string
	ObservedAt                   uint64
}
type ReserveSummary struct {
	ReserveSat, SupplySat, UnissuedSat, RestrictedSat, DeficitSat int64
	Paused, Reconciling                                           bool
	Reason                                                        string
	Credits, JournalSequence                                      uint64
}
type counters struct {
	Height, WindowID    uint64
	BlockSat, WindowSat int64
}
type Journal struct {
	ID        uint64
	Operation string
	Outpoint  classification.Outpoint
	AmountSat int64
	Height    uint64
}
type Getter interface{ Get([]byte) ([]byte, error) }

var summaryKey = []byte(Prefix + "summary")
var counterKey = []byte(Prefix + "counter")

func key(kind string, p classification.Outpoint) []byte {
	return append([]byte(Prefix+kind+"/"), classification.OutpointKey(p)...)
}
func decode(b []byte, v any) error {
	if len(b) == 0 || len(b) > 1<<20 {
		return ErrState
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		return ErrState
	}
	return nil
}
func put(w kv.Writer, k []byte, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return w.Put(k, b)
}
func Summary(r Getter) (ReserveSummary, error) {
	var s ReserveSummary
	b, e := r.Get(summaryKey)
	if e != nil || b == nil {
		return s, e
	}
	if decode(b, &s) != nil || s.ReserveSat < 0 || s.SupplySat < 0 || s.UnissuedSat < 0 || s.RestrictedSat < 0 || s.RestrictedSat > s.UnissuedSat || s.DeficitSat < 0 {
		return s, ErrState
	}
	return s, nil
}
func GetCredit(r Getter, p classification.Outpoint) (CreditRecord, bool, error) {
	var c CreditRecord
	b, e := r.Get(key("credit", p))
	if e != nil || b == nil {
		return c, false, e
	}
	if decode(b, &c) != nil || c.Plan.Outpoint != p || (c.State != "pending" && c.State != "committed") {
		return c, false, ErrState
	}
	return c, true, nil
}
func PendingCredit(r Getter, p classification.Outpoint) (CreditRecord, bool, error) {
	c, ok, e := GetCredit(r, p)
	return c, ok && c.State == "pending" && !c.MintConsumed, e
}
func GetSource(r Getter, p classification.Outpoint) (Source, bool, error) {
	var s Source
	b, e := r.Get(key("source", p))
	if e != nil || b == nil {
		return s, false, e
	}
	if decode(b, &s) != nil || s.Outpoint != p || s.AmountSat <= 0 || s.AmountSat > classification.MaxMoneySat {
		return s, false, ErrState
	}
	return s, true, nil
}
func checkedAdd(a, b int64) (int64, error) {
	if a < 0 || b < 0 || a > classification.MaxMoneySat || b > classification.MaxMoneySat-a {
		return 0, ErrLimit
	}
	return a + b, nil
}
func appendJournal(w kv.Writer, s *ReserveSummary, op string, p classification.Outpoint, a int64, height uint64) error {
	if s.JournalSequence >= 65536 {
		return ErrLimit
	}
	s.JournalSequence++
	var id [8]byte
	binary.BigEndian.PutUint64(id[:], s.JournalSequence)
	return put(w, append([]byte(Prefix+"journal/"), id[:]...), Journal{s.JournalSequence, op, p, a, height})
}

// ObserveSource records an explicitly valued, current source exactly once.
// The host must not call it for unknown, orphaned, immature or spent sources.
func ObserveSource(w kv.Writer, source Source) error {
	if source.Outpoint.Genesis != *chaincfg.RegressionNetParams.GenesisHash || source.AmountSat <= 0 || source.AmountSat > classification.MaxMoneySat || !source.Active || source.Credited {
		return ErrConfig
	}
	old, found, e := GetSource(w, source.Outpoint)
	if e != nil {
		return e
	}
	if found {
		if old.AmountSat != source.AmountSat {
			return ErrState
		}
		if !old.Active {
			return ErrPaused
		}
		return nil
	}
	s, e := Summary(w)
	if e != nil {
		return e
	}
	s.ReserveSat, e = checkedAdd(s.ReserveSat, source.AmountSat)
	if e != nil {
		return e
	}
	s.UnissuedSat, e = checkedAdd(s.UnissuedSat, source.AmountSat)
	if e != nil {
		return e
	}
	if source.Restricted {
		s.RestrictedSat, e = checkedAdd(s.RestrictedSat, source.AmountSat)
		if e != nil {
			return e
		}
	}
	if e = appendJournal(w, &s, "source_observed", source.Outpoint, source.AmountSat, source.ObservedAt); e != nil {
		return e
	}
	if e = put(w, key("source", source.Outpoint), source); e != nil {
		return e
	}
	return put(w, summaryKey, s)
}
func ConsumeMintAuthorization(w kv.Writer, p Plan) error {
	c, ok, e := PendingCredit(w, p.Outpoint)
	if e != nil {
		return e
	}
	if !ok || c.Plan != p {
		return ErrPermission
	}
	c.MintConsumed = true
	return put(w, key("credit", p.Outpoint), c)
}

// Credit is atomic only inside the host's transaction. The bank callback must
// use that same cache and consume the exact, one-shot pending authorization.
func Credit(w kv.Writer, cfg Config, p Plan, height int64, mintAndSend func(kv.Writer, Plan) error) (CreditRecord, error) {
	var out CreditRecord
	if p.Outpoint.Genesis != *chaincfg.RegressionNetParams.GenesisHash {
		return out, ErrConfig
	}
	old, found, e := GetCredit(w, p.Outpoint)
	if e != nil {
		return out, e
	}
	if found {
		if old.State != "committed" {
			return out, ErrState
		}
		old.AlreadyCredited = true
		return old, nil
	}
	if e = p.Validate(cfg); e != nil {
		return out, e
	}
	if !cfg.Enabled || mintAndSend == nil {
		return out, ErrPermission
	}
	if height < 1 {
		return out, ErrConfig
	}
	s, e := Summary(w)
	if e != nil {
		return out, e
	}
	if s.Paused || s.Reconciling {
		return out, ErrPaused
	}
	if s.Credits >= cfg.Limits.MaxCredits {
		return out, ErrLimit
	}
	var count counters
	b, e := w.Get(counterKey)
	if e != nil {
		return out, e
	}
	if b != nil && decode(b, &count) != nil {
		return out, ErrState
	}
	h := uint64(height)
	window := (h - 1) / cfg.Limits.WindowBlocks
	if count.BlockSat < 0 || count.WindowSat < 0 || count.BlockSat > cfg.Limits.PerBlockSat || count.WindowSat > cfg.Limits.WindowSat {
		return out, ErrState
	}
	if h < count.Height || window < count.WindowID {
		return out, ErrState
	}
	if count.Height != h {
		count.Height = h
		count.BlockSat = 0
	}
	if count.WindowID != window {
		count.WindowID = window
		count.WindowSat = 0
	}
	if p.AmountSat > cfg.Limits.PerOutputSat || p.AmountSat > cfg.Limits.PerBlockSat-count.BlockSat || p.AmountSat > cfg.Limits.WindowSat-count.WindowSat {
		return out, ErrLimit
	}
	if e = ObserveSource(w, Source{Outpoint: p.Outpoint, AmountSat: p.AmountSat, Active: true, ObservedAt: h}); e != nil {
		return out, e
	}
	s, e = Summary(w)
	if e != nil {
		return out, e
	}
	source, ok, e := GetSource(w, p.Outpoint)
	if e != nil {
		return out, e
	}
	if !ok || !source.Active || source.Credited || source.AmountSat != p.AmountSat {
		return out, ErrPermission
	}
	// The authenticated host has now supplied the complete external classification.
	if source.Restricted {
		if s.RestrictedSat < p.AmountSat {
			return out, ErrState
		}
		s.RestrictedSat -= p.AmountSat
	}
	source.Restricted = false
	if e = appendJournal(w, &s, "credit", p.Outpoint, p.AmountSat, h); e != nil {
		return out, e
	}
	out = CreditRecord{Plan: p, Height: h, JournalID: s.JournalSequence, State: "pending"}
	if e = put(w, key("credit", p.Outpoint), out); e != nil {
		return out, e
	}
	if e = mintAndSend(w, p); e != nil {
		return out, e
	}
	pending, ok, e := GetCredit(w, p.Outpoint)
	if e != nil {
		return out, e
	}
	if !ok || !pending.MintConsumed {
		return out, ErrPermission
	}
	if s.UnissuedSat < p.AmountSat {
		return out, ErrState
	}
	s.UnissuedSat -= p.AmountSat
	s.SupplySat, e = checkedAdd(s.SupplySat, p.AmountSat)
	if e != nil {
		return out, e
	}
	s.Credits++
	source.Credited = true
	out.State = "committed"
	out.MintConsumed = true
	count.BlockSat += p.AmountSat
	count.WindowSat += p.AmountSat
	if s.ReserveSat != s.SupplySat+s.UnissuedSat {
		return out, ErrState
	}
	if e = put(w, key("source", p.Outpoint), source); e != nil {
		return out, e
	}
	if e = put(w, key("credit", p.Outpoint), out); e != nil {
		return out, e
	}
	if e = put(w, counterKey, count); e != nil {
		return out, e
	}
	if e = put(w, summaryKey, s); e != nil {
		return out, e
	}
	return out, nil
}

// InvalidateSource preserves supply and permanent credits on a known loss.
// Unknown sources have no book contribution and cannot fabricate a deficit.
func InvalidateSource(w kv.Writer, p classification.Outpoint, reason string) error {
	source, ok, e := GetSource(w, p)
	if e != nil || !ok {
		return e
	}
	if !source.Active {
		return nil
	}
	if reason != "known_spent" && reason != "orphaned" {
		return ErrConfig
	}
	s, e := Summary(w)
	if e != nil {
		return e
	}
	if s.ReserveSat < source.AmountSat {
		return ErrState
	}
	s.ReserveSat -= source.AmountSat
	if !source.Credited {
		if s.UnissuedSat < source.AmountSat {
			return ErrState
		}
		s.UnissuedSat -= source.AmountSat
		if source.Restricted {
			if s.RestrictedSat < source.AmountSat {
				return ErrState
			}
			s.RestrictedSat -= source.AmountSat
		}
	} else {
		if !s.Paused || reason == "known_spent" {
			s.Reason = reason
		}
		s.Paused = true
	}
	if s.SupplySat+s.UnissuedSat > s.ReserveSat {
		s.DeficitSat = s.SupplySat + s.UnissuedSat - s.ReserveSat
	} else {
		s.DeficitSat = 0
	}
	source.Active = false
	source.Reason = reason
	if e = appendJournal(w, &s, reason, p, source.AmountSat, 0); e != nil {
		return e
	}
	if e = put(w, key("source", p), source); e != nil {
		return e
	}
	return put(w, summaryKey, s)
}
func SetReconcileFence(w kv.Writer, on bool) error {
	s, e := Summary(w)
	if e != nil {
		return e
	}
	s.Reconciling = on
	return put(w, summaryKey, s)
}

// RestoreSource restores a reappearing canonical source without issuing again.
// Loss pauses remain latched for explicit, audited recovery outside this phase.
func RestoreSource(w kv.Writer, p classification.Outpoint) error {
	source, ok, e := GetSource(w, p)
	if e != nil || !ok {
		return e
	}
	if source.Active {
		return nil
	}
	s, e := Summary(w)
	if e != nil {
		return e
	}
	s.ReserveSat, e = checkedAdd(s.ReserveSat, source.AmountSat)
	if e != nil {
		return e
	}
	if !source.Credited {
		s.UnissuedSat, e = checkedAdd(s.UnissuedSat, source.AmountSat)
		if e != nil {
			return e
		}
		if source.Restricted {
			s.RestrictedSat, e = checkedAdd(s.RestrictedSat, source.AmountSat)
			if e != nil {
				return e
			}
		}
	}
	if s.SupplySat+s.UnissuedSat > s.ReserveSat {
		s.DeficitSat = s.SupplySat + s.UnissuedSat - s.ReserveSat
	} else {
		s.DeficitSat = 0
	}
	source.Active = true
	source.Reason = ""
	if e = appendJournal(w, &s, "source_restored", p, source.AmountSat, 0); e != nil {
		return e
	}
	if e = put(w, key("source", p), source); e != nil {
		return e
	}
	return put(w, summaryKey, s)
}
func FinishReconcile(w kv.Writer) error {
	s, e := Summary(w)
	if e != nil {
		return e
	}
	s.Reconciling = false
	if s.Paused && s.Reason == "orphaned" && s.DeficitSat == 0 && s.ReserveSat == s.SupplySat+s.UnissuedSat {
		s.Paused = false
		s.Reason = ""
	}
	return put(w, summaryKey, s)
}
func PauseForUnauthorizedSpend(w kv.Writer) error {
	s, e := Summary(w)
	if e != nil {
		return e
	}
	s.Paused = true
	s.Reason = "known_spent"
	return put(w, summaryKey, s)
}

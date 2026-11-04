// Package classification implements deterministic, SDK-independent deposit rules.
// Its host must authenticate every input, selected-chain position and registry
// snapshot. Inclusion alone does not prove unique position or unspentness.
package classification

import (
	"bytes"
	"errors"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
)

const MaxMoneySat int64 = 21_000_000 * 100_000_000

var (
	ErrConfig   = errors.New("invalid isolated classification configuration")
	ErrMaterial = errors.New("inconsistent Bitcoin classification material")
	ErrBudget   = errors.New("Bitcoin classification budget exceeded")
	ErrState    = errors.New("invalid Bitcoin classification fact state")
)

type TransactionKind string

const (
	Unknown    TransactionKind = "unknown"
	External   TransactionKind = "external"
	Controlled TransactionKind = "controlled"
	Mixed      TransactionKind = "mixed"
	Coinbase   TransactionKind = "coinbase"
)

type Reason string

const (
	UnknownInputOrBinding       Reason = "unknown_input_or_binding"
	UnauthorizedControlledSpend Reason = "unauthorized_controlled_spend"
	MixedControlledExternal     Reason = "mixed_controlled_external"
	CoinbaseUnsupported         Reason = "coinbase_unsupported"
	UnregisteredOrDisputed      Reason = "unregistered_or_disputed"
	BeforeEffectiveCheckpoint   Reason = "before_effective_checkpoint"
	PendingConfirmations        Reason = "pending_confirmations"
	BelowMinimum                Reason = "below_minimum"
	KnownSpent                  Reason = "known_spent"
)

type Outpoint struct {
	Genesis, TxID chainhash.Hash
	Vout          uint32
}
type InputFact struct {
	Prev      Outpoint
	Evidence  evidence.Ref
	AmountSat int64
	Script    []byte
	Position  evidence.Position
	Coinbase  bool
}
type Binding struct {
	Script               []byte
	Recipient            string
	Registered, Disputed bool
	CheckpointHeight     uint32
	CheckpointCanonical  bool
}
type RegistrySnapshot struct {
	Complete       bool
	Bindings       []Binding
	ControlScripts [][]byte
}
type Limits struct{ MaxInputs, MaxOutputs uint32 }

func DefaultLimits() Limits { return Limits{16, 64} }
func (l Limits) Validate() error {
	if l.MaxInputs == 0 || l.MaxInputs > 16 || l.MaxOutputs == 0 || l.MaxOutputs > 64 {
		return ErrConfig
	}
	return nil
}

type Context struct {
	Genesis                     chainhash.Hash
	RuleVersion                 uint32
	Position                    evidence.Position
	TipHeight, MinConfirmations uint32
	MinimumSat                  int64
	Limits                      Limits
	Inputs                      []InputFact
	Registry                    RegistrySnapshot
	// KnownSpent is positive, current selected-chain evidence supplied by the host.
	// An absent entry is never a verified unspent statement.
	KnownSpent []Outpoint
}
type OutputDecision struct {
	Outpoint                Outpoint
	AmountSat               int64
	Recipient               string
	Controlled              bool
	Reasons                 []Reason
	EligibleForCreditChecks bool
}
type Result struct {
	Kind     TransactionKind
	Outputs  []OutputDecision
	FeeSat   int64
	FeeKnown bool
}

func checkedAdd(a, b int64) (int64, error) {
	if a < 0 || b < 0 || a > MaxMoneySat || b > MaxMoneySat-a {
		return 0, ErrMaterial
	}
	return a + b, nil
}
func validateTx(tx *wire.MsgTx, l Limits) error {
	if err := l.Validate(); err != nil {
		return err
	}
	if tx == nil {
		return ErrMaterial
	}
	if uint64(len(tx.TxIn)) > uint64(l.MaxInputs) || uint64(len(tx.TxOut)) > uint64(l.MaxOutputs) || tx.SerializeSize() > evidence.MaxRawTxBytes {
		return ErrBudget
	}
	for _, in := range tx.TxIn {
		if in == nil {
			return ErrMaterial
		}
	}
	for _, out := range tx.TxOut {
		if out == nil {
			return ErrMaterial
		}
	}
	if err := blockchain.CheckTransactionSanity(btcutil.NewTx(tx)); err != nil {
		return errors.Join(ErrMaterial, err)
	}
	return nil
}
func (c Context) validate() error {
	if c.Genesis != *chaincfg.RegressionNetParams.GenesisHash || c.RuleVersion != 1 || c.Position.BlockHash == (chainhash.Hash{}) || c.TipHeight < c.Position.Height || c.MinConfirmations == 0 || c.MinimumSat <= 0 || c.MinimumSat > MaxMoneySat {
		return ErrConfig
	}
	if err := c.Limits.Validate(); err != nil {
		return err
	}
	// Registry construction has a separate bound; never accept unbounded input.
	if len(c.Registry.Bindings) > 4096 || len(c.Registry.ControlScripts) > 4096 || len(c.KnownSpent) > 512 || len(c.Inputs) > 16 {
		return ErrBudget
	}
	scripts := make(map[string]bool, len(c.Registry.Bindings))
	for _, b := range c.Registry.Bindings {
		if len(b.Script) == 0 || len(b.Script) > 10000 || scripts[string(b.Script)] || b.Registered && b.Recipient == "" {
			return ErrMaterial
		}
		scripts[string(b.Script)] = true
	}
	for _, s := range c.Registry.ControlScripts {
		if len(s) == 0 || len(s) > 10000 {
			return ErrMaterial
		}
	}
	return nil
}
func isControlled(script []byte, r RegistrySnapshot) bool {
	for _, b := range r.Bindings {
		if bytes.Equal(script, b.Script) {
			return true
		}
	}
	for _, s := range r.ControlScripts {
		if bytes.Equal(script, s) {
			return true
		}
	}
	return false
}
func before(a, b evidence.Position) bool {
	return a.BlockHash != (chainhash.Hash{}) && (a.Height < b.Height || a.Height == b.Height && a.BlockHash == b.BlockHash && a.TxIndex < b.TxIndex)
}
func ClassifyTransaction(tx *wire.MsgTx, c Context) (Result, error) {
	var result Result
	if err := c.validate(); err != nil {
		return result, err
	}
	if err := validateTx(tx, c.Limits); err != nil {
		return result, err
	}
	result.Kind = Unknown
	if blockchain.IsCoinBaseTx(tx) {
		result.Kind = Coinbase
	} else {
		complete := len(c.Inputs) == len(tx.TxIn)
		if len(c.Inputs) > len(tx.TxIn) {
			return result, ErrMaterial
		}
		var totalIn, totalOut int64
		controlled := 0
		for i, in := range c.Inputs {
			p := tx.TxIn[i].PreviousOutPoint
			if in.Prev != (Outpoint{c.Genesis, p.Hash, p.Index}) || !before(in.Position, c.Position) || len(in.Script) == 0 || len(in.Script) > 10000 {
				return result, ErrMaterial
			}
			if in.Coinbase && uint64(c.Position.Height) < uint64(in.Position.Height)+100 {
				return result, ErrMaterial
			}
			var err error
			totalIn, err = checkedAdd(totalIn, in.AmountSat)
			if err != nil {
				return result, err
			}
			if isControlled(in.Script, c.Registry) {
				controlled++
			}
		}
		for _, o := range tx.TxOut {
			var err error
			totalOut, err = checkedAdd(totalOut, o.Value)
			if err != nil {
				return result, err
			}
		}
		if complete {
			if totalOut > totalIn {
				return result, ErrMaterial
			}
			result.FeeSat = totalIn - totalOut
			result.FeeKnown = true
			if c.Registry.Complete {
				result.Kind = External
				if controlled > 0 {
					result.Kind = Controlled
					if controlled < len(c.Inputs) {
						result.Kind = Mixed
					}
				}
			}
		}
	}
	id := tx.TxHash()
	for i, out := range tx.TxOut {
		d := OutputDecision{Outpoint: Outpoint{c.Genesis, id, uint32(i)}, AmountSat: out.Value, Controlled: isControlled(out.PkScript, c.Registry)}
		switch result.Kind {
		case Unknown:
			d.Reasons = append(d.Reasons, UnknownInputOrBinding)
		case Controlled:
			d.Reasons = append(d.Reasons, UnauthorizedControlledSpend)
		case Mixed:
			d.Reasons = append(d.Reasons, MixedControlledExternal)
		case Coinbase:
			d.Reasons = append(d.Reasons, CoinbaseUnsupported)
		}
		var binding *Binding
		for j := range c.Registry.Bindings {
			if bytes.Equal(c.Registry.Bindings[j].Script, out.PkScript) {
				binding = &c.Registry.Bindings[j]
				break
			}
		}
		if binding == nil || !binding.Registered || binding.Disputed {
			d.Reasons = append(d.Reasons, UnregisteredOrDisputed)
		}
		if binding != nil && binding.Registered {
			d.Recipient = binding.Recipient
		}
		if binding == nil || !binding.CheckpointCanonical || c.Position.Height <= binding.CheckpointHeight {
			d.Reasons = append(d.Reasons, BeforeEffectiveCheckpoint)
		}
		if uint64(c.TipHeight)-uint64(c.Position.Height)+1 < uint64(c.MinConfirmations) {
			d.Reasons = append(d.Reasons, PendingConfirmations)
		}
		if out.Value < c.MinimumSat || out.Value == 0 {
			d.Reasons = append(d.Reasons, BelowMinimum)
		}
		for _, p := range c.KnownSpent {
			if p == d.Outpoint {
				d.Reasons = append(d.Reasons, KnownSpent)
				break
			}
		}
		d.EligibleForCreditChecks = len(d.Reasons) == 0
		result.Outputs = append(result.Outputs, d)
	}
	return result, nil
}

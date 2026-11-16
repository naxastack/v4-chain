// Package redemption owns public, bounded withdrawal contracts. It neither
// signs nor broadcasts and has no Cosmos, network, or private-share dependency.
package redemption

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"unicode/utf8"
)

const Prefix = "btc/redemption/v1/"
const MaxMoney uint64 = 21000000 * 100000000
const (
	Locked   = "Locked"
	Planned  = "Planned"
	Canceled = "Canceled"
	Revoked  = "Revoked"
)

var (
	ErrInvalid  = errors.New("invalid withdrawal contract")
	ErrState    = errors.New("inconsistent withdrawal state")
	ErrConflict = errors.New("withdrawal input or identifier already reserved")
	ErrLimit    = errors.New("withdrawal budget exceeded")
	ErrDisabled = errors.New("withdrawal requests disabled")
)

type Policy struct {
	Enabled                                                                                             bool
	MinimumOutputSat, MinGrossSat, MaxGrossSat, MinRate, MaxRate, MaxFeeSat, TTL, MaxOpen, PerOwnerOpen uint64
}

func DefaultPolicy() Policy {
	return Policy{false, 1000, 2000, 100000000, 1, 100, 100000, 100, 1024, 4}
}
func (p Policy) Validate() error {
	if p.MinimumOutputSat < 1000 || p.MinimumOutputSat > MaxMoney || p.MinGrossSat < p.MinimumOutputSat+1 || p.MaxGrossSat < p.MinGrossSat || p.MaxGrossSat > MaxMoney || p.MinRate < 1 || p.MaxRate < p.MinRate || p.MaxRate > 100 || p.MaxFeeSat == 0 || p.MaxFeeSat > 100000 || p.TTL == 0 || p.TTL > 100 || p.MaxOpen == 0 || p.MaxOpen > 1024 || p.PerOwnerOpen == 0 || p.PerOwnerOpen > 4 {
		return ErrInvalid
	}
	return nil
}

type Request struct {
	ID                                     [32]byte
	ChainID                                string
	Genesis                                chainhash.Hash
	Owner                                  string
	ClientID                               [16]byte
	Script                                 []byte
	GrossSat, MinReceiveSat, MaxFeeSat     uint64
	Policy                                 Policy
	PolicyVersion, CreatedHeight, Revision uint64
	State                                  string
}
type UTXO struct {
	CommitteeHash    [32]byte
	Outpoint         classification.Outpoint
	AmountSat        uint64
	Script           []byte
	WalletID, RootID [32]byte
	Epoch            uint64
	Path             []uint32
	Ref              evidence.Ref
}
type Plan struct {
	ID, RequestID                              [32]byte
	Revision, Height, Expiry                   uint64
	Inputs                                     []UTXO
	UnsignedTx                                 []byte
	ReceiveSat, FeeSat, ChangeSat, Rate, VSize uint64
	State                                      string
}

func P2TR(s []byte) bool { return len(s) == 34 && s[0] == 0x51 && s[1] == 32 }
func ValidateRequest(r Request) error {
	if r.Policy.Validate() != nil || !r.Policy.Enabled || r.ChainID == "" || len(r.ChainID) > 128 || r.Genesis != *chaincfg.RegressionNetParams.GenesisHash || !utf8.ValidString(r.ChainID) || !utf8.ValidString(r.Owner) || r.Owner == "" || len(r.Owner) > 128 || r.ClientID == ([16]byte{}) || !P2TR(r.Script) || r.GrossSat < r.Policy.MinGrossSat || r.GrossSat > r.Policy.MaxGrossSat || r.MinReceiveSat == 0 || r.MinReceiveSat >= r.GrossSat || r.MaxFeeSat == 0 || r.MaxFeeSat >= r.GrossSat || r.MaxFeeSat > r.Policy.MaxFeeSat || r.PolicyVersion == 0 || r.CreatedHeight == 0 {
		return ErrInvalid
	}
	return nil
}

type encoder struct{ bytes.Buffer }

func (e *encoder) n(n uint64) { _ = binary.Write(&e.Buffer, binary.BigEndian, n) }
func (e *encoder) b(b []byte) { e.n(uint64(len(b))); e.Write(b) }
func RequestID(r Request) [32]byte {
	var e encoder
	e.b([]byte("naxa/withdrawal/request/v1"))
	e.b([]byte(r.ChainID))
	e.b(r.Genesis[:])
	e.b([]byte(r.Owner))
	e.b(r.ClientID[:])
	return sha256.Sum256(e.Bytes())
}
func requestEncoding(r Request) []byte {
	var e encoder
	e.b([]byte(r.ChainID))
	e.b(r.Genesis[:])
	e.b([]byte(r.Owner))
	e.b(r.ClientID[:])
	e.b(r.Script)
	for _, n := range []uint64{r.GrossSat, r.MinReceiveSat, r.MaxFeeSat, r.PolicyVersion, r.CreatedHeight} {
		e.n(n)
	}
	p := r.Policy
	for _, n := range []uint64{p.MinimumOutputSat, p.MinGrossSat, p.MaxGrossSat, p.MinRate, p.MaxRate, p.MaxFeeSat, p.TTL, p.MaxOpen, p.PerOwnerOpen} {
		e.n(n)
	}
	if p.Enabled {
		e.n(1)
	} else {
		e.n(0)
	}
	return e.Bytes()
}
func PlanID(r Request, p Plan) [32]byte {
	var e encoder
	e.b([]byte("naxa/withdrawal/plan/v1/naxabtc/sighash-default"))
	e.b(requestEncoding(r))
	e.b(p.RequestID[:])
	for _, n := range []uint64{p.Revision, p.Height, p.Expiry, p.ReceiveSat, p.FeeSat, p.ChangeSat, p.Rate, p.VSize} {
		e.n(n)
	}
	e.n(uint64(len(p.Inputs)))
	for _, u := range p.Inputs {
		e.b(classification.OutpointKey(u.Outpoint))
		e.n(u.AmountSat)
		e.b(u.Script)
		e.b(u.WalletID[:])
		e.b(u.RootID[:])
		e.b(u.CommitteeHash[:])
		e.n(u.Epoch)
		e.n(uint64(len(u.Path)))
		for _, v := range u.Path {
			e.n(uint64(v))
		}
		e.b(u.Ref.Genesis[:])
		e.b(u.Ref.TxID[:])
		e.b(u.Ref.BlockHash[:])
		e.n(uint64(u.Ref.TxIndex))
	}
	e.b(p.UnsignedTx)
	return sha256.Sum256(e.Bytes())
}

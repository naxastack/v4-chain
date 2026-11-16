package registry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

const (
	AddressRegistryFormat   uint32 = 2
	MaxDerivedAllocations   uint32 = (1 << 31) - 65536
	MaxPublicRevisions      uint64 = 2*uint64(MaxDerivedAllocations) + MaxLegacyControlScripts
	MaxLegacyControlScripts uint64 = 128
	MaxDerivationAttempts   uint64 = 16
	addressPrefix                  = "btc/registry/v2/"
)

var (
	ErrInvalidIndexCandidate = errors.New("deterministically invalid address index candidate")
	ErrDerivationBlocked     = errors.New("bounded public derivation attempts exhausted")
)

// AddressRoot contains public data only. The host authenticates the active root
// against the committed TSS committee and certificate before invoking this port.
type AddressRoot struct {
	WalletID, RootID, Point, ChainCode []byte
	Epoch                              uint64
}
type AddressPolicy struct {
	Format                 uint32
	ChainID, Network       string
	Genesis                []byte
	Root                   AddressRoot
	GenerationRule, Branch uint32
	Enabled                bool
}
type DerivedBinding struct {
	Format                              uint32
	ChainID, Network                    string
	Genesis, Recipient                  []byte
	RequestID, AllocationIndex          uint64
	Path                                []uint32
	WalletID, RootID, RootBindingDigest []byte
	GenerationRule                      uint32
	InitialKeyEpoch                     uint64
	Script                              []byte
	RequestedAt                         Block
	Registration                        *Registration
}

// PublicDeriver must be deterministic, public-only and free of I/O. Only a
// failed index child/output may wrap ErrInvalidIndexCandidate; never a bad root.
type PublicDeriver interface {
	Derive(AddressRoot, []uint32) ([]byte, error)
}
type addressMetadata struct {
	LegacyIDReserve, LegacyEntries, LegacyControls, LegacyRegistrations          uint64
	LegacyDigest                                                                 []byte
	Policy                                                                       AddressPolicy
	PolicyVersion, NextIndex, NextRequest, Registrations, Revision, ControlCount uint64
	EventDigest, ControlDigest                                                   []byte
	SafetyStateVersion                                                           uint64
	Paused                                                                       bool
}

func addressKey(kind string, id []byte) []byte {
	return []byte(addressPrefix + kind + "/" + hex.EncodeToString(id))
}
func addressSequenceKey(kind string, n uint64) []byte {
	return []byte(fmt.Sprintf("%s%s/%020d", addressPrefix, kind, n))
}
func addressMetaKey() []byte { return []byte(addressPrefix + "metadata") }
func frame(b, v []byte) []byte {
	b = binary.BigEndian.AppendUint32(b, uint32(len(v)))
	return append(b, v...)
}
func rootBinding(p AddressPolicy) []byte {
	b := []byte("naxa/registry/root/v2")
	for _, v := range [][]byte{[]byte(p.ChainID), []byte(p.Network), p.Genesis, p.Root.WalletID, p.Root.RootID, p.Root.Point, p.Root.ChainCode} {
		b = frame(b, v)
	}
	b = binary.BigEndian.AppendUint32(b, p.GenerationRule)
	b = binary.BigEndian.AppendUint32(b, p.Branch)
	h := sha256.Sum256(b)
	return h[:]
}
func validateAddressPolicy(p AddressPolicy) error {
	genesis := chaincfg.RegressionNetParams.GenesisHash
	if p.Format != 2 || !text(p.ChainID) || p.Network != "regtest" || !bytes.Equal(p.Genesis, genesis[:]) || p.GenerationRule != 1 || p.Branch != 0 || len(p.Root.WalletID) != 32 || len(p.Root.RootID) != 32 || bytes.Equal(p.Root.RootID, make([]byte, 32)) || bytes.Equal(p.Root.WalletID, make([]byte, 32)) || len(p.Root.Point) != 33 || (p.Root.Point[0] != 2 && p.Root.Point[0] != 3) || len(p.Root.ChainCode) != 32 || p.Root.Epoch == 0 {
		return ErrEvidence
	}
	if _, err := btcec.ParsePubKey(p.Root.Point); err != nil {
		return ErrEvidence
	}
	return nil
}
func readAddressMeta(g getter) (addressMetadata, error) {
	var m addressMetadata
	b, e := g.Get(addressMetaKey())
	if e != nil {
		return m, e
	}
	if e = decode(b, &m); e != nil {
		return m, e
	}
	if validateAddressPolicy(m.Policy) != nil || m.PolicyVersion == 0 || m.NextIndex > 1<<31 || m.NextRequest+m.LegacyEntries > uint64(MaxDerivedAllocations) || m.Registrations > m.NextRequest || m.ControlCount != m.NextRequest+m.LegacyControls || m.Revision > MaxPublicRevisions || len(m.EventDigest) != 32 || len(m.ControlDigest) != 32 {
		return m, ErrState
	}
	if m.LegacyIDReserve > 100 || m.LegacyEntries > m.LegacyIDReserve || m.LegacyControls > 128 || m.LegacyRegistrations > m.LegacyEntries || (m.LegacyIDReserve == 0 && (m.LegacyEntries != 0 || m.LegacyControls != 0 || m.LegacyRegistrations != 0 || len(m.LegacyDigest) != 0)) || (m.LegacyIDReserve != 0 && len(m.LegacyDigest) != 32) {
		return m, ErrState
	}
	if ValidateAddressCounts(addressCounts(m)) != nil || addressRowCapacity(m, 0) != nil {
		return m, ErrState
	}
	return m, nil
}
func validRecipient(owner []byte) bool { return len(owner) > 0 && len(owner) <= 64 }
func validateActiveRoot(m addressMetadata, root AddressRoot) error {
	p := m.Policy
	p.Root = root
	if validateAddressPolicy(p) != nil || root.Epoch < m.Policy.Root.Epoch || !bytes.Equal(rootBinding(p), rootBinding(m.Policy)) {
		return ErrConflict
	}
	if !m.Policy.Enabled {
		return ErrDisabled
	}
	if m.Paused {
		return ErrNotReady
	}
	return nil
}

// ConfigureAddressPolicy is a storage operation, not a governance authorization
// check. The SDK host must enforce authority and authenticate Root beforehand.
func ConfigureAddressPolicy(s kv.Store, p AddressPolicy, expectedVersion uint64) error {
	if err := validateAddressPolicy(p); err != nil {
		return err
	}
	return s.Update(func(w kv.Writer) error {
		b, e := w.Get(addressMetaKey())
		if e != nil {
			return e
		}
		var m addressMetadata
		if b != nil {
			m, e = readAddressMeta(w)
			if e != nil {
				return e
			}
			if expectedVersion != m.PolicyVersion {
				return ErrConflict
			}
			if !bytes.Equal(rootBinding(p), rootBinding(m.Policy)) {
				if m.NextRequest != 0 || m.LegacyIDReserve != 0 {
					return ErrConflict
				}
				m.EventDigest = initialAddressDigest(p, "events")
				m.ControlDigest = initialAddressDigest(p, "controls")
			}
		} else {
			if expectedVersion != 0 {
				return ErrConflict
			}
			m.EventDigest = initialAddressDigest(p, "events")
			m.ControlDigest = initialAddressDigest(p, "controls")
		}
		if m.PolicyVersion == ^uint64(0) {
			return ErrCapacity
		}
		m.PolicyVersion++
		m.Policy = p
		reserve := uint64(1)
		if e = addressRowCapacity(m, reserve); e != nil {
			return e
		}
		if e = put(w, addressMetaKey(), m); e != nil {
			return e
		}
		return saveAddressManifest(w, m)
	})
}
func AddressSettings(s kv.Store) (p AddressPolicy, version uint64, err error) {
	err = s.View(func(r kv.Reader) error { m, e := readAddressMeta(r); p = m.Policy; version = m.PolicyVersion; return e })
	return
}
func readDerived(g getter, owner []byte) (*DerivedBinding, error) {
	b, e := g.Get(addressKey("account", owner))
	if e != nil || b == nil {
		return nil, e
	}
	var v DerivedBinding
	if e = decode(b, &v); e != nil {
		return nil, e
	}
	if v.Format != 2 || !bytes.Equal(v.Recipient, owner) || v.RequestID == 0 || v.AllocationIndex >= 1<<31 || len(v.Path) != 2 || v.Path[0] != 0 || v.Path[1] != uint32(v.AllocationIndex) || v.InitialKeyEpoch == 0 || len(v.RootBindingDigest) != 32 || len(v.Script) != 34 || v.Script[0] != 0x51 || v.Script[1] != 32 || !validBlock(v.RequestedAt) {
		return nil, ErrState
	}
	m, e := readAddressMeta(g)
	if e != nil {
		return nil, e
	}
	p := m.Policy
	if v.ChainID != p.ChainID || v.Network != p.Network || !bytes.Equal(v.Genesis, p.Genesis) || !bytes.Equal(v.WalletID, p.Root.WalletID) || !bytes.Equal(v.RootID, p.Root.RootID) || v.GenerationRule != p.GenerationRule || !bytes.Equal(v.RootBindingDigest, rootBinding(p)) || (v.RequestID <= m.LegacyIDReserve || v.RequestID > m.LegacyIDReserve+m.NextRequest) || v.AllocationIndex >= m.NextIndex {
		return nil, ErrState
	}
	for _, k := range [][]byte{addressSequenceKey("request", v.RequestID), addressSequenceKey("allocated-index", v.AllocationIndex)} {
		b, e := g.Get(k)
		if e != nil {
			return nil, e
		}
		if !bytes.Equal(b, owner) {
			return nil, ErrState
		}
	}
	b, e = g.Get(addressKey("controlled-script", v.Script))
	if e != nil {
		return nil, e
	}
	if !bytes.Equal(b, []byte{1}) {
		return nil, ErrState
	}
	if r := v.Registration; r != nil {
		if r.ID == 0 || (r.ID <= m.LegacyIDReserve || r.ID > m.LegacyIDReserve+m.Registrations) || !validPoint(r.ScanStartBlock) || !validBlock(r.RegisteredAt) || r.RegisteredAt.Height < v.RequestedAt.Height {
			return nil, ErrState
		}
		registrationOwner, e := g.Get(addressSequenceKey("registration", r.ID))
		if e != nil {
			return nil, e
		}
		if !bytes.Equal(registrationOwner, owner) {
			return nil, ErrState
		}
		b, e = g.Get(addressKey("registered-script", v.Script))
		if e != nil {
			return nil, e
		}
		if !bytes.Equal(b, owner) {
			return nil, ErrState
		}
	}
	return &v, nil
}
func GetDerived(s kv.Store, owner []byte) (v *DerivedBinding, err error) {
	if !validRecipient(owner) {
		return nil, ErrEvidence
	}
	err = s.View(func(r kv.Reader) error { var e error; v, e = readDerived(r, owner); return e })
	return
}
func LookupDerived(s kv.Store, script []byte) (v *DerivedBinding, err error) {
	err = s.View(func(r kv.Reader) error {
		owner, e := r.Get(addressKey("registered-script", script))
		if e != nil || owner == nil {
			return e
		}
		v, e = readDerived(r, owner)
		if e == nil && (v == nil || v.Registration == nil || !bytes.Equal(v.Script, script)) {
			return ErrState
		}
		return e
	})
	return
}
func ControlledDerived(s kv.Store, script []byte) (yes bool, err error) {
	err = s.View(func(r kv.Reader) error {
		b, e := r.Get(addressKey("controlled-script", script))
		yes = b != nil
		return e
	})
	return
}

// HasAddressPolicy distinguishes a new legacy-only chain from corrupt v2 state.
// An absent metadata key with orphaned v2 rows is not a legacy fallback.
func HasAddressPolicy(s kv.Store) (configured bool, err error) {
	err = s.View(func(r kv.Reader) error {
		b, e := r.Get(addressMetaKey())
		if e != nil {
			return e
		}
		if b != nil {
			configured = true
			_, e = readAddressMeta(r)
			return e
		}
		return r.ForEach([]byte(addressPrefix), func(_, _ []byte) error { return ErrState })
	})
	return
}

// addressStateRows describes storage, never a transaction admission quota.
func addressStateRows(m addressMetadata) uint64 {
	n, err := addressRows(m)
	if err != nil {
		return ^uint64(0)
	}
	return n
}
func addressRowCapacity(m addressMetadata, reserve uint64) error {
	n, err := addressRows(m)
	if err != nil {
		return err
	}
	_, err = checkedAdd(n, reserve)
	return err
}

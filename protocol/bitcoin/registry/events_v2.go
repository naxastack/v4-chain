package registry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

// RevisionKind values are part of the v2 canonical format; never renumber them.
type RevisionKind uint8

const (
	ControlAdded         RevisionKind = 1
	AddressRegistered    RevisionKind = 2
	AddressStatusChanged RevisionKind = 3
	LegacyImported       RevisionKind = 4
)

type LegacyBinding struct {
	Owner  []byte
	Record Record
}
type PublicRevision struct {
	Legacy                          *LegacyBinding
	ControlID                       uint64
	ProvenanceKind                  uint8
	RootBindingDigest               []byte
	Revision                        uint64
	Kind                            RevisionKind
	Script                          []byte
	Binding                         *DerivedBinding
	EventDigest, ControlDigest      []byte
	ControlCount, RegistrationCount uint64
}
type RegistryManifestV2 struct {
	LegacyIDReserve, LegacyEntries, LegacyControls, LegacyRegistrations uint64
	LegacyDigest                                                        []byte
	Format                                                              uint32
	ChainID, Network                                                    string
	Genesis, RootBindingDigest                                          []byte
	PolicyVersion, Revision, ControlCount, RegistrationCount            uint64
	EventDigest, ControlDigest                                          []byte
	SafetyStateVersion                                                  uint64
	Paused                                                              bool
}
type PublicRevisionPage struct {
	Reference RegistryManifestV2
	Events    []PublicRevision
}

func initialAddressDigest(p AddressPolicy, kind string) []byte {
	tag := "naxa/registry/events/v2"
	if kind == "controls" {
		tag = "naxa/registry/control/v2"
	}
	b := frame(nil, []byte(tag))
	b = frame(b, []byte(p.ChainID))
	b = append(b, p.Genesis...)
	b = frame(b, p.Root.WalletID)
	b = binary.BigEndian.AppendUint32(b, p.GenerationRule)
	h := sha256.Sum256(b)
	return h[:]
}

// canonicalBinding is the Registered payload in the approved field order.
// Requested controls use their separate payload and never expose the recipient.
func canonicalBinding(v *DerivedBinding) []byte {
	if v == nil || v.Registration == nil {
		return nil
	}
	r := v.Registration
	b := binary.BigEndian.AppendUint64(nil, r.ID)
	b = frame(b, v.Recipient)
	b = frame(b, v.Script)
	b = binary.BigEndian.AppendUint64(b, v.RequestID)
	b = frame(b, v.WalletID)
	b = frame(b, v.RootID)
	b = binary.BigEndian.AppendUint32(b, uint32(len(v.Path)))
	for _, i := range v.Path {
		b = binary.BigEndian.AppendUint32(b, i)
	}
	b = binary.BigEndian.AppendUint32(b, v.GenerationRule)
	b = binary.BigEndian.AppendUint64(b, v.InitialKeyEpoch)
	b = binary.BigEndian.AppendUint64(b, v.RequestedAt.Height)
	b = frame(b, v.RequestedAt.Hash)
	b = binary.BigEndian.AppendUint64(b, r.RegisteredAt.Height)
	b = frame(b, r.RegisteredAt.Hash)
	b = binary.BigEndian.AppendUint32(b, r.ScanStartBlock.Height)
	b = frame(b, r.ScanStartBlock.Hash)
	return b
}
func canonicalRevision(v PublicRevision) []byte {
	var payload []byte
	if v.Kind == ControlAdded {
		payload = binary.BigEndian.AppendUint64(payload, v.ControlID)
		payload = frame(payload, v.Script)
		payload = append(payload, v.ProvenanceKind)
		payload = frame(payload, v.RootBindingDigest)
	} else if v.Kind == LegacyImported {
		payload = canonicalLegacy(v.Legacy)

	} else {
		payload = canonicalBinding(v.Binding)
	}
	b := binary.BigEndian.AppendUint16(nil, 2)
	b = binary.BigEndian.AppendUint64(b, v.Revision)
	b = append(b, byte(v.Kind))
	return frame(b, payload)
}

// VerifyPublicRevision checks a single contiguous digest step using no SDK/RPC.
// The reader additionally validates binding semantics and the pinned manifest.
func VerifyPublicRevision(previous RegistryManifestV2, v PublicRevision) (RegistryManifestV2, error) {
	if previous.LegacyIDReserve > 100 || previous.LegacyEntries > previous.LegacyIDReserve || previous.LegacyRegistrations > previous.LegacyEntries || previous.LegacyRegistrations > previous.RegistrationCount || previous.LegacyControls > 128 || previous.LegacyControls > previous.ControlCount || previous.ControlCount > uint64(MaxDerivedAllocations)+MaxLegacyControlScripts || previous.RegistrationCount > uint64(MaxDerivedAllocations) || previous.RegistrationCount > previous.ControlCount {
		return previous, ErrEvidence
	}
	if previous.Format != 2 || previous.Revision == MaxPublicRevisions || v.Revision != previous.Revision+1 || v.Kind < ControlAdded || v.Kind > LegacyImported || len(previous.EventDigest) != 32 || len(previous.ControlDigest) != 32 {
		return previous, ErrEvidence
	}
	if v.Kind != AddressStatusChanged && !((len(v.Script) == 34 && v.Script[0] == 0x51 && v.Script[1] == 32) || (len(v.Script) == 22 && v.Script[0] == 0 && v.Script[1] == 20 && (v.Kind == LegacyImported || v.Kind == ControlAdded && v.ProvenanceKind == 2))) {
		return previous, ErrEvidence
	}
	controlCount := previous.ControlCount
	registered := previous.RegistrationCount
	if v.Kind == ControlAdded {
		if v.Legacy != nil || v.Binding != nil || v.ControlID != controlCount+1 || !((v.ProvenanceKind == 1 && len(v.Script) == 34 && bytes.Equal(v.RootBindingDigest, previous.RootBindingDigest)) || (v.ProvenanceKind == 2 && previous.LegacyIDReserve != 0 && len(v.Script) == 22 && len(v.RootBindingDigest) == 0)) {
			return previous, ErrEvidence
		}
		if v.ProvenanceKind == 2 {
			previous.LegacyControls++
			if previous.LegacyControls > 128 {
				return previous, ErrEvidence
			}
		}
		controlCount++
	} else if v.Kind == AddressRegistered {
		if v.Legacy != nil || v.ControlID != 0 || v.ProvenanceKind != 0 || len(v.RootBindingDigest) != 0 || v.Binding == nil || v.Binding.Registration == nil || v.Binding.Registration.ID != previous.LegacyIDReserve+(registered-previous.LegacyRegistrations)+1 || !bytes.Equal(v.Binding.Script, v.Script) || !bytes.Equal(v.Binding.Genesis, previous.Genesis) || v.Binding.ChainID != previous.ChainID || !bytes.Equal(v.Binding.RootBindingDigest, previous.RootBindingDigest) {
			return previous, ErrEvidence
		}
		binding := v.Binding
		r := binding.Registration
		if binding.Format != 2 || binding.Network != previous.Network || !validRecipient(binding.Recipient) || len(binding.WalletID) != 32 || len(binding.RootID) != 32 || binding.RequestID == 0 || binding.InitialKeyEpoch == 0 || binding.GenerationRule != 1 || binding.AllocationIndex >= 1<<31 || len(binding.Path) != 2 || binding.Path[0] != 0 || binding.Path[1] != uint32(binding.AllocationIndex) || !validBlock(binding.RequestedAt) || !validBlock(r.RegisteredAt) || r.RegisteredAt.Height < binding.RequestedAt.Height || !validPoint(r.ScanStartBlock) {
			return previous, ErrEvidence
		}
		registered++
	} else if v.Kind == LegacyImported {
		if v.Legacy == nil || v.Binding != nil || v.ControlID != 0 || v.ProvenanceKind != 0 || len(v.RootBindingDigest) != 0 || !validLegacyBinding(*v.Legacy) || !bytes.Equal(v.Script, v.Legacy.Record.Entry.Script) || v.Legacy.Record.Registration.ID != previous.LegacyRegistrations+1 || v.Legacy.Record.Registration.ID > previous.LegacyIDReserve {
			return previous, ErrEvidence
		}
		previous.LegacyRegistrations++
		registered++
	} else if v.Kind == AddressStatusChanged {
		return previous, ErrEvidence
	} else {
		return previous, ErrEvidence
	} // Legacy requires its explicit codec.
	event := sha256.Sum256(append(append(frame(nil, []byte("naxa/registry/revision/v2")), previous.EventDigest...), frame(nil, canonicalRevision(v))...))
	control := bytes.Clone(previous.ControlDigest)
	if v.Kind == ControlAdded {
		b := append(frame(nil, []byte("naxa/registry/control/v2")), control...)
		b = binary.BigEndian.AppendUint64(b, controlCount)
		b = frame(b, v.Script)
		h := sha256.Sum256(b)
		control = h[:]
	}
	if !bytes.Equal(event[:], v.EventDigest) || !bytes.Equal(control, v.ControlDigest) || v.ControlCount != controlCount || v.RegistrationCount != registered {
		return previous, ErrEvidence
	}
	previous.Revision = v.Revision
	previous.EventDigest = event[:]
	previous.ControlDigest = control
	previous.ControlCount = controlCount
	previous.RegistrationCount = registered
	return previous, nil
}
func addressManifest(m addressMetadata) RegistryManifestV2 {
	return RegistryManifestV2{LegacyIDReserve: m.LegacyIDReserve, LegacyEntries: m.LegacyEntries, LegacyControls: m.LegacyControls, LegacyRegistrations: m.LegacyRegistrations, LegacyDigest: m.LegacyDigest, Format: 2, ChainID: m.Policy.ChainID, Network: m.Policy.Network, Genesis: m.Policy.Genesis, RootBindingDigest: rootBinding(m.Policy), PolicyVersion: m.PolicyVersion, Revision: m.Revision, ControlCount: m.ControlCount, RegistrationCount: m.Registrations + m.LegacyRegistrations, EventDigest: m.EventDigest, ControlDigest: m.ControlDigest, SafetyStateVersion: m.SafetyStateVersion, Paused: m.Paused}
}
func manifestV2Key(m RegistryManifestV2) []byte {
	return []byte(fmt.Sprintf("%smanifest/%020d/%020d/%020d", addressPrefix, m.Revision, m.PolicyVersion, m.SafetyStateVersion))
}
func saveAddressManifest(w kv.Writer, m addressMetadata) error {
	v := addressManifest(m)
	return put(w, manifestV2Key(v), v)
}
func appendAddressRevision(w kv.Writer, m *addressMetadata, kind RevisionKind, script []byte, binding *DerivedBinding) error {
	return appendRegistryEvent(w, m, PublicRevision{Kind: kind, Script: script, Binding: binding})
}
func appendRegistryEvent(w kv.Writer, m *addressMetadata, eventRecord PublicRevision) error {
	kind, script := eventRecord.Kind, eventRecord.Script
	if m.Revision >= MaxPublicRevisions {
		return ErrCapacity
	}
	previous := addressManifest(*m)
	v := eventRecord
	v.Revision = m.Revision + 1
	v.ControlCount = m.ControlCount
	v.RegistrationCount = m.Registrations + m.LegacyRegistrations
	if kind == ControlAdded {
		v.ControlID = m.ControlCount
		if v.ProvenanceKind == 0 {
			v.ProvenanceKind = 1
			v.RootBindingDigest = rootBinding(m.Policy)
		}
	}
	b := append(frame(nil, []byte("naxa/registry/revision/v2")), m.EventDigest...)
	b = append(b, frame(nil, canonicalRevision(v))...)
	event := sha256.Sum256(b)
	v.EventDigest = event[:]
	v.ControlDigest = m.ControlDigest
	if kind == ControlAdded {
		b = append(frame(nil, []byte("naxa/registry/control/v2")), m.ControlDigest...)
		b = binary.BigEndian.AppendUint64(b, m.ControlCount)
		b = frame(b, script)
		control := sha256.Sum256(b)
		v.ControlDigest = control[:]
		previous.ControlCount--
		if v.ProvenanceKind == 2 {
			previous.LegacyControls--
		}
	} else if kind == AddressRegistered {
		previous.RegistrationCount--
	} else if kind == LegacyImported {
		previous.RegistrationCount--
		previous.LegacyRegistrations--
	}
	if _, e := VerifyPublicRevision(previous, v); e != nil {
		return e
	}
	raw, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if len(raw) > 2048 {
		return ErrCapacity
	}
	next := *m
	next.Revision = v.Revision
	next.EventDigest = v.EventDigest
	next.ControlDigest = v.ControlDigest
	reserve := uint64(1)
	if e = addressRowCapacity(next, reserve); e != nil {
		return e
	}
	if e = w.Put(addressSequenceKey("revision", v.Revision), raw); e != nil {
		return e
	}
	if e = put(w, addressMetaKey(), next); e != nil {
		return e
	}
	if e = saveAddressManifest(w, next); e != nil {
		return e
	}
	*m = next
	return nil
}

func CaptureManifestV2(s kv.Store) (out RegistryManifestV2, err error) {
	err = s.View(func(r kv.Reader) error {
		m, e := readAddressMeta(r)
		if e != nil {
			return e
		}
		out = addressManifest(m)
		return nil
	})
	return
}

// PagePublicRevisions uses point reads only, not a full-store capture. The host
// pins its SDK query height; the retained manifest also protects historical ends.
func PagePublicRevisions(s kv.Store, ref RegistryManifestV2, after uint64, limit uint32) (out PublicRevisionPage, err error) {
	if ref.Format != 2 || after > ref.Revision || limit == 0 || limit > 128 {
		return out, ErrEvidence
	}
	err = s.View(func(r kv.Reader) error {
		b, e := r.Get(manifestV2Key(ref))
		if e != nil {
			return e
		}
		var stored RegistryManifestV2
		if e = decode(b, &stored); e != nil {
			return e
		}
		if !same(stored, ref) {
			return ErrEvidence
		}
		out.Reference = stored
		out.Events = make([]PublicRevision, 0, limit)
		base, e := json.Marshal(out)
		if e != nil {
			return e
		}
		used := len(base)
		for n := after + 1; n <= ref.Revision && len(out.Events) < int(limit); n++ {
			b, e := r.Get(addressSequenceKey("revision", n))
			if e != nil {
				return e
			}
			if len(b) == 0 || len(b) > 2048 {
				return ErrState
			}
			if used+len(b)+1 > 256<<10 {
				break
			}
			var v PublicRevision
			if e = decode(b, &v); e != nil {
				return e
			}
			if v.Revision != n {
				return ErrState
			}
			out.Events = append(out.Events, v)
			used += len(b) + 1
		}
		return nil
	})
	return
}

// InitialPublicManifest constructs the documented digest seed for a pinned
// public rebuild. Wallet/rule must come from that same authenticated reference.
func InitialPublicManifest(ref RegistryManifestV2, wallet []byte, rule uint32) (RegistryManifestV2, error) {
	if ref.Format != 2 || len(wallet) != 32 || rule != 1 {
		return RegistryManifestV2{}, ErrEvidence
	}
	policy := AddressPolicy{ChainID: ref.ChainID, Genesis: ref.Genesis, Root: AddressRoot{WalletID: wallet}, GenerationRule: rule}
	ref.Revision = 0
	ref.ControlCount = 0
	ref.RegistrationCount = 0
	ref.LegacyControls = 0
	ref.LegacyRegistrations = 0
	ref.EventDigest = initialAddressDigest(policy, "events")
	ref.ControlDigest = initialAddressDigest(policy, "controls")
	return ref, nil
}

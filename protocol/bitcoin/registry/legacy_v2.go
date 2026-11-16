package registry

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"sort"
)

// readerStore lets legacy's bounded audit use the SAME transaction snapshot.
// It must never create another backend transaction or mutate through Export.
type readerStore struct{ r kv.Reader }

func (s readerStore) View(f func(kv.Reader) error) error { return f(s.r) }
func (s readerStore) Update(func(kv.Writer) error) error { return ErrUnauthorized }

type legacyOwnerEntry struct {
	Owner []byte
	Entry Entry
}

func validLegacyBinding(b LegacyBinding) bool {
	r := b.Record
	p := r.Registration
	return validRecipient(b.Owner) && entryValid(r.Entry) && r.RequestID > 0 && validBlock(r.RequestedAt) && p != nil && p.ID > 0 && validPoint(p.ScanStartBlock) && validBlock(p.RegisteredAt) && p.RegisteredAt.Height >= r.RequestedAt.Height
}
func canonicalLegacy(v *LegacyBinding) []byte {
	if v == nil || v.Record.Registration == nil {
		return nil
	}
	r := v.Record
	e := r.Entry
	p := r.Registration
	b := binary.BigEndian.AppendUint64(nil, r.RequestID)
	for _, x := range [][]byte{v.Owner, []byte(e.Recipient), e.Script, []byte(e.CustodyKeyID), []byte(e.DerivationReference), []byte(e.GenerationReference)} {
		b = frame(b, x)
	}
	b = binary.BigEndian.AppendUint64(b, e.KeyEpoch)
	b = binary.BigEndian.AppendUint32(b, e.RuleVersion)
	b = binary.BigEndian.AppendUint64(b, r.RequestedAt.Height)
	b = frame(b, r.RequestedAt.Hash)
	b = binary.BigEndian.AppendUint64(b, p.ID)
	b = binary.BigEndian.AppendUint32(b, p.ScanStartBlock.Height)
	b = frame(b, p.ScanStartBlock.Hash)
	b = binary.BigEndian.AppendUint64(b, p.RegisteredAt.Height)
	b = frame(b, p.RegisteredAt.Hash)
	return append(b, 0)
}
func registeredID(m RegistryManifestV2, id uint64) bool {
	if id == 0 {
		return false
	}
	if id <= m.LegacyIDReserve {
		return id <= m.LegacyRegistrations
	}
	return id-m.LegacyIDReserve <= m.RegistrationCount-m.LegacyRegistrations
}
func legacyImage(r kv.Reader) (image, []byte, error) {
	var x image
	raw, e := Export(readerStore{r})
	if e != nil {
		return x, nil, e
	}
	if e = json.Unmarshal(raw, &x); e != nil {
		return x, nil, e
	}
	m, e := readMeta(r)
	return x, m.ConfigDigest, e
}

// MigrateApprovedLegacy changes only v2 projections/events. The original V1
// namespace, request IDs, checkpoints, disputes and generator rules stay intact.
// The host canonicalizer supplies SDK account bytes, never caller-selected IDs.
func MigrateApprovedLegacy(s kv.Store, canonical func(string) ([]byte, error)) error {
	if canonical == nil {
		return ErrEvidence
	}
	return s.Update(func(w kv.Writer) error {
		r, ok := w.(kv.Reader)
		if !ok {
			return ErrState
		}
		m, e := readAddressMeta(w)
		if e != nil {
			return e
		}
		x, digest, e := legacyImage(r)
		if e != nil {
			return e
		}
		if x.Config.ChainID != m.Policy.ChainID || x.Config.Network != m.Policy.Network || !bytes.Equal(x.Config.Genesis, m.Policy.Genesis) {
			return ErrConflict
		}
		if m.LegacyIDReserve != 0 {
			return validateLegacyProjection(r, m)
		}
		if len(x.Config.Entries) == 0 && len(x.Config.ControlScripts) == 0 {
			return nil
		}
		if m.NextRequest != 0 || m.Registrations != 0 || m.Revision != 0 || len(x.Config.Entries) > int(MaxDerivedAllocations) {
			return ErrConflict
		}
		m.LegacyIDReserve = uint64(x.Config.MaxAddresses)
		m.LegacyEntries = uint64(len(x.Config.Entries))
		m.LegacyDigest = digest
		seen := map[string]bool{} // Legacy has at most 100 approved entries.
		for _, entry := range x.Config.Entries {
			owner, e := canonical(entry.Recipient)
			if e != nil {
				return e
			}
			if !validRecipient(owner) || seen[string(owner)] {
				return ErrConflict
			}
			seen[string(owner)] = true
			if e = put(w, addressKey("legacy-entry", owner), legacyOwnerEntry{owner, entry}); e != nil {
				return e
			}
		}
		if e = put(w, addressMetaKey(), m); e != nil {
			return e
		}
		if e = saveAddressManifest(w, m); e != nil {
			return e
		}
		for _, script := range x.Config.ControlScripts {
			if e = w.Put(addressKey("controlled-script", script), []byte{1}); e != nil {
				return e
			}
			m.ControlCount++
			m.LegacyControls++
			if e = appendRegistryEvent(w, &m, PublicRevision{Kind: ControlAdded, Script: script, ProvenanceKind: 2}); e != nil {
				return e
			}
		}
		return syncLegacyRecords(w, &m, x.Records, 0)
	})
}
func LegacyEntryForOwner(s kv.Store, owner []byte) (out Entry, found bool, err error) {
	if !validRecipient(owner) {
		return out, false, ErrEvidence
	}
	err = s.View(func(r kv.Reader) error { var e error; out, found, e = readLegacyOwner(r, owner); return e })
	return
}
func readLegacyOwner(g getter, owner []byte) (Entry, bool, error) {
	b, e := g.Get(addressKey("legacy-entry", owner))
	if e != nil || b == nil {
		return Entry{}, false, e
	}
	var v legacyOwnerEntry
	if e = decode(b, &v); e != nil {
		return Entry{}, false, e
	}
	if !bytes.Equal(v.Owner, owner) || !entryValid(v.Entry) {
		return Entry{}, false, ErrState
	}
	original, e := readEntry(g, v.Entry.Recipient)
	if e != nil || !same(original, v.Entry) {
		return Entry{}, false, ErrState
	}
	return v.Entry, true, nil
}
func readLegacyRegistration(g getter, id uint64) (*LegacyBinding, error) {
	raw, e := g.Get(addressSequenceKey("legacy-registration", id))
	if e != nil || raw == nil {
		return nil, e
	}
	var v LegacyBinding
	if e = decode(raw, &v); e != nil {
		return nil, e
	}
	if !validLegacyBinding(v) || v.Record.Registration.ID != id {
		return nil, ErrState
	}
	m, e := readAddressMeta(g)
	if e != nil {
		return nil, e
	}
	if id > m.LegacyIDReserve || id > m.LegacyRegistrations {
		return nil, ErrState
	}
	index, e := g.Get(addressKey("legacy-registered-script", v.Record.Entry.Script))
	if e != nil {
		return nil, e
	}
	if len(index) != 8 || binary.BigEndian.Uint64(index) != id {
		return nil, ErrState
	}
	entry, found, e := readLegacyOwner(g, v.Owner)
	if e != nil {
		return nil, e
	}
	if !found || !same(entry, v.Record.Entry) {
		return nil, ErrState
	}
	return &v, nil
}
func LookupLegacyProjection(s kv.Store, script []byte) (out *LegacyBinding, err error) {
	err = s.View(func(r kv.Reader) error {
		b, e := r.Get(addressKey("legacy-registered-script", script))
		if e != nil || b == nil {
			return e
		}
		if len(b) != 8 {
			return ErrState
		}
		out, e = readLegacyRegistration(r, binary.BigEndian.Uint64(b))
		if e != nil {
			return e
		}
		if out == nil || !bytes.Equal(script, out.Record.Entry.Script) {
			return ErrState
		}
		return nil
	})
	return
}

// SyncLegacyRegistry must share the outer SDK transaction with V1 Finalize or
// header reconciliation. It never silently accepts changed approved manifests.
func SyncLegacyRegistry(s kv.Store, revision uint64) error {
	return s.Update(func(w kv.Writer) error {
		r, ok := w.(kv.Reader)
		if !ok {
			return ErrState
		}
		m, e := readAddressMeta(w)
		if e != nil {
			return e
		}
		if m.LegacyIDReserve == 0 {
			return nil
		}
		x, digest, e := legacyImage(r)
		if e != nil {
			return e
		}
		if !bytes.Equal(digest, m.LegacyDigest) {
			return ErrConflict
		}
		return syncLegacyRecords(w, &m, x.Records, revision)
	})
}
func syncLegacyRecords(w kv.Writer, m *addressMetadata, records []Record, revision uint64) error {
	sort.Slice(records, func(i, j int) bool {
		a, b := records[i].Registration, records[j].Registration
		if a == nil {
			return false
		}
		if b == nil {
			return true
		}
		return a.ID < b.ID
	})
	for _, record := range records {
		if record.Registration == nil {
			continue
		}
		id := record.Registration.ID
		previous, e := readLegacyRegistration(w, id)
		if e != nil {
			return e
		}
		if previous == nil {
			if id != m.LegacyRegistrations+1 || id > m.LegacyIDReserve {
				return ErrConflict
			}
			// Approved ownership is canonicalized during the bounded migration, never
			// guessed from a local wallet or newly supplied finalizer payload.
			r, ok := w.(kv.Reader)
			if !ok {
				return ErrState
			}
			var owner []byte
			e = r.ForEach([]byte(addressPrefix+"legacy-entry/"), func(_, raw []byte) error {
				var v legacyOwnerEntry
				if e := decode(raw, &v); e != nil {
					return e
				}
				if v.Entry.Recipient == record.Entry.Recipient {
					owner = v.Owner
				}
				return nil
			})
			if e != nil {
				return e
			}
			if !validRecipient(owner) {
				return ErrState
			}
			b := &LegacyBinding{Owner: owner, Record: record}
			if !validLegacyBinding(*b) {
				return ErrState
			}
			if e = put(w, addressSequenceKey("legacy-registration", id), b); e != nil {
				return e
			}
			raw := binary.BigEndian.AppendUint64(nil, id)
			if e = w.Put(addressKey("legacy-registered-script", record.Entry.Script), raw); e != nil {
				return e
			}
			m.LegacyRegistrations++
			if e = appendRegistryEvent(w, m, PublicRevision{Kind: LegacyImported, Script: record.Entry.Script, Legacy: b}); e != nil {
				return e
			}
		} else {
			if !same(previous.Record, record) {
				return ErrConflict
			}

		}
	}
	return nil
}
func pauseAddressWriter(w kv.Writer, m *addressMetadata) error {
	if m.Paused {
		return nil
	}
	m.Paused = true
	if m.SafetyStateVersion == ^uint64(0) {
		return ErrCapacity
	}
	m.SafetyStateVersion++
	if e := addressRowCapacity(*m, 0); e != nil {
		return e
	}
	if e := put(w, addressMetaKey(), m); e != nil {
		return e
	}
	return saveAddressManifest(w, *m)
}
func validateLegacyProjection(r kv.Reader, m addressMetadata) error {
	if m.LegacyIDReserve == 0 {
		b, e := r.Get(metaKey)
		if e != nil {
			return e
		}
		if b == nil {
			return nil
		}
		x, _, e := legacyImage(r)
		if e != nil {
			return e
		}
		if len(x.Config.Entries) != 0 || len(x.Config.ControlScripts) != 0 || len(x.Records) != 0 {
			return ErrConflict
		}
		return nil
	}
	x, digest, e := legacyImage(r)
	if e != nil {
		return e
	}
	if !bytes.Equal(digest, m.LegacyDigest) || uint64(x.Config.MaxAddresses) != m.LegacyIDReserve || uint64(len(x.Config.Entries)) != m.LegacyEntries || uint64(len(x.Config.ControlScripts)) != m.LegacyControls || x.Version != m.LegacyRegistrations {
		return ErrState
	}
	seen := map[string]bool{}
	if e = r.ForEach([]byte(addressPrefix+"legacy-entry/"), func(k, b []byte) error {
		var v legacyOwnerEntry
		if e := decode(b, &v); e != nil {
			return e
		}
		if !validRecipient(v.Owner) || !bytes.Equal(k, addressKey("legacy-entry", v.Owner)) || seen[v.Entry.Recipient] {
			return ErrState
		}
		entry, e := readEntry(r, v.Entry.Recipient)
		if e != nil {
			return e
		}
		if !same(entry, v.Entry) {
			return ErrState
		}
		seen[v.Entry.Recipient] = true
		return nil
	}); e != nil {
		return e
	}
	if len(seen) != len(x.Config.Entries) {
		return ErrState
	}
	for _, script := range x.Config.ControlScripts {
		b, e := r.Get(addressKey("controlled-script", script))
		if e != nil {
			return e
		}
		if !bytes.Equal(b, []byte{1}) {
			return ErrState
		}
	}
	for _, record := range x.Records {
		if record.Registration == nil {
			continue
		}
		copy, e := readLegacyRegistration(r, record.Registration.ID)
		if e != nil {
			return e
		}
		if copy == nil || !same(copy.Record, record) {
			return ErrState
		}
		index, e := r.Get(addressKey("legacy-registered-script", record.Entry.Script))
		if e != nil {
			return e
		}
		if len(index) != 8 || binary.BigEndian.Uint64(index) != record.Registration.ID {
			return ErrState
		}
	}
	return nil
}

func sameLegacyImmutable(a, b LegacyBinding) bool {
	if !bytes.Equal(a.Owner, b.Owner) || a.Record.Registration == nil || b.Record.Registration == nil {
		return false
	}
	ar, br := *a.Record.Registration, *b.Record.Registration
	a.Record.Registration = &ar
	b.Record.Registration = &br
	return same(a, b)
}
func ValidateLegacyOwners(s kv.Store, canonical func(string) ([]byte, error)) error {
	if canonical == nil {
		return ErrEvidence
	}
	return s.View(func(r kv.Reader) error {
		m, e := readAddressMeta(r)
		if e != nil {
			return e
		}
		if e = validateLegacyProjection(r, m); e != nil {
			return e
		}
		return r.ForEach([]byte(addressPrefix+"legacy-entry/"), func(_, b []byte) error {
			var v legacyOwnerEntry
			if e := decode(b, &v); e != nil {
				return e
			}
			owner, e := canonical(v.Entry.Recipient)
			if e != nil {
				return e
			}
			if !bytes.Equal(owner, v.Owner) {
				return ErrConflict
			}
			return nil
		})
	})
}

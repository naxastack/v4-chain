package registry

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"io"
	"strings"
)

const MaxDerivedSnapshotBytes = 128 << 20
const MaxDerivedSnapshotRows = 100000

type addressSnapshotRow struct{ Key, Value []byte }

func auditDerivedState(r kv.Reader) error {
	m, e := readAddressMeta(r)
	if e != nil {
		return e
	}
	if m.NextIndex < m.NextRequest || m.NextIndex > m.NextRequest*MaxDerivationAttempts {
		return ErrState
	}
	counts := map[string]uint64{} // Fixed namespace names only, never a full KV image.
	var previousManifest *RegistryManifestV2
	total := uint64(0)
	if e = r.ForEach([]byte(addressPrefix), func(key, value []byte) error {
		total++
		if len(key) > 256 || len(value) == 0 || len(value) > MaxSnapshotBytes {
			return ErrState
		}
		kind := strings.Split(strings.TrimPrefix(string(key), addressPrefix), "/")[0]
		switch kind {
		case "metadata", "account", "request", "allocated-index", "skipped-index", "controlled-script", "registered-script", "registration", "revision", "legacy-entry", "legacy-registration", "legacy-registered-script":
		case "manifest":
			var v RegistryManifestV2
			if e := decode(value, &v); e != nil {
				return e
			}
			if !bytes.Equal(key, manifestV2Key(v)) || v.Format != 2 || v.ChainID != m.Policy.ChainID || v.Network != m.Policy.Network || !bytes.Equal(v.Genesis, m.Policy.Genesis) || v.Revision > m.Revision || v.PolicyVersion == 0 || v.PolicyVersion > m.PolicyVersion || v.SafetyStateVersion > m.SafetyStateVersion || len(v.RootBindingDigest) != 32 || len(v.EventDigest) != 32 || len(v.ControlDigest) != 32 || v.ControlCount > m.ControlCount || v.RegistrationCount > m.Registrations+m.LegacyRegistrations {
				return ErrState
			}
			if v.Revision > 0 {
				b, e := r.Get(addressSequenceKey("revision", v.Revision))
				if e != nil {
					return e
				}
				var last PublicRevision
				if e = decode(b, &last); e != nil {
					return e
				}
				if !bytes.Equal(v.EventDigest, last.EventDigest) || !bytes.Equal(v.ControlDigest, last.ControlDigest) || v.ControlCount != last.ControlCount || v.RegistrationCount != last.RegistrationCount || !bytes.Equal(v.RootBindingDigest, rootBinding(m.Policy)) {
					return ErrState
				}
			} else if v.ControlCount != 0 || v.RegistrationCount != 0 {
				return ErrState
			}
			if previousManifest == nil {
				if v.Revision != 0 || v.PolicyVersion != 1 || v.SafetyStateVersion != 0 {
					return ErrState
				}
			} else {
				p := previousManifest
				if v.Revision < p.Revision || v.PolicyVersion < p.PolicyVersion || v.SafetyStateVersion < p.SafetyStateVersion {
					return ErrState
				}
				dr, dp, ds := v.Revision-p.Revision, v.PolicyVersion-p.PolicyVersion, v.SafetyStateVersion-p.SafetyStateVersion
				if dr > 1 || dp > 1 || ds > 1 || dr+dp+ds != 1 {
					return ErrState
				}
			}
			copy := v
			previousManifest = &copy
		default:
			return ErrState
		}
		counts[kind]++
		return nil
	}); e != nil {
		return e
	}
	if counts["metadata"] != 1 || counts["account"] != m.NextRequest || counts["request"] != m.NextRequest || counts["allocated-index"] != m.NextRequest || counts["skipped-index"] != m.NextIndex-m.NextRequest || counts["controlled-script"] != m.ControlCount || counts["registered-script"] != m.Registrations || counts["registration"] != m.Registrations || counts["revision"] != m.Revision || counts["legacy-entry"] != m.LegacyEntries || counts["legacy-registration"] != m.LegacyRegistrations || counts["legacy-registered-script"] != m.LegacyRegistrations {
		return ErrState
	}
	if total != addressStateRows(m) || counts["manifest"] != m.Revision+m.PolicyVersion+m.SafetyStateVersion {
		return ErrState
	}
	if previousManifest == nil || previousManifest.Revision != m.Revision || previousManifest.PolicyVersion != m.PolicyVersion || previousManifest.SafetyStateVersion != m.SafetyStateVersion {
		return ErrState
	}
	for id := uint64(1); id <= m.NextRequest; id++ {
		owner, e := r.Get(addressSequenceKey("request", m.LegacyIDReserve+id))
		if e != nil {
			return e
		}
		b, e := readDerived(r, owner)
		if e != nil {
			return e
		}
		if b == nil || b.RequestID != m.LegacyIDReserve+id {
			return ErrState
		}
	}
	for i := uint64(0); i < m.NextIndex; i++ {
		allocated, e := r.Get(addressSequenceKey("allocated-index", i))
		if e != nil {
			return e
		}
		skipped, e := r.Get(addressSequenceKey("skipped-index", i))
		if e != nil {
			return e
		}
		if allocated == nil {
			if !bytes.Equal(skipped, []byte{1}) {
				return ErrState
			}
		} else if skipped != nil {
			return ErrState
		}
	}
	checked := addressManifest(m)
	checked.Revision = 0
	checked.LegacyControls = 0
	checked.LegacyRegistrations = 0
	checked.ControlCount = 0
	checked.RegistrationCount = 0
	checked.EventDigest = initialAddressDigest(m.Policy, "events")
	checked.ControlDigest = initialAddressDigest(m.Policy, "controls")
	for rev := uint64(1); rev <= m.Revision; rev++ {
		raw, e := r.Get(addressSequenceKey("revision", rev))
		if e != nil {
			return e
		}
		if len(raw) > 2048 {
			return ErrState
		}
		var v PublicRevision
		if e = decode(raw, &v); e != nil {
			return e
		}
		checked, e = VerifyPublicRevision(checked, v)
		if e != nil {
			return e
		}
		controlled, e := r.Get(addressKey("controlled-script", v.Script))
		if e != nil {
			return e
		}
		if !bytes.Equal(controlled, []byte{1}) {
			return ErrState
		}
		if v.Kind == LegacyImported {
			live, e := readLegacyRegistration(r, v.Legacy.Record.Registration.ID)
			if e != nil {
				return e
			}
			if live == nil || !sameLegacyImmutable(*live, *v.Legacy) {
				return ErrState
			}
		}
		if v.Kind == AddressRegistered {
			live, e := readDerived(r, v.Binding.Recipient)
			if e != nil {
				return e
			}
			if live == nil || !bytes.Equal(canonicalBinding(live), canonicalBinding(v.Binding)) {
				return ErrState
			}
		}
	}
	if checked.ControlCount != m.ControlCount || checked.RegistrationCount != m.Registrations+m.LegacyRegistrations || !bytes.Equal(checked.EventDigest, m.EventDigest) || !bytes.Equal(checked.ControlDigest, m.ControlDigest) {
		return ErrState
	}
	if e = validateLegacyProjection(r, m); e != nil {
		return e
	}
	raw, e := r.Get(manifestV2Key(addressManifest(m)))
	if e != nil {
		return e
	}
	var current RegistryManifestV2
	if e = decode(raw, &current); e != nil {
		return e
	}
	if !same(current, addressManifest(m)) {
		return ErrState
	}
	return nil
}

// ExportDerivedState streams ordered rows into the bounded final genesis buffer;
// it never captures the complete store into a second map or row slice.
func ExportDerivedState(s kv.Store) ([]byte, error) {
	var out boundedAddressBuffer
	if err := ExportDerivedStateTo(context.Background(), s, &out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// ImportDerivedState needs an iterable transaction writer, supplied by both the
// SDK and LevelDB adapters. It fails closed for a backend lacking that contract.
func ImportDerivedState(s kv.Store, raw []byte) error {
	if len(raw) > MaxDerivedSnapshotBytes {
		return ErrCapacity
	}
	if len(raw) == 0 {
		return ErrEvidence
	}
	return s.Update(func(w kv.Writer) error {
		r, ok := w.(kv.Reader)
		if !ok {
			return ErrState
		}
		if e := r.ForEach([]byte(addressPrefix), func(_, _ []byte) error { return ErrConflict }); e != nil {
			return e
		}
		d := json.NewDecoder(bytes.NewReader(raw))
		d.DisallowUnknownFields()
		token, e := d.Token()
		if e != nil || token != json.Delim('{') {
			return ErrEvidence
		}
		token, e = d.Token()
		if e != nil || token != "Format" {
			return ErrEvidence
		}
		var format uint32
		if e = d.Decode(&format); e != nil || format != 2 {
			return ErrEvidence
		}
		token, e = d.Token()
		if e != nil || token != "Rows" {
			return ErrEvidence
		}
		token, e = d.Token()
		if e != nil || token != json.Delim('[') {
			return ErrEvidence
		}
		var previous []byte
		count := 0
		for d.More() {
			row, e := decodeAddressSnapshotRow(d)
			if e != nil {
				return e
			}
			if !bytes.HasPrefix(row.Key, []byte(addressPrefix)) || len(row.Key) > 256 || len(row.Value) == 0 || len(row.Value) > MaxSnapshotBytes || bytes.Compare(previous, row.Key) >= 0 {
				return ErrEvidence
			}
			if e = w.Put(row.Key, row.Value); e != nil {
				return e
			}
			previous = row.Key
			count++
		}
		token, e = d.Token()
		if e != nil || token != json.Delim(']') {
			return ErrEvidence
		}
		token, e = d.Token()
		if e != nil || token != json.Delim('}') {
			return ErrEvidence
		}
		if d.Decode(new(any)) != io.EOF {
			return ErrEvidence
		}
		return auditDerivedState(r)
	})
}

// ValidateDerivedAddresses rederives every binding with an authenticated public
// root supplied by the host. Initial epochs are retained across maintenance.
func ValidateDerivedAddresses(s kv.Store, root AddressRoot, d PublicDeriver) error {
	if d == nil {
		return ErrEvidence
	}
	return s.View(func(r kv.Reader) error {
		m, e := readAddressMeta(r)
		if e != nil {
			return e
		}
		p := m.Policy
		p.Root = root
		if validateAddressPolicy(p) != nil || root.Epoch < m.Policy.Root.Epoch || !bytes.Equal(rootBinding(p), rootBinding(m.Policy)) {
			return ErrConflict
		}
		for id := uint64(1); id <= m.NextRequest; id++ {
			owner, e := r.Get(addressSequenceKey("request", m.LegacyIDReserve+id))
			if e != nil {
				return e
			}
			b, e := readDerived(r, owner)
			if e != nil {
				return e
			}
			if b == nil {
				return ErrState
			}
			if b.InitialKeyEpoch > root.Epoch {
				return ErrConflict
			}
			script, e := d.Derive(root, b.Path)
			if e != nil {
				return e
			}
			if !bytes.Equal(script, b.Script) {
				return ErrConflict
			}
		}
		return nil
	})
}

func decodeAddressSnapshotRow(d *json.Decoder) (row addressSnapshotRow, err error) {
	token, e := d.Token()
	if e != nil || token != json.Delim('{') {
		return row, ErrEvidence
	}
	token, e = d.Token()
	if e != nil || token != "Key" {
		return row, ErrEvidence
	}
	if e = d.Decode(&row.Key); e != nil {
		return row, e
	}
	token, e = d.Token()
	if e != nil || token != "Value" {
		return row, ErrEvidence
	}
	if e = d.Decode(&row.Value); e != nil {
		return row, e
	}
	token, e = d.Token()
	if e != nil || token != json.Delim('}') {
		return row, ErrEvidence
	}
	return row, nil
}

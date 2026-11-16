package registry

import (
	"bytes"
	"encoding/json"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	"testing"
)

func TestDerivedSnapshotRoundTripAndCorruption(t *testing.T) {
	s, p, at := derivedFixture(t)
	d := testPublicDeriver{}
	a, e := RequestDerived(s, p.ChainID, []byte("alice"), at, p.Root, d)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = FinalizeDerived(s, p.ChainID, []byte("alice"), a.RequestID, at, p.Root, d, head(), 1, true); e != nil {
		t.Fatal(e)
	}
	if _, e = RequestDerived(s, p.ChainID, []byte("bob"), at, p.Root, d); e != nil {
		t.Fatal(e)
	}
	if e = PauseAddressRegistry(s); e != nil {
		t.Fatal(e)
	}
	raw, e := ExportDerivedState(s)
	if e != nil {
		t.Fatal(e)
	}
	target, e := leveldb.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer target.Close()
	if e = ImportDerivedState(target, raw); e != nil {
		t.Fatal(e)
	}
	again, e := ExportDerivedState(target)
	if e != nil || !bytes.Equal(raw, again) {
		t.Fatal("snapshot not byte-stable", e)
	}
	if e = ValidateDerivedAddresses(target, p.Root, d); e != nil {
		t.Fatal(e)
	}
	if e = ImportDerivedState(target, raw); e == nil {
		t.Fatal("nonempty target overwritten")
	}
	for _, kind := range []string{"unknown", "omitted", "duplicate", "duplicate-field", "trailing"} {
		t.Run(kind, func(t *testing.T) {
			var img struct {
				Format uint32
				Rows   []struct{ Key, Value []byte }
			}
			if e := json.Unmarshal(raw, &img); e != nil {
				t.Fatal(e)
			}
			switch kind {
			case "unknown":
				img.Rows[len(img.Rows)-1].Key = []byte(addressPrefix + "unknown")
			case "omitted":
				img.Rows = img.Rows[1:]
			case "duplicate":
				img.Rows = append(img.Rows[:1], img.Rows...)
			}
			bad, _ := json.Marshal(img)
			if kind == "duplicate-field" {
				bad = bytes.Replace(bad, []byte(`"Key":`), []byte(`"Key":"AA==","Key":`), 1)
			}
			if kind == "trailing" {
				bad = append(bad, []byte("{}")...)
			}
			dst, e := leveldb.Open(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			defer dst.Close()
			if e = ImportDerivedState(dst, bad); e == nil {
				t.Fatal("invalid snapshot admitted", kind)
			}
			present, e := HasAddressPolicy(dst)
			if e != nil || present {
				t.Fatal("failed import escaped transaction", e)
			}
		})
	}
}

func TestAddressRowsDoNotLimitPolicyVersions(t *testing.T) {
	m := addressMetadata{PolicyVersion: MaxDerivedSnapshotRows + 1}
	if err := addressRowCapacity(m, 1); err != nil {
		t.Fatal(err)
	}
	m.PolicyVersion = ^uint64(0)
	if err := addressRowCapacity(m, 0); err == nil {
		t.Fatal("row overflow accepted")
	}
}

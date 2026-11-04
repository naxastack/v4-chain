package tssvalidation

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
)

func TestVariableMembershipBinding(t *testing.T) {
	three := &Fixture{epoch: 7, configs: map[party.ID]*frost.Config{"A": nil, "B": nil, "C": nil}}
	four := &Fixture{epoch: 7, configs: map[party.ID]*frost.Config{"A": nil, "B": nil, "C": nil, "D": nil}}
	left := reshareMetadata(three, []party.ID{"D", "A", "B", "C"}, []party.ID{"A", "B"}, "C")
	right := reshareMetadata(four, []party.ID{"A", "B", "C"}, []party.ID{"A", "B"}, "C")
	if bytes.Equal(left, right) {
		t.Fatal("old/new membership boundaries are ambiguous")
	}
}

func TestTenAddressesAndHundredPublicDerivations(t *testing.T) {
	f := fixedFixture(t)
	before := stateSnapshot(f)
	addresses, e := publicAddresses(f)
	if e != nil || len(addresses) < 10 {
		t.Fatal("at least ten demo addresses required", len(addresses), e)
	}
	seen := map[string]bool{}
	for _, a := range addresses {
		if seen[a] {
			t.Fatal("duplicate demo address")
		}
		seen[a] = true
	}
	root := f.Root()
	reference := hdkeychain.NewExtendedKey(chaincfg.RegressionNetParams.HDPublicKeyID[:], root.Point[:], root.ChainCode[:], make([]byte, 4), 0, 0, false)
	hundred := map[string]bool{}
	for i := uint32(0); i < 100; i++ {
		p, e := DerivePath(root, []uint32{0, i})
		if e != nil {
			t.Fatal(e)
		}
		o, e := BuildOutput(p)
		if e != nil {
			t.Fatal(e)
		}
		if hundred[o.Address] {
			t.Fatal("duplicate hundred-path address")
		}
		hundred[o.Address] = true
		if _, e := PrepareSigners(f, p, o); e != nil {
			t.Fatal(e)
		}
		ref, e := reference.Derive(0)
		if e != nil {
			t.Fatal(e)
		}
		ref, e = ref.Derive(i)
		if e != nil {
			t.Fatal(e)
		}
		pk, e := ref.ECPubKey()
		if e != nil || !reflect.DeepEqual(pk.SerializeCompressed(), p.Leaf.Point[:]) {
			t.Fatal("hundred path reference mismatch")
		}
		for _, id := range f.IDs() {
			config := f.configs[id]
			encoded, e := pointCopy(config.PublicKey).MarshalBinary()
			if e != nil {
				t.Fatal(e)
			}
			var partyRoot PublicRoot
			copy(partyRoot.Point[:], encoded)
			copy(partyRoot.ChainCode[:], config.ChainKey)
			single, e := DerivePath(partyRoot, []uint32{0, i})
			if e != nil || single.Leaf != p.Leaf {
				t.Fatal("party derivation disagreement", id)
			}
		}
	}
	if stateSnapshot(f) != before {
		t.Fatal("derivation mutated source")
	}
}

func TestMembershipGrowthAndShrink(t *testing.T) {
	ctx := context.Background()
	f := fixedFixture(t)
	snapshot := stateSnapshot(f)
	addresses, _ := publicAddresses(f)
	grown, e := ReshareSameThreshold(ctx, f, []party.ID{"A", "B", "C", "D"})
	if e != nil {
		t.Fatal("ABC to ABCD", e)
	}
	if len(grown.IDs()) != 4 || grown.Root() != f.Root() {
		t.Fatal("growth identity")
	}
	grownSnapshot := stateSnapshot(grown)
	refreshed, e := RefreshFixture(ctx, grown)
	if e != nil {
		t.Fatal("four-member refresh", e)
	}
	if refreshed.Root() != f.Root() {
		t.Fatal("refresh root")
	}
	shrunk, e := ReshareSameThreshold(ctx, grown, []party.ID{"A", "B", "C"})
	if e != nil {
		t.Fatal("ABCD to ABC", e)
	}
	for _, current := range []*Fixture{grown, refreshed, shrunk} {
		got, e := publicAddresses(current)
		if e != nil || !reflect.DeepEqual(got, addresses) {
			t.Fatal("maintenance changed ten addresses")
		}
		for _, path := range [][]uint32{{0, 0}, {0, 1}, {1, 7}, {0, 2}, {0, 3}, {0, 4}, {0, 5}, {0, 6}, {0, 7}, {0, 8}} {
			p, e := DerivePath(current.Root(), path)
			if e != nil {
				t.Fatal(e)
			}
			o, e := BuildOutput(p)
			if e != nil {
				t.Fatal(e)
			}
			s, e := PrepareSigners(current, p, o)
			if e != nil {
				t.Fatal(e)
			}
			signAll(t, s, current.IDs())
			if current == shrunk {
				if _, e := RunThresholdSign(ctx, s, []party.ID{"A", "D"}, [32]byte{}); e == nil {
					t.Fatal("removed member allowed at current entry")
				}
			}
		}
	}
	if grown.epoch != 1 || shrunk.epoch != 2 || stateSnapshot(f) != snapshot || stateSnapshot(grown) != grownSnapshot {
		t.Fatal("serial growth/shrink mutated source")
	}
	_, e = reshareWithHooks(ctx, f, []party.ID{"A", "B", "C", "D"}, reshareHooks{afterTarget: func(n int, _ *Fixture) error {
		if n == 4 {
			return errors.New("injected fourth-target failure")
		}
		return nil
	}})
	if e == nil || stateSnapshot(f) != snapshot {
		t.Fatal("growth rollback")
	}
	four, e := RunFixture([]party.ID{"A", "B", "C", "D"}, 2)
	if e != nil {
		t.Fatal("four-member fixture", e)
	}
	if _, e = ReshareSameThreshold(ctx, four, []party.ID{"A", "B"}); e == nil {
		t.Fatal("unsupported target count")
	}
	for _, ids := range [][]party.ID{{"A", "B", "C", "D", "E"}, {"A", "B", "C", "C"}} {
		if _, e = RunFixture(ids, 2); e == nil {
			t.Fatal("participant bound bypass")
		}
	}
	if _, e = RunFixture([]party.ID{"A", "B", "C", "D"}, 3); e == nil {
		t.Fatal("threshold changed")
	}
}

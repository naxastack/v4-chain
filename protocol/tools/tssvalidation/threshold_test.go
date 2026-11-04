package tssvalidation

import (
	"context"
	"crypto/sha256"
	"testing"

	"github.com/taurusgroup/multi-party-sig/pkg/party"
)

// This digest is only an in-memory mutation assertion, never a public receipt.
func privateSnapshot(f *Fixture) [32]byte {
	h := sha256.New()
	for _, id := range f.IDs() {
		b, _ := f.configs[id].PrivateShare.MarshalBinary()
		h.Write(b)
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum
}

func TestFixtureValidation(t *testing.T) {
	for _, ids := range [][]party.ID{{"A", "A", "C"}, {"", "B", "C"}, {"\x00", "B", "C"}, {"A", "\x00A", "C"}} {
		if _, err := RunFixture(ids, 2); err == nil {
			t.Fatal("accepted invalid identities")
		}
	}
}

func TestOfflineMaintenance(t *testing.T) {
	f, err := RunFixture([]party.ID{"A", "B", "C"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	oldRoot := f.Root()
	assertSign := func(f *Fixture) {
		t.Helper()
		ids := f.IDs()
		for _, path := range [][]uint32{{0, 0}, {0, 1}, {1, 7}} {
			plan, err := DerivePath(f.Root(), path)
			if err != nil {
				t.Fatal(err)
			}
			out, err := BuildOutput(plan)
			if err != nil {
				t.Fatal(err)
			}
			signers, err := PrepareSigners(f, plan, out)
			if err != nil {
				t.Fatal(err)
			}
			msg := sha256.Sum256([]byte("public test message"))
			for i := 0; i < 3; i++ {
				for j := i + 1; j < 3; j++ {
					if _, err := RunThresholdSign(context.Background(), signers, []party.ID{ids[i], ids[j]}, msg); err != nil {
						t.Fatal(err)
					}
				}
			}
			if _, err := RunThresholdSign(context.Background(), signers, ids[:1], msg); err == nil {
				t.Fatal("single signer accepted")
			}
		}
	}
	assertSign(f)
	for i := 0; i < 2; i++ {
		before := privateSnapshot(f)
		next, err := RefreshFixture(context.Background(), f)
		if err != nil {
			t.Fatal(err)
		}
		if privateSnapshot(f) != before || privateSnapshot(next) == before {
			t.Fatal("refresh failed to isolate and update shares")
		}
		if next.Root() != oldRoot {
			t.Fatal("root changed")
		}
		f = next
		assertSign(f)
	}
	for _, target := range [][]party.ID{{"A", "B", "D"}, {"D", "E", "F"}} {
		next, err := ReshareSameThreshold(context.Background(), f, target)
		if err != nil {
			t.Fatal(err)
		}
		if next.Root() != oldRoot {
			t.Fatal("reshare changed root")
		}
		assertSign(next)
	}
	// A retained old quorum remains cryptographically capable: accepted limitation.
	assertSign(f)
}

func TestCancelledRefreshDoesNotMutate(t *testing.T) {
	f, err := RunFixture([]party.ID{"A", "B", "C"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	before := privateSnapshot(f)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := RefreshFixture(ctx, f); err == nil {
		t.Fatal("cancel accepted")
	}
	if privateSnapshot(f) != before {
		t.Fatal("old fixture mutated")
	}
}

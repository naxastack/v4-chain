package broadcast

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/broadcast/p2p"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
)

type paymentReader struct {
	domain Domain
	ids    [][32]byte
	hold   bool
	wrong  bool
}

func (f *paymentReader) ReadCommitted(_ context.Context, q Query) (View, error) {
	v := View{ChainID: f.domain.ChainID, NaxaGenesis: f.domain.NaxaGenesis, BitcoinGenesis: f.domain.BitcoinGenesis, Height: 10, CommitID: [32]byte{7}}
	if f.wrong {
		v.NaxaGenesis[0]++
	}
	if q.PermitID == ([32]byte{}) {
		for _, id := range f.ids {
			if string(id[:]) <= string(q.After[:]) {
				continue
			}
			v.IDs = append(v.IDs, id)
			v.Next = id
			if len(v.IDs) == 8 {
				break
			}
		}
		if len(v.IDs) < 8 {
			v.Next = [32]byte{}
		}
		return v, nil
	}
	v.Permit.ID = q.PermitID
	v.Signed = &redemption.SignedWithdrawal{PermitID: q.PermitID, SignedTx: []byte{q.PermitID[0]}, TxID: [32]byte{q.PermitID[0], 1}}
	v.Phase = redemption.PhaseAwaitingBitcoin
	v.CanonicalInclusion = f.hold
	return v, nil
}

type paymentSender struct {
	calls []byte
	after func()
	err   error
}

func (s *paymentSender) Submit(_ context.Context, raw []byte) (p2p.Outcome, error) {
	s.calls = append(s.calls, raw[0])
	if s.after != nil {
		s.after()
	}
	return p2p.Outcome{TxID: [32]byte{raw[0], 1}, Class: "written"}, s.err
}
func (s *paymentSender) Close(context.Context) error { return nil }
func schedulerFixture(t *testing.T, n int) (*Runner, *paymentReader, *paymentSender, *time.Time) {
	t.Helper()
	j := openTestJournal(t)
	d := testDomain()
	reader := &paymentReader{domain: d}
	sender := &paymentSender{}
	for i := 1; i <= n; i++ {
		reader.ids = append(reader.ids, [32]byte{byte(i)})
	}
	sort.Slice(reader.ids, func(i, k int) bool { return string(reader.ids[i][:]) < string(reader.ids[k][:]) })
	runner, e := NewRunner(d, reader, j, sender)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Unix(1700000000, 0)
	runner.now = func() time.Time { return now }
	// Scheduling tests use synthetic public views. Cryptographic validation is
	// separately exercised by ValidatePaymentView and actual keeper contracts.
	runner.validate = func(View) error { return nil }
	return runner, reader, sender, &now
}
func TestBroadcastSchedulerFairBeyondCache(t *testing.T) {
	r, _, sender, now := schedulerFixture(t, 100)
	for i := 0; i < 100; i++ {
		if e := r.Step(context.Background()); e != nil {
			t.Fatal(e)
		}
		*now = now.Add(5 * time.Second)
	}
	if len(sender.calls) != 100 {
		t.Fatal("unserved candidates", len(sender.calls))
	}
	seen := map[byte]bool{}
	for _, id := range sender.calls {
		seen[id] = true
	}
	if len(seen) != 100 || len(r.journal.Snapshot().Records) != 64 {
		t.Fatalf("starved %d/100; cache %d", len(seen), len(r.journal.Snapshot().Records))
	}
}
func TestBroadcastSchedulerHoldAndWrongDomain(t *testing.T) {
	r, reader, sender, _ := schedulerFixture(t, 1)
	reader.hold = true
	if e := r.Step(context.Background()); e != nil {
		t.Fatal(e)
	}
	if len(sender.calls) != 0 {
		t.Fatal("resent canonical inclusion")
	}
	reader.hold = false
	reader.wrong = true
	if e := r.Step(context.Background()); !errors.Is(e, ErrUnavailable) {
		t.Fatal("untrusted view", e)
	}
	if len(sender.calls) != 0 {
		t.Fatal("wrong chain sent")
	}
}
func TestBroadcastSchedulerDurabilityBoundaries(t *testing.T) {
	t.Run("before", func(t *testing.T) {
		r, _, sender, _ := schedulerFixture(t, 1)
		r.journal.Close()
		if e := r.Step(context.Background()); e == nil {
			t.Fatal("closed journal accepted")
		}
		if len(sender.calls) != 0 {
			t.Fatal("sent before durable attempt")
		}
	})
	t.Run("after", func(t *testing.T) {
		r, _, sender, _ := schedulerFixture(t, 1)
		sender.after = func() { r.journal.Close() }
		if e := r.Step(context.Background()); e == nil {
			t.Fatal("post-write failure ignored")
		}
		if len(sender.calls) != 1 {
			t.Fatal(sender.calls)
		}
		j, e := OpenJournal(r.journal.path, testDomain())
		if e != nil {
			t.Fatal(e)
		}
		defer j.Close()
		state := j.Snapshot()
		if len(state.Records) != 1 || state.Records[0].Class != "unknown" {
			t.Fatal("lost unknown outcome")
		}
	})
}
func TestBroadcastSchedulerDoesNotResignOrReplace(t *testing.T) {
	r, _, sender, now := schedulerFixture(t, 1)
	for i := 0; i < 2; i++ {
		if e := r.Step(context.Background()); e != nil {
			t.Fatal(e)
		}
		*now = now.Add(5 * time.Second)
	}
	if len(sender.calls) != 2 || sender.calls[0] != sender.calls[1] {
		t.Fatal("replacement or missing retry", sender.calls)
	}
	if e := ValidatePaymentView(View{Signed: &redemption.SignedWithdrawal{SignedTx: []byte{1}}}); e == nil {
		t.Fatal("unsigned fake view accepted")
	}
}
func TestBroadcastSchedulerClockRollback(t *testing.T) {
	r, _, sender, now := schedulerFixture(t, 1)
	if e := r.Step(context.Background()); e != nil {
		t.Fatal(e)
	}
	*now = now.Add(-time.Hour)
	if e := r.Step(context.Background()); e != nil {
		t.Fatal(e)
	}
	if len(sender.calls) != 1 {
		t.Fatal("rollback busy send")
	}
	*now = now.Add(5 * time.Minute)
	if e := r.Step(context.Background()); e != nil {
		t.Fatal(e)
	}
	if len(sender.calls) != 2 {
		t.Fatal("rollback permanently stopped retries")
	}
}

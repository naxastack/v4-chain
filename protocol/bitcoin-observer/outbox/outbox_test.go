package outbox

import (
	"context"
	"errors"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"path/filepath"
	"testing"
	"time"
)

func TestInvalidatedReceiptRetainedAndPositionReactivated(t *testing.T) {
 db:=dbForTest(t)
 if _,e:=db.Update(0,func(tx *store.Tx)error{_,e:=Stage(tx,"observer",[]Item{item()});return e});e!=nil{t.Fatal(e)}
 q,e:=New(db,"observer");if e!=nil{t.Fatal(e)};tr:=&transport{}
 if e=q.ProcessOne(context.Background(),tr);e!=nil{t.Fatal(e)}
 if _,e=db.Update(2,func(tx *store.Tx)error{return Invalidate(tx,"observer",func(Item)(bool,error){return true,nil})});e!=nil{t.Fatal(e)}
 if e=db.View(func(v store.View)error{r,e:=loadEntry(v,0);if e!=nil{return e};if !r.Invalidated || r.Status!="Done" || len(r.Receipt)==0{t.Fatal(r)};old,e:=v.Get(receiptLogKey(0,r.Receipt));if e!=nil{return e};if len(old)==0{t.Fatal("historical receipt disappeared")};return nil});e!=nil{t.Fatal(e)}
 if _,e=db.Update(3,func(tx *store.Tx)error{_,e:=Stage(tx,"observer",[]Item{item()});return e});e!=nil{t.Fatal(e)}
 tr.found=false
 if e=q.ProcessOne(context.Background(),tr);e!=nil{t.Fatal(e)}
 if tr.sent!=2{t.Fatal("reappearing position did not require fresh receipt",tr.sent)}
 if _,e=New(db,"observer");e!=nil{t.Fatal(e)}
}

func dbForTest(t *testing.T) *store.Store {
	t.Helper()
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), store.Config{Domain: [32]byte{1}, Limits: store.Limits{MaxRecords: 100, MaxBytes: 1 << 20, MaxValueBytes: 1 << 16, MaxBatchBytes: 1 << 18, MaxBatchOps: 100}})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}
func item() Item {
	return Item{Kind: Header, Identity: []byte{1}, Payload: []byte("header"), Domain: []byte{2}}
}

type transport struct {
	sent    int
	found   bool
	lose    bool
	blocked bool
}

func (f *transport) Check(context.Context, Item) error {
	if f.blocked {
		return errors.New("not currently canonical/qualified")
	}
	return nil
}
func (f *transport) Receipt(context.Context, Item) ([]byte, bool, error) {
	if f.found {
		return []byte("receipt"), true, nil
	}
	return nil, false, nil
}
func (f *transport) Submit(context.Context, Item) ([]byte, error) {
	f.sent++
	f.found = true
	if f.lose {
		return nil, errors.New("response lost")
	}
	return []byte("receipt"), nil
}
func TestLostResponseQueriesBeforeRetry(t *testing.T) {
	db := dbForTest(t)
	if _, e := db.Update(0, func(tx *store.Tx) error { _, e := Stage(tx, "observer", []Item{item()}); return e }); e != nil {
		t.Fatal(e)
	}
	q, e := New(db, "observer")
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	q.now = func() time.Time { return now }
	tr := &transport{lose: true}
	if e = q.ProcessOne(context.Background(), tr); e == nil {
		t.Fatal("lost response treated as ack")
	}
	if e = q.ProcessOne(context.Background(), tr); !errors.Is(e, ErrDeferred) {
		t.Fatal(e)
	}
	now = now.Add(2 * time.Minute)
	if e = q.ProcessOne(context.Background(), tr); e != nil {
		t.Fatal(e)
	}
	if tr.sent != 1 {
		t.Fatal("resent despite saved receipt", tr.sent)
	}
	if e = q.ProcessOne(context.Background(), tr); !errors.Is(e, ErrEmpty) {
		t.Fatal(e)
	}
	if _, e = New(db, "different-account"); e == nil {
		t.Fatal("account rebound")
	}
}
func TestStageIdempotencyAndSupersededRetention(t *testing.T) {
	db := dbForTest(t)
	if _, e := db.Update(0, func(tx *store.Tx) error { _, e := Stage(tx, "observer", []Item{item(), item()}); return e }); e != nil {
		t.Fatal(e)
	}
	q, e := New(db, "observer")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Update(1, func(tx *store.Tx) error {
		bad := item()
		bad.Payload = []byte("changed")
		_, e := Stage(tx, "observer", []Item{bad})
		return e
	}); e == nil {
		t.Fatal("identity conflict accepted")
	}
	if _, e = db.Update(1, func(tx *store.Tx) error { return Supersede(tx, "observer", []byte{2}) }); e != nil {
		t.Fatal(e)
	}
	tr := &transport{}
	if e = q.ProcessOne(context.Background(), tr); !errors.Is(e, ErrEmpty) {
		t.Fatal(e)
	}
	if tr.sent != 0 {
		t.Fatal("superseded sent")
	}
	if e = db.View(func(v store.View) error {
		entry, e := loadEntry(v, 0)
		if e != nil {
			return e
		}
		if entry.Status != "Superseded" || len(entry.Item.Payload) == 0 {
			t.Fatal(entry)
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}
func TestPreflightDoesNotSendAndStageRollback(t *testing.T) {
	db := dbForTest(t)
	if _, e := db.Update(0, func(tx *store.Tx) error {
		_, e := Stage(tx, "observer", []Item{item()})
		if e != nil {
			return e
		}
		return errors.New("whole business batch fails")
	}); e == nil {
		t.Fatal("rollback missing")
	}
	q, e := New(db, "observer")
	if e != nil {
		t.Fatal(e)
	}
	tr := &transport{blocked: true}
	if e = q.ProcessOne(context.Background(), tr); !errors.Is(e, ErrEmpty) {
		t.Fatal(e)
	}
	if _, e = db.Update(0, func(tx *store.Tx) error { _, e := Stage(tx, "observer", []Item{item()}); return e }); e != nil {
		t.Fatal(e)
	}
	if e = q.ProcessOne(context.Background(), tr); e == nil || tr.sent != 0 {
		t.Fatal(e, tr.sent)
	}
}

type waitingTransport struct{ entered, release chan struct{} }

func (f *waitingTransport) Check(ctx context.Context, _ Item) error {
	close(f.entered)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-f.release:
		return errors.New("fixture stopped")
	}
}
func (f *waitingTransport) Receipt(context.Context, Item) ([]byte, bool, error) {
	return nil, false, errors.New("not reached")
}
func (f *waitingTransport) Submit(context.Context, Item) ([]byte, error) {
	return nil, errors.New("not reached")
}
func TestOneAccountConsumerAndCancellation(t *testing.T) {
	db := dbForTest(t)
	if _, e := db.Update(0, func(tx *store.Tx) error { _, e := Stage(tx, "observer", []Item{item()}); return e }); e != nil {
		t.Fatal(e)
	}
	q, e := New(db, "observer")
	if e != nil {
		t.Fatal(e)
	}
	tr := &waitingTransport{entered: make(chan struct{}), release: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- q.ProcessOne(ctx, tr) }()
	<-tr.entered
	if e = q.ProcessOne(context.Background(), &transport{}); !errors.Is(e, ErrBusy) {
		t.Fatal(e)
	}
	cancel()
	if e = <-done; !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
func TestMissingEntryRecoveryFailsClosed(t *testing.T) {
	db := dbForTest(t)
	if _, e := db.Update(0, func(tx *store.Tx) error { _, e := Stage(tx, "observer", []Item{item()}); return e }); e != nil {
		t.Fatal(e)
	}
	if _, e := db.Update(1, func(tx *store.Tx) error { return tx.Delete(entryKey(0)) }); e != nil {
		t.Fatal(e)
	}
	if _, e := New(db, "observer"); e == nil {
		t.Fatal("missing entry accepted")
	}
}

func TestMissingMetadataIsNotAnEmptyQueue(t *testing.T) {
	db := dbForTest(t)
	if _, e := db.Update(0, func(tx *store.Tx) error { _, e := Stage(tx, "observer", []Item{item()}); return e }); e != nil {
		t.Fatal(e)
	}
	if _, e := db.Update(1, func(tx *store.Tx) error { return tx.Delete(metaKey) }); e != nil {
		t.Fatal(e)
	}
	if _, e := New(db, "observer"); e == nil {
		t.Fatal("metadata loss was accepted as an empty queue")
	}
}

type obsoleteTransport struct{ transport }

func (*obsoleteTransport) Check(context.Context, Item) error { return ErrObsolete }
func TestObsoletePositionCannotBlockCurrentQueue(t *testing.T) {
	db := dbForTest(t)
	if _, e := db.Update(0, func(tx *store.Tx) error { _, e := Stage(tx, "observer", []Item{item()}); return e }); e != nil {
		t.Fatal(e)
	}
	q, e := New(db, "observer")
	if e != nil {
		t.Fatal(e)
	}
	tr := &obsoleteTransport{}
	if e = q.ProcessOne(context.Background(), tr); !errors.Is(e, ErrObsolete) {
		t.Fatal(e)
	}
	if tr.sent != 0 {
		t.Fatal("obsolete entry sent")
	}
	if e = q.ProcessOne(context.Background(), tr); !errors.Is(e, ErrEmpty) {
		t.Fatal(e)
	}
}

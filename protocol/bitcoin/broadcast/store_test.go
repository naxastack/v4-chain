package broadcast

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testDomain() Domain {
	return Domain{ChainID: "test", NaxaGenesis: [32]byte{1}, BitcoinGenesis: [32]byte{2}}
}
func openTestJournal(t *testing.T) *Journal {
	t.Helper()
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	j, e := OpenJournal(dir, testDomain())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = j.Close() })
	return j
}
func TestBroadcastJournalRecovery(t *testing.T) {
	j := openTestJournal(t)
	now := time.Unix(100, 0)
	id := [32]byte{3}
	tx := [32]byte{4}
	if e := j.Begin(id, tx, now); e != nil {
		t.Fatal(e)
	}
	dir := j.path
	if e := j.Close(); e != nil {
		t.Fatal(e)
	}
	j, e := OpenJournal(dir, testDomain())
	if e != nil {
		t.Fatal(e)
	}
	defer j.Close()
	state := j.Snapshot()
	if len(state.Records) != 1 || state.Records[0].Class != "unknown" || state.Records[0].InFlight {
		t.Fatalf("recovery %+v", state)
	}
	if state.Records[0].TxID != tx {
		t.Fatal("transaction changed")
	}
}
func TestBroadcastJournalBoundedMetadata(t *testing.T) {
	j := openTestJournal(t)
	now := time.Unix(100, 0)
	for i := 1; i <= 100; i++ {
		id := [32]byte{byte(i)}
		tx := [32]byte{byte(i), 1}
		if e := j.Begin(id, tx, now); e != nil {
			t.Fatal(e)
		}
		if e := j.Finish(id, "written", now); e != nil {
			t.Fatal(e)
		}
		now = now.Add(5 * time.Second)
	}
	state := j.Snapshot()
	if len(state.Records) != 64 {
		t.Fatal(len(state.Records))
	}
	raw, e := os.ReadFile(filepath.Join(j.path, "journal.json"))
	if e != nil {
		t.Fatal(e)
	}
	if len(raw) > MaxJournalBytes || bytes.Contains(raw, []byte("SignedTx")) {
		t.Fatal("unbounded or secret-bearing journal")
	}
}
func TestBroadcastJournalDomainCorruptionAndLock(t *testing.T) {
	j := openTestJournal(t)
	if _, e := OpenJournal(j.path, testDomain()); e == nil {
		t.Fatal("shared writer accepted")
	}
	dir := j.path
	j.Close()
	wrong := testDomain()
	wrong.NaxaGenesis[0]++
	if _, e := OpenJournal(dir, wrong); e == nil {
		t.Fatal("wrong domain accepted")
	}
	if e := os.WriteFile(filepath.Join(dir, "journal.json"), []byte("{broken"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := OpenJournal(dir, testDomain()); e == nil {
		t.Fatal("corruption erased")
	}
}
func TestBroadcastJournalSymlinkRejected(t *testing.T) {
	dir := t.TempDir()
	_ = os.Chmod(dir, 0700)
	target := filepath.Join(dir, "target")
	if e := os.Mkdir(target, 0700); e != nil {
		t.Fatal(e)
	}
	link := filepath.Join(dir, "link")
	if e := os.Symlink(target, link); e != nil {
		t.Fatal(e)
	}
	if _, e := OpenJournal(link, testDomain()); e == nil {
		t.Fatal("symlink directory accepted")
	}
	if e := os.Symlink(filepath.Join(dir, "outside"), filepath.Join(target, "journal.json")); e != nil {
		t.Fatal(e)
	}
	if _, e := OpenJournal(target, testDomain()); e == nil {
		t.Fatal("symlink journal accepted")
	}
}
func TestBroadcastJournalPersistsBeforeAttemptAndRate(t *testing.T) {
	j := openTestJournal(t)
	now := time.Unix(100, 0)
	id := [32]byte{3}
	tx := [32]byte{4}
	if e := j.Begin(id, tx, now); e != nil {
		t.Fatal(e)
	}
	if e := j.Begin([32]byte{5}, [32]byte{6}, now.Add(6*time.Second)); e == nil {
		t.Fatal("two attempts in flight")
	}
	if e := j.Finish(id, "unknown", now); e != nil {
		t.Fatal(e)
	}
	if e := j.Begin([32]byte{5}, [32]byte{6}, now); e == nil {
		t.Fatal("rate limit bypassed")
	}
	if e := j.Begin(id, [32]byte{9}, now.Add(10*time.Second)); e == nil {
		t.Fatal("replacement payment accepted")
	}
}

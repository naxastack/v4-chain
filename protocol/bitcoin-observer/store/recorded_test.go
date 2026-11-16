package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRecordedExistingOpenAndStreamingDataOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source")
	s := openTest(t, path)
	if _, e := s.Update(0, putFacts); e != nil {
		t.Fatal(e)
	}
	if other, e := OpenRecordedExisting(path); e == nil {
		other.Close()
		t.Fatal("source exclusive lock bypassed")
	}
	if e := s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e := OpenRecordedExisting(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	recorded, e := s.RecordedConfig()
	if e != nil || recorded != config() {
		t.Fatal(recorded, e)
	}
	count := 0
	if e = s.View(func(v View) error {
		last := ""
		return v.ForEach(nil, func(k, b []byte) error {
			if string(k) <= last || len(b) == 0 {
				t.Fatal("unordered/empty stream")
			}
			last = string(k)
			count++
			if count > 3 {
				t.Fatal("metadata leaked into data stream")
			}
			k[0] = '!'
			b[0] = '!'
			return nil
		})
	}); e != nil {
		t.Fatal(e)
	}
	if count != 3 {
		t.Fatal("incomplete data stream", count)
	}
	check(t, s, 1, true)
	stop := errors.New("cancel copy")
	if e = s.View(func(v View) error { return v.ForEach(nil, func(k, b []byte) error { return stop }) }); !errors.Is(e, stop) {
		t.Fatal(e)
	}
}
func TestRecordedOpenNeverCreatesMissingSource(t *testing.T) {
	root := t.TempDir()
	missing := filepath.Join(root, "missing")
	if s, e := OpenRecordedExisting(missing); e == nil {
		s.Close()
		t.Fatal("created missing source")
	}
	if _, e := os.Stat(missing); !os.IsNotExist(e) {
		t.Fatal("missing source path was created", e)
	}
	empty := filepath.Join(root, "empty")
	if e := os.Mkdir(empty, 0700); e != nil {
		t.Fatal(e)
	}
	if s, e := OpenRecordedExisting(empty); e == nil {
		s.Close()
		t.Fatal("created database in empty source")
	}
	entries, e := os.ReadDir(empty)
	if e != nil || len(entries) != 0 {
		t.Fatal(entries, e)
	}
}

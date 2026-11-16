package registry

import (
	"bytes"
	"encoding/json"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	"math"
	"testing"
)

func TestRealDatabaseReopenAndCorruptIndexes(t *testing.T) {
	for _, kind := range []string{"reopen", "request-index", "owner-index", "approved-entry", "control", "extra-index", "counter"} {
		t.Run(kind, func(t *testing.T) {
			_, c, b := fixture(t)
			path := t.TempDir()
			s, e := leveldb.Open(path)
			if e != nil {
				t.Fatal(e)
			}
			initRegistry(t, s, c)
			Request(s, c.ChainID, "alice", b)
			if _, e = Finalize(s, c.ChainID, "generator", 1, c.Entries[0], b, head(), 1, true); e != nil {
				t.Fatal(e)
			}
			before, e := Export(s)
			if e != nil {
				t.Fatal(e)
			}
			if e = s.Close(); e != nil {
				t.Fatal(e)
			}
			s, e = leveldb.Open(path)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			if kind == "reopen" {
				after, e := Export(s)
				if e != nil || !bytes.Equal(before, after) {
					t.Fatal("reopen changed data", e)
				}
				return
			}
			if e = s.Update(func(w kv.Writer) error {
				switch kind {
				case "request-index":
					return w.Delete(requestKey(1))
				case "owner-index":
					return w.Delete(scriptKey("owner", c.Entries[0].Script))
				case "approved-entry":
					return w.Delete(key("entry", "bob"))
				case "control":
					return w.Delete(scriptKey("control", c.ControlScripts[2]))
				case "extra-index":
					return w.Put(requestKey(99), []byte("bob"))
				case "counter":
					m, e := readMeta(w)
					if e != nil {
						return e
					}
					m.NextRequest = math.MaxUint64
					return put(w, metaKey, m)
				}
				return nil
			}); e != nil {
				t.Fatal(e)
			}
			if _, e = Export(s); e == nil {
				t.Fatal("corrupt index/manifest accepted")
			}
		})
	}
}
func TestMalformedSnapshotsAndDisabledRegistry(t *testing.T) {
	s, c, b := fixture(t)
	initRegistry(t, s, c)
	Request(s, c.ChainID, "alice", b)
	Finalize(s, c.ChainID, "generator", 1, c.Entries[0], b, head(), 1, true)
	data, e := Export(s)
	if e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"counter", "binding", "checkpoint", "registration-id", "duplicate-record", "version", "format"} {
		t.Run(kind, func(t *testing.T) {
			var x image
			if e := json.Unmarshal(data, &x); e != nil {
				t.Fatal(e)
			}
			switch kind {
			case "counter":
				x.NextRequest++
			case "binding":
				x.Records[0].Entry.Script = c.Entries[1].Script
			case "checkpoint":
				x.Records[0].Registration.ScanStartBlock.Hash = nil
			case "registration-id":
				x.Records[0].Registration.ID = 2
			case "duplicate-record":
				x.Records = append(x.Records, x.Records[0])
				x.NextRequest = 2
			case "version":
				x.Version++
			case "format":
				x.Format++
			}
			bad, _ := json.Marshal(x)
			other, _, _ := fixture(t)
			if e := Init(other, c, bad); e == nil {
				t.Fatal("bad snapshot accepted")
			}
			if _, e := Get(other, "alice"); e == nil {
				t.Fatal("failed import initialized namespace")
			}
		})
	}
	other, _, _ := fixture(t)
	c.Enabled = false
	initRegistry(t, other, c)
	if _, e = Request(other, c.ChainID, "alice", b); e == nil {
		t.Fatal("disabled registry accepted request")
	}
}

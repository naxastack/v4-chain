package keystore

import (
	"bytes"
	"encoding/json"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	bolt "go.etcd.io/bbolt"
	"os"
	"path/filepath"
	"testing"
)

func TestRootReadOnlyStorageCannotPrepareOrPersistVote(t *testing.T) {
	c, cfg := rootFixture(t)
	for _, phase := range []string{"prepare", "vote"} {
		t.Run(phase, func(t *testing.T) {
			p := home(t)
			s, e := Open(p)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			if phase == "vote" {
				if e = s.Prepare(c.Root, 1, cfg[0]); e != nil {
					t.Fatal(e)
				}
			}
			if e = s.db.Close(); e != nil {
				t.Fatal(e)
			}
			s.db, e = bolt.Open(filepath.Join(p, "root.db"), 0600, &bolt.Options{ReadOnly: true})
			if e != nil {
				t.Fatal(e)
			}
			if phase == "prepare" {
				e = s.Prepare(c.Root, 1, cfg[0])
			} else {
				e = s.PersistVote(c.Manifest, c.Root.RootID, c.Prepared[0])
			}
			if e == nil {
				t.Fatal("read-only storage authorized prepare/vote")
			}
		})
	}
}
func TestRootRecoveryRejectsAuthenticatedMalformedConfig(t *testing.T) {
	c, cfg := rootFixture(t)
	s, e := Open(home(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Prepare(c.Root, 1, cfg[0]); e != nil {
		t.Fatal(e)
	}
	if e = s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(roots)
		r, e := decodeRecord(b.Get(c.Root.RootID[:]))
		if e != nil {
			return e
		}
		aad, e := r.Binding.aad()
		if e != nil {
			return e
		}
		r.SealedConfig, e = s.seal([]byte{0xa0}, aad)
		if e != nil {
			return e
		}
		raw, e := json.Marshal(r)
		if e != nil {
			return e
		}
		return b.Put(c.Root.RootID[:], raw)
	}); e != nil {
		t.Fatal(e)
	}
	if e = s.Recover(); e == nil {
		t.Fatal("authenticated empty SDK config accepted")
	}
	// Failed recovery did not partially turn Prepared into a fresh/empty state.
	status, e := s.Status(c.Root.RootID)
	if e != nil || status.State != Prepared {
		t.Fatal("failed recovery mutated state")
	}
}
func TestRootNoCandidateCannotImportCertificate(t *testing.T) {
	c, _ := rootFixture(t)
	s, e := Open(home(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Activate(c); e == nil {
		t.Fatal("certificate fabricated local share")
	}
}

func TestActivationRejectsCorruptLocalCandidateBeforeActive(t *testing.T) {
	c, cfg := rootFixture(t)
	s, e := Open(home(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Prepare(c.Root, 1, cfg[0]); e != nil {
		t.Fatal(e)
	}
	if e = s.PersistVote(c.Manifest, c.Root.RootID, c.Prepared[0]); e != nil {
		t.Fatal(e)
	}
	if e = s.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(roots)
		rec, e := decodeRecord(bucket.Get(c.Root.RootID[:]))
		if e != nil {
			return e
		}
		rec.SealedConfig[len(rec.SealedConfig)-1] ^= 1
		raw, e := json.Marshal(rec)
		if e != nil {
			return e
		}
		return bucket.Put(c.Root.RootID[:], raw)
	}); e != nil {
		t.Fatal(e)
	}
	if e = s.Activate(c); e == nil {
		t.Fatal("corrupt local share activated")
	}
	status, e := s.Status(c.Root.RootID)
	if e != nil || status.State != Prepared {
		t.Fatal("failed activation changed root state")
	}
}
func TestWrappingAndDatabaseUnsafePaths(t *testing.T) {
	for _, name := range []string{"root.db", "wrapping.key"} {
		t.Run(name, func(t *testing.T) {
			p := home(t)
			if e := os.Symlink("/etc/passwd", filepath.Join(p, name)); e != nil {
				t.Fatal(e)
			}
			if s, e := Open(p); e == nil {
				s.Close()
				t.Fatal("symlink accepted")
			}
		})
	}
}
func TestRootPublicStatusContainsNoConfig(t *testing.T) {
	c, cfg := rootFixture(t)
	s, e := Open(home(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Prepare(c.Root, 1, cfg[0]); e != nil {
		t.Fatal(e)
	}
	status, e := s.Status(c.Root.RootID)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := json.Marshal(status)
	if e != nil {
		t.Fatal(e)
	}
	for _, name := range [][]byte{[]byte("PrivateShare"), []byte("SealedConfig"), []byte("wrapping.key"), []byte("F_li")} {
		if bytes.Contains(raw, name) {
			t.Fatal("secret field in public status")
		}
	}
	canonical, e := c.Root.Canonical()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = dkg.DecodePublicRoot(canonical); e != nil {
		t.Fatal(e)
	}
}

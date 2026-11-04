package keystore

import (
	"bytes"
	"errors"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	bolt "go.etcd.io/bbolt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
)

type failingRandom struct{}

func TestStoreLogicalRecordCapacityAndClosedCapability(t *testing.T) {
	s, e := Open(home(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	for i := 0; i < 16; i++ {
		b := binding()
		b.RootID[0] = byte(i)
		if e = s.PutSecretOnce(b, []byte("test")); e != nil {
			t.Fatal(e)
		}
	}
	b := binding()
	b.RootID[0] = 16
	if e = s.PutSecretOnce(b, []byte("test")); e == nil {
		t.Fatal("seventeenth root record accepted")
	}
	p := home(t)
	h, e := store.OpenHome(p, false)
	if e != nil {
		t.Fatal(e)
	}
	if e = h.Close(); e != nil {
		t.Fatal(e)
	}
	if f, e := h.OpenFile("after-close", os.O_CREATE|os.O_EXCL|os.O_WRONLY); e == nil {
		f.Close()
		t.Fatal("closed directory capability reused")
	}
}

func TestStorePropagatesRealDescriptorCloseFailure(t *testing.T) {
	p := home(t)
	s, e := Open(p)
	if e != nil {
		t.Fatal(e)
	}
	entries, e := os.ReadDir("/proc/self/fd")
	if e != nil {
		t.Fatal(e)
	}
	fd := -1
	for _, entry := range entries {
		target, e := os.Readlink("/proc/self/fd/" + entry.Name())
		if e == nil && target == filepath.Join(p, "root.db") {
			fd, e = strconv.Atoi(entry.Name())
			if e != nil {
				t.Fatal(e)
			}
			break
		}
	}
	if fd < 0 {
		t.Fatal("owned database descriptor not found")
	}
	// Only invalidate this test's exact, positively identified database FD.
	// No new descriptors are opened before Close, avoiding descriptor reuse.
	if e = syscall.Close(fd); e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e == nil {
		t.Fatal("real close error swallowed")
	}
}

func (failingRandom) Read([]byte) (int, error) { return 0, errors.New("injected entropy failure") }
func TestSealingFreshNonceAndEntropyFailure(t *testing.T) {
	s, e := Open(home(t))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	aad := []byte("test")
	a, e := s.seal([]byte("same"), aad)
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.seal([]byte("same"), aad)
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Equal(a[:12], b[:12]) {
		t.Fatal("nonce reused")
	}
	for _, bad := range [][]byte{nil, {1, 2, 3}, bytes.Repeat([]byte{1}, MaxPlaintext+29)} {
		if _, e = s.open(bad, aad); e == nil {
			t.Fatal("bad envelope accepted")
		}
	}
	s.random = failingRandom{}
	if raw, e := s.seal([]byte("secret"), aad); e == nil || raw != nil {
		t.Fatal("entropy failure emitted ciphertext")
	}
}
func home(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "node")
	h, e := store.OpenHome(p, true)
	if e != nil {
		t.Fatal(e)
	}
	if e = h.Close(); e != nil {
		t.Fatal(e)
	}
	return p
}
func binding() Binding {
	return Binding{Kind: 2, NodeID: "N001", PeerID: "test-peer", Epoch: 1, N: 3, RequiredSigners: 2}
}
func TestSealedStoreRestartAndAAD(t *testing.T) {
	p := home(t)
	s, e := Open(p)
	if e != nil {
		t.Fatal(e)
	}
	b := binding()
	secret := []byte("test-only local secret payload")
	if e = s.PutSecretOnce(b, secret); e != nil {
		t.Fatal(e)
	}
	if e = s.PutSecretOnce(b, secret); e == nil {
		t.Fatal("overwrite admitted")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join(p, "root.db"))
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(raw, secret) {
		t.Fatal("plaintext leaked to database")
	}
	s, e = Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	got, e := s.Secret(b)
	if e != nil || !bytes.Equal(got, secret) {
		t.Fatal("restart lost secret")
	}
	for _, mutate := range []func(*Binding){
		func(b *Binding) { b.NetworkID[0]++ }, func(b *Binding) { b.NodeID = "N002" }, func(b *Binding) { b.PeerID = "other" },
		func(b *Binding) { b.Epoch++ }, func(b *Binding) { b.N++ }, func(b *Binding) { b.RequiredSigners++ }, func(b *Binding) { b.PublicDigest[0]++ },
	} {
		bad := b
		mutate(&bad)
		if _, e = s.Secret(bad); e == nil {
			t.Fatal("AAD mismatch accepted")
		}
	}
	if _, e = Open(p); e == nil {
		t.Fatal("concurrent store lock admitted")
	}
}
func TestSealedStoreMissingKeyAndChangedKeyFailClosed(t *testing.T) {
	for _, mode := range []string{"missing", "changed", "truncated"} {
		t.Run(mode, func(t *testing.T) {
			p := home(t)
			s, e := Open(p)
			if e != nil {
				t.Fatal(e)
			}
			if e = s.Close(); e != nil {
				t.Fatal(e)
			}
			key := filepath.Join(p, "wrapping.key")
			switch mode {
			case "missing":
				e = os.Remove(key)
			case "changed":
				e = os.WriteFile(key, bytes.Repeat([]byte{0x31}, 32), 0600)
			case "truncated":
				e = os.WriteFile(key, []byte{1}, 0600)
			}
			if e != nil {
				t.Fatal(e)
			}
			if s, e = Open(p); e == nil {
				s.Close()
				t.Fatal("key loss/change silently accepted")
			}
		})
	}
}
func TestSealedStoreTamperAndLimits(t *testing.T) {
	p := home(t)
	s, e := Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	b := binding()
	if e = s.PutSecretOnce(b, bytes.Repeat([]byte{1}, MaxPlaintext+1)); e == nil {
		t.Fatal("oversized secret accepted")
	}
	if e = s.PutSecretOnce(b, []byte("test")); e != nil {
		t.Fatal(e)
	}
	if e = s.db.Update(func(tx *bolt.Tx) error {
		k := recordKey(b)
		raw := bytes.Clone(tx.Bucket(secrets).Get(k))
		raw[len(raw)-1] ^= 1
		return tx.Bucket(secrets).Put(k, raw)
	}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Secret(b); e == nil {
		t.Fatal("modified GCM tag accepted")
	}
}
func TestPrivateCapabilityRejectsUnsafeFiles(t *testing.T) {
	p := home(t)
	h, e := store.OpenHome(p, false)
	if e != nil {
		t.Fatal(e)
	}
	defer h.Close()
	for _, tc := range []struct {
		name  string
		flags int
	}{{"../escape", os.O_RDONLY}, {"unsafe", os.O_CREATE | os.O_WRONLY}, {"unsafe", os.O_TRUNC | os.O_WRONLY}} {
		if f, e := h.OpenFile(tc.name, tc.flags); e == nil {
			f.Close()
			t.Fatal("unsafe open accepted")
		}
	}
	if e = os.Symlink("/etc/passwd", filepath.Join(p, "link")); e != nil {
		t.Fatal(e)
	}
	if f, e := h.OpenFile("link", os.O_RDONLY); e == nil {
		f.Close()
		t.Fatal("symlink followed")
	}
}

package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
)

func TestIdentityExclusiveOwnedAndNoSymlink(t *testing.T) {
	parent := t.TempDir()
	home := filepath.Join(parent, "A")
	first, err := store.InitIdentity(home)
	if err != nil {
		t.Fatal(err)
	}
	again, err := store.LoadIdentity(home)
	if err != nil || first.PeerID() != again.PeerID() {
		t.Fatalf("identity changed: %v", err)
	}
	if _, err := store.InitIdentity(home); err == nil {
		t.Fatal("identity overwritten")
	}
	link := filepath.Join(parent, "link")
	if err := os.Symlink(home, link); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadIdentity(link); err == nil {
		t.Fatal("symlink home accepted")
	}
	if err := os.Chmod(filepath.Join(home, "identity.key"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadIdentity(home); err == nil {
		t.Fatal("insecure identity permissions accepted")
	}
	if _, err := store.InitIdentity(filepath.Join(link, "child")); err == nil {
		t.Fatal("symlink ancestor accepted")
	}
}

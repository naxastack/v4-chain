package keystore

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
)

// Destructive only to data created by this test on an admitted empty tmpfs.
// It refuses a normal root-disk directory, symlink, busy volume or large mount.
func TestT06DedicatedTmpfsENOSPC(t *testing.T) {
	mount := os.Getenv("NAXA_TSS_T06_ENOSPC_DIR")
	if mount == "" {
		t.Skip("explicit dedicated empty tmpfs required")
	}
	if mount != "/home/peter/naxa-btc-p2p-helper-state" {
		t.Fatal("unapproved mount")
	}
	real, e := filepath.EvalSymlinks(mount)
	if e != nil || real != mount {
		t.Fatal("unsafe mount path", e)
	}
	var fs, parent syscall.Statfs_t
	if syscall.Statfs(mount, &fs) != nil || syscall.Statfs(filepath.Dir(mount), &parent) != nil || fs.Type != 0x01021994 || parent.Type == fs.Type || fs.Blocks*uint64(fs.Bsize) > 1<<30 {
		t.Fatal("not the dedicated <=1GiB tmpfs")
	}
	entries, e := os.ReadDir(mount)
	if e != nil || len(entries) != 0 {
		t.Fatal("dedicated volume is not empty", e)
	}
	info, e := os.Stat(mount)
	if e != nil {
		t.Fatal(e)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) != os.Getuid() || info.Mode().Perm() != 0700 {
		t.Fatal("mount ownership/mode")
	}
	mem, e := os.ReadFile("/proc/meminfo")
	if e != nil {
		t.Fatal(e)
	}
	var available uint64
	for _, line := range strings.Split(string(mem), "\n") {
		f := strings.Fields(line)
		if len(f) == 3 && f[0] == "MemAvailable:" {
			available, _ = strconv.ParseUint(f[1], 10, 64)
		}
	}
	if available < 3<<20 {
		t.Fatal("insufficient RAM for bounded tmpfs test")
	}
	dir, e := os.MkdirTemp(mount, "t06-enospc-")
	if e != nil {
		t.Fatal(e)
	}
	// The exact fresh absolute target is checked before recursive test cleanup.
	if filepath.Dir(dir) != mount || !strings.HasPrefix(filepath.Base(dir), "t06-enospc-") {
		t.Fatal("unsafe generated directory")
	}
	t.Cleanup(func() {
		if e := os.RemoveAll(dir); e != nil {
			t.Error(e)
		}
	})
	home := filepath.Join(dir, "node")
	if e = os.Mkdir(home, 0700); e != nil {
		t.Fatal(e)
	}
	cert, configs := rootFixture(t)
	keys, e := Open(home)
	if e != nil {
		t.Fatal(e)
	}
	defer keys.Close()
	if e = keys.Prepare(cert.Root, 1, configs[0]); e != nil {
		t.Fatal(e)
	}
	if e = keys.PersistVote(cert.Manifest, cert.Root.RootID, cert.Prepared[0]); e != nil {
		t.Fatal(e)
	}
	if e = keys.Activate(cert); e != nil {
		t.Fatal(e)
	}
	stable := filepath.Join(dir, "stable.json")
	if e = store.WritePublicExclusive(stable, []byte(`{"committed":true}`)); e != nil {
		t.Fatal(e)
	}
	filler, e := os.OpenFile(filepath.Join(dir, "filler"), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if e != nil {
		t.Fatal(e)
	}
	defer filler.Close()
	var allocated int64
	for _, step := range []int64{1 << 20, 4096} {
		for allocated+step <= 1<<30 {
			e = syscall.Fallocate(int(filler.Fd()), 0, allocated, step)
			if errors.Is(e, syscall.EINTR) {
				continue
			}
			if errors.Is(e, syscall.ENOSPC) {
				break
			}
			if e != nil {
				t.Fatal(e)
			}
			allocated += step
		}
	}
	if !errors.Is(e, syscall.ENOSPC) {
		t.Fatal("did not reach real ENOSPC")
	}
	failed := filepath.Join(dir, "failed.json")
	if e = store.WritePublicExclusive(failed, []byte(`{"ready":true}`)); !errors.Is(e, syscall.ENOSPC) {
		t.Fatal("expected real public-write ENOSPC", e)
	}
	if _, e = os.Stat(failed); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("partial ready file exposed")
	}
	var rejected [32]byte
	rejectedAt := 0
	for i := 1; i <= 1024; i++ {
		var session [32]byte
		binary.BigEndian.PutUint64(session[:8], uint64(i))
		e = keys.ReserveSign(cert.Root.RootID, 1, session, [32]byte{8})
		if e != nil {
			rejected = session
			rejectedAt = i
			break
		}
		e = keys.FinishSign(cert.Root.RootID, session, false)
		if e != nil {
			rejected = session
			rejectedAt = i
			break
		}
	}
	if rejectedAt == 0 || !errors.Is(e, syscall.ENOSPC) {
		t.Fatal("private storage did not fail closed with ENOSPC", e)
	}
	if e = filler.Close(); e != nil {
		t.Fatal(e)
	}
	if e = os.Remove(filepath.Join(dir, "filler")); e != nil {
		t.Fatal(e)
	}
	if e = keys.Close(); e != nil {
		t.Fatal(e)
	}
	keys, e = Open(home)
	if e != nil {
		t.Fatal(e)
	}
	defer keys.Close()
	if e = keys.RecoverOperations(); e != nil {
		t.Fatal(e)
	}
	current, _, e := keys.LoadCurrent(cert.Root.RootID, cert.Manifest.Next.Members[0].NodeID)
	if e != nil {
		t.Fatal("committed root lost", e)
	}
	p, e := current.Current()
	if e != nil || p.Epoch != 1 || p.RootPoint != cert.Root.RootPoint {
		t.Fatal("root corrupted", e)
	}
	// A failed commit may be uncertain. Never infer nonce reuse permission.
	e = keys.ReserveSign(cert.Root.RootID, 1, rejected, [32]byte{8})
	if e != nil && !errors.Is(e, tss.ErrReplay) {
		t.Fatal("failed reservation recovery", e)
	}
	if e == nil {
		if e = keys.FinishSign(cert.Root.RootID, rejected, false); e != nil {
			t.Fatal(e)
		}
	}
	if e = keys.ReserveSign(cert.Root.RootID, 1, [32]byte{255, 255}, [32]byte{9}); e != nil {
		t.Fatal("fresh reservation after space restored", e)
	}
	raw, e := store.ReadPublic(stable, 4096)
	if e != nil || string(raw) != `{"committed":true}` {
		t.Fatal("old public commit changed", e)
	}
	if e = store.WritePublicExclusive(failed, []byte(`{"ready":true}`)); e != nil {
		t.Fatal("write after restoring space", e)
	}
	t.Logf("public real ENOSPC allocated_bytes=%d rejected_reservation=%d root_preserved=true", allocated, rejectedAt)
}

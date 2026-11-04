package p2p

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

type boundedZeros struct{ until time.Time }

func (z boundedZeros) Read(p []byte) (int, error) {
	if time.Now().After(z.until) {
		return 0, context.DeadlineExceeded
	}
	clear(p)
	return len(p), nil
}

func TestKernelHardLimits(t *testing.T) {
	root := os.Getenv("D12_P2P_STATE")
	if root == "" || os.Getenv("D12_P2P_HARDLIMITS") != "1" {
		t.Skip("explicit dedicated quota exhaustion opt-in required")
	}
	if err := validateState(root); err != nil {
		t.Fatal(err)
	}
	info, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		t.Fatal(err)
	}
	available := int64(0)
	for _, line := range strings.Split(string(info), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 1 && fields[0] == "MemAvailable:" {
			available, _ = strconv.ParseInt(fields[1], 10, 64)
		}
	}
	if available < 3*1024*1024 {
		t.Skip("need at least 3GiB available for isolated exhaustion probes")
	}
	lock, err := os.OpenFile(filepath.Join(root, "observer.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal("quota mount in use")
	}
	file, err := os.CreateTemp(root, "quota-probe-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close(); os.Remove(file.Name()) })
	var fs syscall.Statfs_t
	if err := syscall.Statfs(root, &fs); err != nil {
		t.Fatal(err)
	}
	written, err := io.CopyN(file, boundedZeros{until: time.Now().Add(60 * time.Second)}, int64(fs.Blocks)*fs.Bsize+1)
	if !errors.Is(err, syscall.ENOSPC) {
		t.Fatalf("quota did not reject overflow: bytes=%d err=%v", written, err)
	}
	t.Logf("kernel rejected tmpfs overflow with ENOSPC after %d bytes", written)
	file.Close()
	if err := os.Remove(file.Name()); err != nil {
		t.Fatal(err)
	}
	var token [8]byte
	if _, err := rand.Read(token[:]); err != nil {
		t.Fatal(err)
	}
	unit := "naxa-btc-limit-probe-" + hex.EncodeToString(token[:]) + ".service"
	t.Cleanup(func() {
		_ = exec.Command("systemctl", "--user", "stop", unit).Run()
		_ = exec.Command("systemctl", "--user", "reset-failed", unit).Run()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// Exercise the same kernel mechanism at 32MiB to avoid needlessly
	// allocating 512MiB on the host. Live Source tests separately assert
	// that its actual service has MemoryMax=512MiB.
	output, runErr := exec.CommandContext(ctx, "systemd-run", "--user", "--quiet", "--wait", "--pipe", "--unit="+unit, "--property=MemoryMax=32M", "--property=MemorySwapMax=0", "--property=RuntimeMaxSec=15s", "/usr/bin/python3", "-c", "x=bytearray(128*1024*1024); print(len(x))").CombinedOutput()
	status, err := exec.Command("systemctl", "--user", "show", unit, "-p", "Result", "-p", "MemoryMax", "-p", "MemoryPeak").CombinedOutput()
	if err != nil || runErr == nil || !bytes.Contains(status, []byte("Result=oom-kill")) || !bytes.Contains(status, []byte("MemoryMax=33554432")) {
		t.Fatalf("memory limit not enforced: %v %s %s", runErr, output, status)
	}
	t.Logf("kernel terminated only the owned over-limit service: %s", status)
}

package neutrinobackend

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAggregateWireBudgetAndEmptyRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b := &NeutrinoBackend{readLeft: 3, writeLeft: 3, cancel: cancel, connections: make(map[*budgetConn]struct{})}
	a, peer := net.Pipe()
	defer a.Close()
	defer peer.Close()
	c := &budgetConn{Conn: a, owner: b}
	if n, e := c.Read(nil); n != 0 || e != nil || ctx.Err() != nil {
		t.Fatal("empty read spent budget", n, e)
	}
	done := make(chan struct{})
	go func() { defer close(done); _, _ = peer.Write([]byte{1, 2, 3}) }()
	if n, e := c.Read(make([]byte, 8)); n != 3 || e != nil {
		t.Fatal("read cap", n, e)
	}
	<-done
	d, other := net.Pipe()
	defer d.Close()
	defer other.Close()
	second := &budgetConn{Conn: d, owner: b}
	if _, e := second.Read(make([]byte, 1)); !errors.Is(e, io.ErrUnexpectedEOF) {
		t.Fatal("reconnect reset shared quota", e)
	}
	if ctx.Err() != context.Canceled {
		t.Fatal("budget exhaustion did not stop lifetime")
	}
}

func TestConfiguredNumericPeersDoNotRequireDNS(t *testing.T) {
	for _, address := range []string{"127.0.0.1:1234", "127.0.0.1", "[::1]:1234", "::1"} {
		ips, e := numericLoopbackOnly(address)
		if e != nil || len(ips) != 1 || !ips[0].IsLoopback() {
			t.Fatal(address, ips, e)
		}
	}
	for _, address := range []string{"example.com:8333", "8.8.8.8:8333", "localhost"} {
		if _, e := numericLoopbackOnly(address); e == nil {
			t.Fatal("discovery admitted", address)
		}
	}
}

func TestStateAdmissionFailureReleasesOwner(t *testing.T) {
	dir := testStateDir(t)
	f, err := os.Create(filepath.Join(dir, "oversize"))
	if err != nil {
		t.Fatal(err)
	}
	if err = f.Truncate((32 << 20) + 1); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	b, _ := NewNeutrinoBackend(NeutrinoConfig{StateDir: dir, QuotaRoot: filepath.Dir(dir), Peers: []string{unusedPeer(t)}})
	if err = b.Start(context.Background()); err == nil {
		b.Close()
		t.Fatal("oversize state admitted")
	}
	if neutrinoOwner.Load() {
		t.Fatal("failed admission retained process ownership")
	}
	if err = b.Close(); err != nil {
		t.Fatal(err)
	}
}

func headerDescriptors(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skip("requires Linux /proc FD evidence")
	}
	count := 0
	for _, entry := range entries {
		target, err := os.Readlink(filepath.Join("/proc/self/fd", entry.Name()))
		if err == nil && strings.HasPrefix(target, dir+string(os.PathSeparator)) && strings.HasSuffix(target, ".bin") {
			count++
		}
	}
	return count
}

func TestCandidateHeaderDescriptorStatus(t *testing.T) {
	dir := testStateDir(t)
	b, err := NewNeutrinoBackend(NeutrinoConfig{StateDir: dir, QuotaRoot: filepath.Dir(dir), Peers: []string{unusedPeer(t)}})
	if err != nil {
		t.Fatal(err)
	}
	if err = b.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err = b.Close(); err != nil {
		t.Fatal(err)
	}
	n := headerDescriptors(t, dir)
	runtime.KeepAlive(b)
	if n != 0 {
		t.Fatalf("admission rejected: Stop/CloseHeaderStores/DB.Close left %d header descriptors open", n)
	}
}

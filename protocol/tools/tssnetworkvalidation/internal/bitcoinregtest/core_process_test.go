package bitcoinregtest

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func unusedTestPort(t *testing.T) int {
	t.Helper()
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	port := l.Addr().(*net.TCPAddr).Port
	if e := l.Close(); e != nil {
		t.Fatal(e)
	}
	return port
}

func TestRegtestEnvironmentGuards(t *testing.T) {
	tools := t.TempDir()
	for _, name := range []string{"bitcoind", "bitcoin-cli"} {
		if e := os.WriteFile(filepath.Join(tools, name), []byte("#!/bin/sh\nexit 1\n"), 0700); e != nil {
			t.Fatal(e)
		}
	}
	good := func() RegtestOptions {
		state := t.TempDir()
		if e := os.Chmod(state, 0700); e != nil {
			t.Fatal(e)
		}
		return RegtestOptions{StateDir: state, CoreBin: tools, RPCPort: unusedTestPort(t)}
	}
	if e := validateRegtestOptions(good()); e != nil {
		t.Fatal("valid isolated options rejected", e)
	}
	for _, change := range []func(*RegtestOptions){func(o *RegtestOptions) { o.StateDir = "relative" }, func(o *RegtestOptions) { o.CoreBin = "relative" }, func(o *RegtestOptions) { o.RPCPort = 0 }, func(o *RegtestOptions) { os.WriteFile(filepath.Join(o.StateDir, "old"), []byte("old"), 0600) }, func(o *RegtestOptions) {
		target := o.StateDir
		o.StateDir = filepath.Join(t.TempDir(), "link")
		if e := os.Symlink(target, o.StateDir); e != nil {
			t.Fatal(e)
		}
	}} {
		o := good()
		change(&o)
		if e := validateRegtestOptions(o); !errors.Is(e, ErrRegtestConfig) {
			t.Fatal("unsafe options", e)
		}
	}
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	o := good()
	o.RPCPort = listener.Addr().(*net.TCPAddr).Port
	if e := validateRegtestOptions(o); !errors.Is(e, ErrRegtestConfig) {
		t.Fatal("occupied port accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if p, e := startCore(ctx, good()); e == nil || p != nil {
		t.Fatal("cancelled start")
	}
}

func TestOwnedCoreLifecycle(t *testing.T) {
	tools := t.TempDir()
	state := t.TempDir()
	if e := os.Chmod(state, 0700); e != nil {
		t.Fatal(e)
	}
	daemon := `state=""
for arg; do case "$arg" in -datadir=*) state="${arg#-datadir=}";; esac; done
echo $$ > "$state/fakepid"
trap 'exit 0' TERM
while :; do sleep 0.02; done`
	cli := `state=""
for arg; do case "$arg" in -datadir=*) state="${arg#-datadir=}";; esac; last="$arg"; done
if [ "$last" = stop ]; then
 if [ ! -e "$state/first-stop" ]; then touch "$state/first-stop"; exit 1; fi
 kill -TERM "$(cat "$state/fakepid")"; exit 0
fi
if [ -e "$state/fakepid" ]; then printf '{"chain":"regtest"}'; else exit 1; fi`
	for name, body := range map[string]string{"bitcoind": daemon, "bitcoin-cli": cli} {
		if e := os.WriteFile(filepath.Join(tools, name), []byte("#!/bin/sh\n"+body+"\n"), 0700); e != nil {
			t.Fatal(e)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	port := unusedTestPort(t)
	p, e := startCore(ctx, RegtestOptions{StateDir: state, CoreBin: tools, RPCPort: port})
	if e != nil {
		t.Fatal(e)
	}
	defer p.Close()
	cancel()
	if e := p.Close(); e != nil {
		t.Fatal("independent cleanup", e)
	}
	if e := p.Close(); e != nil {
		t.Fatal("idempotent cleanup", e)
	}
	select {
	case <-p.done:
	default:
		t.Fatal("child not reaped")
	}
	if e := validateRegtestOptions(RegtestOptions{StateDir: state, CoreBin: tools, RPCPort: port}); !errors.Is(e, ErrRegtestConfig) {
		t.Fatal("used state accepted")
	}
}

package neutrinovalidation

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"testing"
	"time"

	"github.com/lightninglabs/neutrino"
)

func TestNoPeersTimeoutAndRecovery(t *testing.T) {
	dir := t.TempDir()
	for attempt := 0; attempt < 2; attempt++ {
		svc, closeService, err := openService(dir, []string{"127.0.0.1:1"})
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			_, err := svc.GetBlock(regtestGenesis(), neutrino.Timeout(20*time.Millisecond))
			done <- err
		}()
		select {
		case err := <-done:
			closeService()
			t.Fatalf("expected observed upstream timeout limitation, got %v", err)
		case <-time.After(300 * time.Millisecond):
			t.Log("upstream GetBlock still pending despite 20ms option and no peers")
		}
		stopped := make(chan error, 1)
		go func() { stopped <- closeService() }()
		select {
		case err := <-stopped:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("service shutdown timed out")
		}
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("missing shutdown error")
			}
		case <-time.After(time.Second):
			t.Fatal("GetBlock leaked after Stop")
		}
	}
}

func TestProbeChild(t *testing.T) {
	if os.Getenv("NAXA_NEUTRINO_CHILD") != "1" {
		t.Skip("subprocess entry only")
	}
	svc, closeService, err := openService(os.Getenv("NAXA_NEUTRINO_DIR"), []string{"127.0.0.1:1"})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	go func() {
		<-interrupt
		if os.Getenv("NAXA_NEUTRINO_IGNORE_STOP") == "1" {
			return
		}
		if err := closeService(); err != nil {
			os.Exit(3)
		}
		os.Exit(0)
	}()
	fmt.Println("READY")
	_, _ = svc.GetBlock(regtestGenesis())
	select {}
}

func TestOwnedProcessCancelAndReopen(t *testing.T) {
	for _, force := range []bool{false, true} {
		t.Run(fmt.Sprintf("forced=%v", force), func(t *testing.T) {
			dir := t.TempDir()
			cmd := exec.Command(os.Args[0], "-test.run=^TestProbeChild$")
			cmd.Env = append(os.Environ(), "NAXA_NEUTRINO_CHILD=1", "NAXA_NEUTRINO_DIR="+dir)
			if force {
				cmd.Env = append(cmd.Env, "NAXA_NEUTRINO_IGNORE_STOP=1")
			}
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			cmd.Stderr = os.Stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			wait := make(chan error, 1)
			go func() { wait <- cmd.Wait() }()
			t.Cleanup(func() { _ = cmd.Process.Kill() })
			ready := make(chan bool, 1)
			go func() {
				s := bufio.NewScanner(out)
				for s.Scan() {
					if s.Text() == "READY" {
						ready <- true
						return
					}
				}
				ready <- false
			}()
			select {
			case ok := <-ready:
				if !ok {
					t.Fatal("child not ready")
				}
			case <-time.After(30 * time.Second):
				t.Fatal("child readiness timeout")
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			// Race-instrumented children also perform exit-time checks. The
			// normal path uses the proposed five-second shutdown allowance;
			// only the deliberately unresponsive child uses a short grace.
			grace := 5 * time.Second
			if force {
				grace = 300 * time.Millisecond
			}
			killed, err := cancelOwned(ctx, cmd, wait, grace)
			if err != nil {
				t.Fatal(err)
			}
			if killed != force {
				t.Fatalf("forced=%v want %v", killed, force)
			}
			svc, closeService, err := openService(dir, []string{"127.0.0.1:1"})
			if err != nil {
				t.Fatalf("cannot reopen after child exit: %v", err)
			}
			_, height, err := svc.BlockHeaders.ChainTip()
			if err != nil || height != 0 {
				t.Fatalf("recovered tip=%d err=%v", height, err)
			}
			if err := closeService(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

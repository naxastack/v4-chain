package runtime

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	transport "github.com/dydxprotocol/v4-chain/protocol/tss/transport/libp2p"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Fault instructions are interpreted only by this test binary, never the CLI.
func TestEpochFaultWorkerChild(t *testing.T) {
	path := os.Getenv("NAXA_TSS_EPOCH_TEST_CHILD")
	if path == "" {
		t.Skip("test subprocess only")
	}
	raw, e := store.ReadPublic(path, 4096)
	if e != nil {
		os.Exit(2)
	}
	var job faultJob
	if json.Unmarshal(raw, &job) != nil {
		os.Exit(2)
	}
	raw, e = store.ReadPublic(job.Manifest, manifest.MaxManifestBytes)
	if e != nil {
		os.Exit(2)
	}
	m, e := manifest.Decode(raw)
	if e != nil {
		os.Exit(2)
	}
	raw, e = store.ReadPublic(job.Auth, maintenance.MaxHistoryBytes)
	if e != nil {
		os.Exit(2)
	}
	var h maintenance.History
	if maintenance.Decode(raw, &h, maintenance.MaxHistoryBytes) != nil {
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	lifetime := 40 * time.Second
	if job.Fault == "partition" || job.Fault == "partition-peer" {
		lifetime = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, lifetime)
	defer cancel()
	seen := map[string]bool{}
	var ownedHost *transport.Host
	boundary := func(stage string) error {
		if !seen[stage] {
			seen[stage] = true
			if e := store.WritePublicExclusive(job.Notice+"-"+stage+".json", []byte(`{"Observed":true}`)); e != nil {
				return e
			}
		}
		if stage == job.Pause {
			if job.Fault == "partition" || job.Fault == "partition-peer" {
				if partitionTestBoundary == nil {
					return tss.ErrConfig
				}
				return partitionTestBoundary(ctx, m, job.Node, stage, job.Notice, job.Fault)
			}
			if job.Fault == "disconnect" {
				if ownedHost == nil {
					return tss.ErrProtocol
				}
				closeCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
				err := ownedHost.Close(closeCtx)
				stop()
				if err != nil {
					return err
				}
				return context.Canceled
			}
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	}
	if m.Operation == manifest.Sign {
		p, err := h.Current()
		if err != nil {
			os.Exit(2)
		}
		w, err := NewSigningWorker(job.Home, job.Node, m, p.RootID)
		if err != nil {
			os.Exit(tss.ExitCode(err))
		}
		w.testBoundary = boundary
		_, e = w.Run(ctx, func(s SigningSummary) error {
			raw, err := json.Marshal(s)
			if err != nil {
				return err
			}
			return store.WritePublicExclusive(job.Notice+"-ready.json", raw)
		})
	} else {
		w, err := NewMaintenanceWorker(job.Home, job.Node, m, h)
		if err != nil {
			os.Exit(tss.ExitCode(err))
		}
		w.testBoundary = boundary
		w.testHost = func(h *transport.Host) { ownedHost = h }
		_, e = w.Run(ctx, func(s MaintenanceSummary) error {
			raw, err := json.Marshal(s)
			if err != nil {
				return err
			}
			return store.WritePublicExclusive(job.Notice+"-ready.json", raw)
		})
	}
	if errors.Is(e, tss.ErrResource) {
		os.Exit(90)
	}
	os.Exit(tss.ExitCode(e))
}
func startEpochChild(t *testing.T, job faultJob) *faultChild {
	t.Helper()
	raw, e := json.Marshal(job)
	if e != nil {
		t.Fatal(e)
	}
	path := job.Notice + "-job.json"
	if e = store.WritePublicExclusive(path, raw); e != nil {
		t.Fatal(e)
	}
	binary, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(binary, "-test.run=^TestEpochFaultWorkerChild$")
	cmd.Env = append(os.Environ(), "NAXA_TSS_EPOCH_TEST_CHILD="+path)
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	c := &faultChild{cmd: cmd, done: make(chan error, 1), job: job}
	go func() { c.done <- cmd.Wait() }()
	t.Cleanup(func() {
		if !c.joined {
			_ = cmd.Process.Kill()
			select {
			case <-c.done:
				c.joined = true
			case <-time.After(6 * time.Second):
				t.Error("epoch child not joined")
			}
		}
	})
	return c
}
func epochNotice(t *testing.T, c *faultChild, stage string) []byte {
	t.Helper()
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		raw, e := store.ReadPublic(c.job.Notice+"-"+stage+".json", maintenance.MaxHistoryBytes+65536)
		if e == nil {
			return raw
		}
		select {
		case err := <-c.done:
			c.joined = true
			t.Fatalf("child exited before %s code=%d err=%v", stage, c.cmd.ProcessState.ExitCode(), err)
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %s notice", stage)
	return nil
}
func epochFixture(t *testing.T) (manifest.Manifest, maintenance.History, []faultJob) {
	t.Helper()
	children := faultNetwork(t, "")
	summary := waitNotice(t, children[0], "ready")
	for _, c := range children {
		waitNotice(t, c, "ready")
	}
	for _, c := range children {
		if code := stopFaultChild(t, c, false); code != 0 {
			t.Fatalf("initial DKG cleanup %d", code)
		}
	}
	cert, e := dkg.DecodeActivation(summary.ActivationCertificate)
	if e != nil {
		t.Fatal(e)
	}
	h := maintenance.History{Initial: cert}
	m := cert.Manifest
	raw, _ := json.Marshal(m)
	if e = json.Unmarshal(raw, &m); e != nil {
		t.Fatal(e)
	}
	dir := filepath.Dir(children[0].job.Home)
	path := filepath.Join(dir, "epoch-history.json")
	raw, e = h.Canonical()
	if e != nil {
		t.Fatal(e)
	}
	if e = store.WritePublicExclusive(path, raw); e != nil {
		t.Fatal(e)
	}
	jobs := make([]faultJob, 3)
	for i, c := range children {
		jobs[i] = faultJob{Home: c.job.Home, Node: c.job.Node, Auth: path, Notice: filepath.Join(dir, "epoch-"+c.job.Node)}
	}
	return m, h, jobs
}
func saveEpochManifest(t *testing.T, m manifest.Manifest, jobs []faultJob, label string) {
	t.Helper()
	raw, e := json.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(filepath.Dir(jobs[0].Home), label+"-manifest.json")
	if e = store.WritePublicExclusive(path, raw); e != nil {
		t.Fatal(e)
	}
	for i := range jobs {
		jobs[i].Manifest = path
	}
}

func TestMaintenancePartialActivationOriginalCertificateRecovery(t *testing.T) {
	if os.Getenv("NAXA_TSS_P2P_ADMISSION") != "1" {
		t.Skip("explicit test-process admission required")
	}
	m, h, jobs := epochFixture(t)
	old, e := h.Current()
	if e != nil {
		t.Fatal(e)
	}
	m.Operation = manifest.Refresh
	m.Old = m.Next
	m.OldEpoch = 1
	m.NextEpoch = 2
	m.RootPoint = old.RootPoint[:]
	m.ChainCode = old.ChainCode[:]
	rand.Read(m.SessionID[:])
	for i := range m.Participants {
		m.Participants[i].OldDealer = true
		m.Participants[i].OldSlot = m.Participants[i].NextSlot
	}
	saveEpochManifest(t, m, jobs, "maintenance")
	jobs[0].Pause = "before-activate"
	children := make([]*faultChild, 3)
	for i := range children {
		children[i] = startEpochChild(t, jobs[i])
	}
	epochNotice(t, children[0], "before-activate")
	var active MaintenanceSummary
	if e = json.Unmarshal(epochNotice(t, children[1], "ready"), &active); e != nil {
		t.Fatal(e)
	}
	epochNotice(t, children[2], "ready")
	if code := stopFaultChild(t, children[0], true); code != -1 {
		t.Fatalf("expected kill, got %d", code)
	}
	for _, c := range children[1:] {
		if code := stopFaultChild(t, c, false); code != 0 {
			t.Fatalf("completed maintenance close %d", code)
		}
	}
	s, e := keystore.Open(jobs[0].Home)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.RecoverEpochs(); e != nil {
		t.Fatal(e)
	}
	if e = s.RecoverOperations(); e != nil {
		t.Fatal(e)
	}
	if e = s.ReserveSign(old.RootID, old.Epoch, [32]byte{8}, [32]byte{9}); e == nil {
		t.Fatal("uncertain maintenance unlocked old signing")
	}
	cert := active.History.Steps[len(active.History.Steps)-1]
	if e = s.ActivateEpoch(cert); e != nil {
		t.Fatal(e)
	}
	current, _, e := s.LoadCurrent(old.RootID, jobs[0].Node)
	if e != nil {
		t.Fatal(e)
	}
	p, e := current.Current()
	if e != nil || p.Epoch != 2 {
		t.Fatal("certificate recovery failed", e)
	}
	if e = s.Activate(h.Initial); e == nil {
		t.Fatal("initial certificate rolled back maintained epoch")
	}
}

func TestSigningKilledSessionsAreConsumedAndFreshSessionWorks(t *testing.T) {
	if os.Getenv("NAXA_TSS_P2P_ADMISSION") != "1" {
		t.Skip("explicit test-process admission required")
	}
	for _, tc := range []struct {
		stage string
		kill  bool
	}{{"reserved-before-sdk", true}, {"sdk-output", true}, {"result-before-terminal", true}, {"reserved-before-sdk", false}, {"sdk-output", false}, {"result-before-terminal", false}} {
		stage := tc.stage
		name := stage
		if !tc.kill {
			name += "-cancel"
		}
		t.Run(name, func(t *testing.T) {
			m, h, jobs := epochFixture(t)
			p, e := h.Current()
			if e != nil {
				t.Fatal(e)
			}
			m.Operation = manifest.Sign
			m.Old = m.Next
			m.OldEpoch = 1
			m.NextEpoch = 1
			m.RootPoint = p.RootPoint[:]
			m.ChainCode = p.ChainCode[:]
			m.Path = []uint32{0, 1}
			derived, e := bitcoin.DerivePath(bitcoin.PublicRoot{Point: p.RootPoint, ChainCode: p.ChainCode}, m.Path)
			if e != nil {
				t.Fatal(e)
			}
			out, e := bitcoin.BuildOutput(derived)
			if e != nil {
				t.Fatal(e)
			}
			payment, e := bitcoin.BuildPayment(bitcoin.FundingUTXO{Outpoint: wire.OutPoint{Hash: chainhash.Hash{7}, Index: 1}, AmountSat: 100000, Script: out.Script}, out.Script, out.Script, 50000, 2000)
			if e != nil {
				t.Fatal(e)
			}
			m.Payment, e = bitcoin.EncodePaymentRequest(payment)
			if e != nil {
				t.Fatal(e)
			}
			msg, e := bitcoin.PaymentHash(payment)
			if e != nil {
				t.Fatal(e)
			}
			m.MessageDigest = msg[:]
			m.Signers = []uint16{1, 2}
			m.Participants = []manifest.RoleMember{{RouteSlot: 1, NodeID: jobs[0].Node, OldSlot: 1, OldDealer: true}, {RouteSlot: 2, NodeID: jobs[1].Node, OldSlot: 2, OldDealer: true}}
			// A bad claimed digest must fail before durable nonce reservation.
			// Restore the valid request and prove that the same unused session
			// can still be reserved, then use a fresh session for the fault run.
			bad := m
			bad.MessageDigest = append([]byte(nil), m.MessageDigest...)
			bad.MessageDigest[0] ^= 1
			worker, e := NewSigningWorker(jobs[0].Home, jobs[0].Node, bad, p.RootID)
			if e != nil {
				t.Fatal(e)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_, e = worker.Run(ctx, nil)
			cancel()
			if !errors.Is(e, tss.ErrConfig) {
				t.Fatalf("bad payment not rejected before transport: %v", e)
			}
			check, e := keystore.Open(jobs[0].Home)
			if e != nil {
				t.Fatal(e)
			}
			binding, _ := m.Digest()
			if e = check.ReserveSign(p.RootID, 1, m.SessionID, binding); e != nil {
				t.Fatal("bad payment consumed signing session", e)
			}
			if e = check.FinishSign(p.RootID, m.SessionID, false); e != nil {
				t.Fatal(e)
			}
			if e = check.Close(); e != nil {
				t.Fatal(e)
			}
			rand.Read(m.SessionID[:])
			saveEpochManifest(t, m, jobs, "sign-first")
			jobs[0].Pause = stage
			a := startEpochChild(t, jobs[0])
			var b *faultChild
			if stage != "reserved-before-sdk" {
				b = startEpochChild(t, jobs[1])
			}
			epochNotice(t, a, stage)
			code := stopFaultChild(t, a, tc.kill)
			if tc.kill && code != -1 || !tc.kill && code != 5 {
				t.Fatalf("unexpected interruption exit %d", code)
			}
			if b != nil {
				code := stopFaultChild(t, b, false)
				if code == 90 {
					t.Fatal("signing cancel exceeded resource postconditions")
				}
			}
			s, e := keystore.Open(jobs[0].Home)
			if e != nil {
				t.Fatal(e)
			}
			if e = s.RecoverOperations(); e != nil {
				t.Fatal(e)
			}
			hash, _ := m.Digest()
			if e = s.ReserveSign(p.RootID, 1, m.SessionID, hash); !errors.Is(e, tss.ErrReplay) {
				t.Fatal("killed session reused")
			}
			s.Close()
			rand.Read(m.SessionID[:])
			m.Attempt++
			saveEpochManifest(t, m, jobs, "sign-retry")
			for i := 0; i < 2; i++ {
				jobs[i].Notice += "-retry"
				jobs[i].Pause = ""
			}
			a = startEpochChild(t, jobs[0])
			b = startEpochChild(t, jobs[1])
			epochNotice(t, a, "ready")
			epochNotice(t, b, "ready")
			if code := stopFaultChild(t, a, false); code != 0 {
				t.Fatalf("new signing close %d", code)
			}
			if code := stopFaultChild(t, b, false); code != 0 {
				t.Fatalf("new signing close %d", code)
			}
		})
	}
}

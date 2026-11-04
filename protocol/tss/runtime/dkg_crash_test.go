package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"github.com/fxamacker/cbor/v2"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

type faultJob struct{ Home, Node, Manifest, Auth, Notice, Pause, Fault string }

// Set only by the tagged protocol-partition tests; absent from normal CLI.
var partitionTestBoundary func(context.Context, manifest.Manifest, string, string, string, string) error

// Only this _test.go entry point interprets fault configuration. The normal
// validation executable has no environment or CLI switch for these hooks.
func TestDKGFaultWorkerChild(t *testing.T) {
	jobPath := os.Getenv("NAXA_TSS_DKG_TEST_CHILD")
	if jobPath == "" {
		t.Skip("test subprocess only")
	}
	raw, e := store.ReadPublic(jobPath, 4096)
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
	raw, e = store.ReadPublic(job.Auth, 8192)
	if e != nil {
		os.Exit(2)
	}
	var auth []dkg.AuthDescriptor
	if json.Unmarshal(raw, &auth) != nil {
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	lifetime, cancel := context.WithTimeout(ctx, time.Duration(m.Limits.ProbeMS)*time.Millisecond)
	defer cancel()
	w, e := NewDKGWorker(job.Home, job.Node, m, auth)
	if e != nil {
		os.Exit(tss.ExitCode(e))
	}
	seen := map[string]bool{}
	injected := false
	w.testOutgoing = func(msg *protocol.Message) error {
		if injected || !(msg.RoundNumber == 3 && (job.Fault == "VSS" && !msg.Broadcast || job.Fault == "opening" && msg.Broadcast) || msg.RoundNumber == 2 && job.Fault == "commitment" && msg.Broadcast) {
			return nil
		}
		var body map[string]cbor.RawMessage
		if e := cbor.Unmarshal(msg.Data, &body); e != nil {
			return e
		}
		if job.Fault == "commitment" {
			var encoded []byte
			if e := cbor.Unmarshal(body["Phi_i"], &encoded); e != nil {
				return e
			}
			if len(encoded) < 5 {
				return tss.ErrProtocol
			}
			var exponent map[string]cbor.RawMessage
			if e := cbor.Unmarshal(encoded[4:], &exponent); e != nil {
				return e
			}
			var points [][]byte
			if e := cbor.Unmarshal(exponent["Coefficients"], &points); e != nil {
				return e
			}
			if len(points) < 2 {
				return tss.ErrProtocol
			}
			points[0] = append([]byte(nil), points[1]...)
			var e error
			exponent["Coefficients"], e = cbor.Marshal(points)
			if e != nil {
				return e
			}
			tail, e := cbor.Marshal(exponent)
			if e != nil {
				return e
			}
			encoded = append(encoded[:4:4], tail...)
			body["Phi_i"], e = cbor.Marshal(encoded)
			if e != nil {
				return e
			}
			msg.Data, e = cbor.Marshal(body)
			if e != nil {
				return e
			}
			injected = true
			return store.WritePublicExclusive(job.Notice+"-injected.json", []byte(`{"Injected":true}`))
		}
		key := "F_li"
		raw := make([]byte, 32)
		if job.Fault == "opening" {
			key = "C_l"
			if e := cbor.Unmarshal(body[key], &raw); e != nil {
				return e
			}
			raw[0] ^= 1
		}
		var e error
		body[key], e = cbor.Marshal(raw)
		if e != nil {
			return e
		}
		msg.Data, e = cbor.Marshal(body)
		injected = e == nil
		if e != nil {
			return e
		}
		return store.WritePublicExclusive(job.Notice+"-injected.json", []byte(`{"Injected":true}`))
	}
	w.testBoundary = func(stage string, s DKGSummary) error {
		if !seen[stage] {
			seen[stage] = true
			raw, e := json.Marshal(s)
			if e != nil {
				return e
			}
			if e = store.WritePublicExclusive(job.Notice+"-"+stage+".json", raw); e != nil {
				return e
			}
		}
		if stage == job.Pause {
			if job.Fault == "partition" {
				if partitionTestBoundary == nil {
					return tss.ErrConfig
				}
				return partitionTestBoundary(lifetime, m, job.Node, stage, job.Notice, job.Fault)
			}
			<-lifetime.Done()
			return lifetime.Err()
		}
		return nil
	}
	_, e = w.Run(lifetime, func(s DKGSummary) error {
		raw, err := json.Marshal(s)
		if err != nil {
			return err
		}
		return store.WritePublicExclusive(job.Notice+"-ready.json", raw)
	})
	// Cancellation and resource failure share the public exit category. Give
	// resource postcondition failures a TEST-ONLY distinct code, so cancellation
	// cannot accidentally hide a leaked FD/task or an exceeded close budget.
	if errors.Is(e, tss.ErrResource) {
		os.Exit(90)
	}
	os.Exit(tss.ExitCode(e))
}

type faultChild struct {
	cmd    *exec.Cmd
	done   chan error
	job    faultJob
	joined bool
}

func startFaultChild(t *testing.T, job faultJob) *faultChild {
	t.Helper()
	path := job.Notice + "-job.json"
	raw, e := json.Marshal(job)
	if e != nil {
		t.Fatal(e)
	}
	if e = store.WritePublicExclusive(path, raw); e != nil {
		t.Fatal(e)
	}
	binary, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(binary, "-test.run=^TestDKGFaultWorkerChild$")
	cmd.Env = append(os.Environ(), "NAXA_TSS_DKG_TEST_CHILD="+path)
	// No raw child stderr/SDK payload is logged by the parent. Exit status and
	// strictly public notices are sufficient for this lifecycle test.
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
				t.Error("fault child not joined")
			}
		}
	})
	return c
}
func waitNotice(t *testing.T, c *faultChild, stage string) DKGSummary {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		raw, e := store.ReadPublic(c.job.Notice+"-"+stage+".json", 65536)
		if e == nil {
			var s DKGSummary
			if json.Unmarshal(raw, &s) != nil {
				t.Fatal("bad public notice")
			}
			return s
		}
		select {
		case e := <-c.done:
			c.joined = true
			t.Fatalf("child exited before %s: %v", stage, e)
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %s notice", stage)
	return DKGSummary{}
}
func stopFaultChild(t *testing.T, c *faultChild, kill bool) int {
	t.Helper()
	if c.joined {
		return c.cmd.ProcessState.ExitCode()
	}
	select {
	case <-c.done:
		c.joined = true
		return c.cmd.ProcessState.ExitCode()
	default:
	}
	var e error
	if kill {
		e = c.cmd.Process.Kill()
	} else {
		e = c.cmd.Process.Signal(os.Interrupt)
	}
	if e != nil {
		t.Fatal(e)
	}
	select {
	case <-c.done:
		c.joined = true
		return c.cmd.ProcessState.ExitCode()
	case <-time.After(7 * time.Second):
		t.Fatal("child failed bounded close")
	}
	return -2
}
func faultNetwork(t *testing.T, pause string, fault ...string) []*faultChild {
	t.Helper()
	m, homes, ids := testkit.LocalNodes(t, 3)
	m.Operation = manifest.DKG
	m.Limits.ProbeMS = 45000
	if len(fault) > 0 {
		m.Limits.ProbeMS = 10000
	}
	if pause == "VSS" || pause == "opening" || pause == "commitment" {
		m.Limits.ProbeMS = 10000
	}
	auth := make([]dkg.AuthDescriptor, 3)
	for i := range homes {
		s, e := keystore.Open(homes[i])
		if e != nil {
			t.Fatal(e)
		}
		auth[i], e = s.InitAuth(m.NetworkID, m.Next.Members[i].NodeID, ids[i])
		if e != nil {
			t.Fatal(e)
		}
		s.Close()
		m.Next.Members[i].DKGAuthPublic = auth[i].AuthPublic[:]
	}
	publicDir := filepath.Dir(homes[0])
	if e := os.Chmod(publicDir, 0700); e != nil {
		t.Fatal(e)
	}
	manifestPath := filepath.Join(publicDir, "manifest.json")
	authPath := filepath.Join(publicDir, "auth.json")
	raw, _ := json.Marshal(m)
	if e := store.WritePublicExclusive(manifestPath, raw); e != nil {
		t.Fatal(e)
	}
	raw, _ = json.Marshal(auth)
	if e := store.WritePublicExclusive(authPath, raw); e != nil {
		t.Fatal(e)
	}
	children := make([]*faultChild, 3)
	for i := range homes {
		job := faultJob{Home: homes[i], Node: m.Next.Members[i].NodeID, Manifest: manifestPath, Auth: authPath, Notice: filepath.Join(publicDir, fmt.Sprintf("notice-%d", i))}
		if i == 0 {
			job.Pause = pause
			if len(fault) > 0 {
				job.Fault = fault[0]
			}
			if pause == "VSS" || pause == "opening" || pause == "commitment" {
				job.Fault = pause
				job.Pause = ""
			}
		}
		if pause == "active" && i == 2 {
			job.Pause = "prepared-sent"
		}
		children[i] = startFaultChild(t, job)
	}
	return children
}

func TestDKGSignedInvalidNetworkContributionsNeverActivate(t *testing.T) {
	if os.Getenv("NAXA_TSS_P2P_ADMISSION") != "1" {
		t.Skip("explicit test-process admission required")
	}
	for _, fault := range []string{"VSS", "opening", "commitment"} {
		t.Run(fault, func(t *testing.T) {
			children := faultNetwork(t, fault)
			rejected := false
			for _, c := range children {
				select {
				case <-c.done:
					c.joined = true
					code := c.cmd.ProcessState.ExitCode()
					if code == 3 {
						rejected = true
					}
					if code != 3 && code != 5 {
						t.Fatalf("unexpected fault exit=%d", code)
					}
				case <-time.After(16 * time.Second):
					t.Fatal("invalid ceremony failed to terminate")
				}
				if _, e := os.Lstat(c.job.Notice + "-active.json"); !os.IsNotExist(e) {
					t.Fatal("invalid contribution activated a root")
				}
			}
			if !rejected {
				t.Fatal("no worker explicitly rejected the bad contribution")
			}
			if _, e := os.Stat(children[0].job.Notice + "-injected.json"); e != nil {
				t.Fatal("fault never injected")
			}
		})
	}
}
func TestDKGCancelExactBoundaries(t *testing.T) {
	if os.Getenv("NAXA_TSS_P2P_ADMISSION") != "1" {
		t.Skip("explicit test-process admission required")
	}
	for _, stage := range []string{"before-sdk", "after-accept", "prepared-vote"} {
		t.Run(stage, func(t *testing.T) {
			children := faultNetwork(t, stage)
			notice := waitNotice(t, children[0], stage)
			if code := stopFaultChild(t, children[0], false); code != 5 {
				t.Fatalf("cancel exit=%d", code)
			}
			for _, c := range children[1:] {
				_ = stopFaultChild(t, c, false)
			}
			if stage == "prepared-vote" {
				s, e := keystore.Open(children[0].job.Home)
				if e != nil {
					t.Fatal(e)
				}
				defer s.Close()
				if e = s.Recover(); e != nil {
					t.Fatal(e)
				}
				status, e := s.Status(notice.Root.RootID)
				if e != nil || status.State != keystore.Uncertain {
					t.Fatal("cancel discarded prepared root")
				}
			}
		})
	}
}
func TestDKGPreparedKillAndPartialActivationRecovery(t *testing.T) {
	if os.Getenv("NAXA_TSS_P2P_ADMISSION") != "1" {
		t.Skip("explicit test-process admission required")
	}
	for _, stage := range []string{"prepared-vote", "active"} {
		t.Run(stage, func(t *testing.T) {
			children := faultNetwork(t, stage)
			notice := waitNotice(t, children[0], stage)
			for _, c := range children[1:] {
				_ = waitNotice(t, c, "prepared-vote")
			}
			if code := stopFaultChild(t, children[0], true); code == 0 {
				t.Fatal("kill returned success")
			}
			for _, c := range children[1:] {
				_ = stopFaultChild(t, c, false)
			}
			for i, c := range children {
				s, e := keystore.Open(c.job.Home)
				if e != nil {
					t.Fatal(e)
				}
				if e = s.Recover(); e != nil {
					t.Fatal(e)
				}
				status, e := s.Status(notice.Root.RootID)
				if e != nil {
					t.Fatal(e)
				}
				if stage == "prepared-vote" {
					if status.State != keystore.Uncertain {
						t.Fatal("missing certificate became active")
					}
					if e = s.CanStartDKG(); e == nil {
						t.Fatal("new DKG replaced uncertain root")
					}
				}
				if stage == "active" {
					if i == 2 && status.State != keystore.Uncertain {
						t.Fatal("fixture did not preserve the deliberately unactivated candidate")
					}
					cert, e := dkg.DecodeActivation(notice.ActivationCertificate)
					if e != nil {
						t.Fatal(e)
					}
					if e = s.Activate(cert); e != nil {
						t.Fatal(e)
					}
					if _, e = s.LoadActive(notice.Root.RootID, uint16(i+1)); e != nil {
						t.Fatal(e)
					}
				}
				if e = s.Close(); e != nil {
					t.Fatal(e)
				}
			}
		})
	}
}

func TestDKGComputingKillCannotReuseSession(t *testing.T) {
	if os.Getenv("NAXA_TSS_P2P_ADMISSION") != "1" {
		t.Skip("explicit test-process admission required")
	}
	children := faultNetwork(t, "after-accept")
	_ = waitNotice(t, children[0], "after-accept")
	if code := stopFaultChild(t, children[0], true); code == 0 {
		t.Fatal("killed computation reported success")
	}
	for _, c := range children[1:] {
		_ = stopFaultChild(t, c, false)
	}
	job := children[0].job
	job.Notice += "-replay"
	job.Pause = ""
	replay := startFaultChild(t, job)
	select {
	case <-replay.done:
		replay.joined = true
		if replay.cmd.ProcessState.ExitCode() != 3 {
			t.Fatal("old computation session accepted")
		}
	case <-time.After(7 * time.Second):
		t.Fatal("old session did not fail promptly")
	}
}

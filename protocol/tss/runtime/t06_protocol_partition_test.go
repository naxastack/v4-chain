//go:build naxa_tss_faulttest

package runtime

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	transport "github.com/dydxprotocol/v4-chain/protocol/tss/transport/libp2p"
)

func init() {
	partitionTestBoundary = func(ctx context.Context, m manifest.Manifest, node, stage, notice, mode string) error {
		slot, ok := m.Slot(node)
		if !ok {
			return tss.ErrConfig
		}
		if stage == "before-activate" {
			dir := filepath.Dir(notice)
			marker := func(id string) string {
				return filepath.Join(dir, fmt.Sprintf("partition-cert-%x-%s.json", m.SessionID[:8], id))
			}
			if e := store.WritePublicExclusive(marker(node), []byte(`{}`)); e != nil {
				return e
			}
			var peers []string
			for _, role := range m.Participants {
				peers = append(peers, marker(role.NodeID))
			}
			if e := persistentWait(ctx, peers...); e != nil {
				return e
			}
		}
		if mode == "partition-peer" {
			return nil
		}
		if e := transport.PartitionTestHost(m.SessionID, slot, true); e != nil {
			return e
		}
		if e := store.WritePublicExclusive(notice+"-partitioned.json", []byte(`{}`)); e != nil {
			return e
		}
		// The host and listener remain alive. Both inbound and outbound redials
		// are gated until the explicit bounded ceremony context expires.
		<-ctx.Done()
		if e := transport.PartitionTestHost(m.SessionID, slot, false); e != nil {
			return e
		}
		if e := store.WritePublicExclusive(notice+"-restored.json", []byte(`{}`)); e != nil {
			return e
		}
		return ctx.Err()
	}
}

func waitPartitionExit(t *testing.T, c *faultChild) int {
	t.Helper()
	if !c.joined {
		select {
		case <-c.done:
			c.joined = true
		case <-time.After(18 * time.Second):
			t.Fatal("partition did not terminate within its deadline")
		}
	}
	code := c.cmd.ProcessState.ExitCode()
	if code == 0 || code == 90 {
		t.Fatalf("partition unexpectedly succeeded or leaked resources: %d", code)
	}
	return code
}
func requireNoPartitionReady(t *testing.T, c *faultChild) {
	t.Helper()
	if _, e := os.Stat(c.job.Notice + "-ready.json"); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("partitioned ceremony reported ready", e)
	}
	if _, e := os.Stat(c.job.Notice + "-restored.json"); !errors.Is(e, os.ErrNotExist) && e != nil {
		t.Fatal(e)
	}
}
func partitionSignManifest(t *testing.T, m manifest.Manifest, h maintenance.History) manifest.Manifest {
	t.Helper()
	p, e := h.Current()
	if e != nil {
		t.Fatal(e)
	}
	m.Operation = manifest.Sign
	m.Old = m.Next
	m.OldEpoch = p.Epoch
	m.NextEpoch = p.Epoch
	m.RootPoint = p.RootPoint[:]
	m.ChainCode = p.ChainCode[:]
	m.Path = []uint32{0, 1}
	m.Signers = []uint16{1, 2}
	m.Participants = nil
	for i := 0; i < 2; i++ {
		member := m.Old.Members[i]
		m.Participants = append(m.Participants, manifest.RoleMember{NodeID: member.NodeID, RouteSlot: uint16(i + 1), OldSlot: uint16(i + 1), OldDealer: true})
	}
	d, e := bitcoin.DerivePath(bitcoin.PublicRoot{Point: p.RootPoint, ChainCode: p.ChainCode}, m.Path)
	if e != nil {
		t.Fatal(e)
	}
	out, e := bitcoin.BuildOutput(d)
	if e != nil {
		t.Fatal(e)
	}
	pay, e := bitcoin.BuildPayment(bitcoin.FundingUTXO{Outpoint: wire.OutPoint{Hash: chainhash.Hash{6}, Index: 1}, AmountSat: 100000, Script: out.Script}, out.Script, out.Script, 50000, 2000)
	if e != nil {
		t.Fatal(e)
	}
	m.Payment, e = bitcoin.EncodePaymentRequest(pay)
	if e != nil {
		t.Fatal(e)
	}
	digest, e := bitcoin.PaymentHash(pay)
	if e != nil {
		t.Fatal(e)
	}
	m.MessageDigest = digest[:]
	if _, e = rand.Read(m.SessionID[:]); e != nil {
		t.Fatal(e)
	}
	return m
}

func TestT06ProtocolPartitionDKG(t *testing.T) {
	if os.Getenv("NAXA_TSS_T06_INTEGRATION") != "1" {
		t.Skip("explicit protocol partition admission required")
	}
	children := faultNetwork(t, "before-sdk", "partition")
	waitNotice(t, children[0], "partitioned")
	for i, c := range children {
		code := waitPartitionExit(t, c)
		if i == 0 && code != 5 {
			t.Fatalf("partition target exit=%d", code)
		}
		requireNoPartitionReady(t, c)
	}
	if _, e := os.Stat(children[0].job.Notice + "-restored.json"); e != nil {
		t.Fatal("host was not explicitly restored", e)
	}
	t.Log("public DKG live-host partition: no Ready, deadline enforced, gate restored")
}

func TestT06ProtocolPartitionSigning(t *testing.T) {
	if os.Getenv("NAXA_TSS_T06_INTEGRATION") != "1" {
		t.Skip("explicit protocol partition admission required")
	}
	m, h, jobs := epochFixture(t)
	p, e := h.Current()
	if e != nil {
		t.Fatal(e)
	}
	m = partitionSignManifest(t, m, h)
	saveEpochManifest(t, m, jobs, "partition-sign")
	jobs[0].Pause = "sdk-output"
	jobs[0].Fault = "partition"
	jobs[1].Fault = "partition-peer"
	a := startEpochChild(t, jobs[0])
	b := startEpochChild(t, jobs[1])
	epochNotice(t, a, "partitioned")
	for i, c := range []*faultChild{a, b} {
		code := waitPartitionExit(t, c)
		if i == 0 && code != 5 {
			t.Fatalf("partition target exit=%d", code)
		}
		requireNoPartitionReady(t, c)
	}
	if _, e := os.Stat(a.job.Notice + "-restored.json"); e != nil {
		t.Fatal(e)
	}
	keys, e := keystore.Open(jobs[0].Home)
	if e != nil {
		t.Fatal(e)
	}
	if e = keys.RecoverOperations(); e != nil {
		t.Fatal(e)
	}
	digest, _ := m.Digest()
	if e = keys.ReserveSign(p.RootID, p.Epoch, m.SessionID, digest); !errors.Is(e, tss.ErrReplay) {
		t.Fatal("partition reused nonce session", e)
	}
	keys.Close()
	// The same root/home can sign a fresh session after restoring the network.
	if _, e = rand.Read(m.SessionID[:]); e != nil {
		t.Fatal(e)
	}
	m.Attempt++
	saveEpochManifest(t, m, jobs, "partition-sign-retry")
	for i := 0; i < 2; i++ {
		jobs[i].Pause = ""
		jobs[i].Fault = ""
		jobs[i].Notice += "-retry"
	}
	a = startEpochChild(t, jobs[0])
	b = startEpochChild(t, jobs[1])
	epochNotice(t, a, "ready")
	epochNotice(t, b, "ready")
	for _, c := range []*faultChild{a, b} {
		if code := stopFaultChild(t, c, false); code != 0 {
			t.Fatalf("fresh signing after partition exit=%d", code)
		}
	}
	t.Log("public signing live-host partition: old session refused, same-root fresh session completed")
}

func TestT06ProtocolPartitionMaintenance(t *testing.T) {
	if os.Getenv("NAXA_TSS_T06_INTEGRATION") != "1" {
		t.Skip("explicit protocol partition admission required")
	}
	for _, stage := range []string{"connected-before-protocol", "prepared-before-send", "before-activate"} {
		t.Run(stage, func(t *testing.T) {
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
			if _, e = rand.Read(m.SessionID[:]); e != nil {
				t.Fatal(e)
			}
			for i := range m.Participants {
				m.Participants[i].OldDealer = true
				m.Participants[i].OldSlot = m.Participants[i].NextSlot
			}
			saveEpochManifest(t, m, jobs, "partition-maintenance")
			jobs[0].Pause = stage
			jobs[0].Fault = "partition"
			for i := 1; i < len(jobs); i++ {
				jobs[i].Fault = "partition-peer"
				if stage == "before-activate" {
					jobs[i].Pause = stage
				}
			}
			var children []*faultChild
			for _, job := range jobs {
				children = append(children, startEpochChild(t, job))
			}
			epochNotice(t, children[0], "partitioned")
			if code := waitPartitionExit(t, children[0]); code != 5 {
				t.Fatalf("partition target exit=%d", code)
			}
			requireNoPartitionReady(t, children[0])
			if _, e := os.Stat(children[0].job.Notice + "-restored.json"); e != nil {
				t.Fatal(e)
			}
			for _, c := range children[1:] {
				waitPartitionExit(t, c)
				if stage != "before-activate" {
					requireNoPartitionReady(t, c)
				}
			}
			var recovered maintenance.History
			if stage == "before-activate" {
				// Activation can commit locally before final network flushing/Ready.
				// Query only public history, never deserialize participant Configs.
				peer, e := keystore.Open(jobs[1].Home)
				if e != nil {
					t.Fatal(e)
				}
				status, e := peer.CurrentStatus(old.RootID)
				peer.Close()
				if e != nil || len(status.History.Steps) != 1 {
					t.Fatal("missing committed public certificate", e)
				}
				recovered = status.History
			}
			keys, e := keystore.Open(jobs[0].Home)
			if e != nil {
				t.Fatal(e)
			}
			defer keys.Close()
			if e = keys.RecoverEpochs(); e != nil {
				t.Fatal(e)
			}
			if e = keys.RecoverOperations(); e != nil {
				t.Fatal(e)
			}
			if e = keys.ReserveSign(old.RootID, 1, [32]byte{6}, [32]byte{7}); e == nil {
				t.Fatal("partition unlocked frozen old epoch")
			}
			if stage == "before-activate" {
				cert := recovered.Steps[len(recovered.Steps)-1]
				if e = keys.ActivateEpoch(cert); e != nil {
					t.Fatal(e)
				}
				if e = keys.ActivateEpoch(cert); e != nil {
					t.Fatal("certificate replay", e)
				}
				current, _, e := keys.LoadCurrent(old.RootID, jobs[0].Node)
				if e != nil {
					t.Fatal(e)
				}
				p, e := current.Current()
				if e != nil || p.Epoch != 2 || p.RootPoint != old.RootPoint || p.ChainCode != old.ChainCode {
					t.Fatal("partition recovery changed public root", e)
				}
			}
			t.Logf("public live-host partition stage=%s safe_state=true", stage)
		})
	}
}

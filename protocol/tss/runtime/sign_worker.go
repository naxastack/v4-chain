package runtime

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"github.com/dydxprotocol/v4-chain/protocol/tss/session"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	transport "github.com/dydxprotocol/v4-chain/protocol/tss/transport/libp2p"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"net"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type SigningSummary struct {
	Resources        PublicSummary
	RootID           [32]byte
	Epoch            uint64
	Output           bitcoin.OutputPlan
	Signature        []byte
	MaxSDKStepMillis int64
}

type SigningWorker struct {
	home, node   string
	m            manifest.Manifest
	root         [32]byte
	local        uint16
	id           *store.Identity
	started      atomic.Bool
	testBoundary func(string) error
}

func NewSigningWorker(home, node string, m manifest.Manifest, root [32]byte) (*SigningWorker, error) {
	if m.Operation != manifest.Sign {
		return nil, tss.ErrOperationNotImplemented
	}
	if e := m.ValidateTransport(); e != nil {
		return nil, e
	}
	if root == ([32]byte{}) {
		return nil, tss.ErrConfig
	}
	raw, e := json.Marshal(m)
	if e != nil {
		return nil, tss.ErrConfig
	}
	m, e = manifest.Decode(raw)
	if e != nil {
		return nil, e
	}
	slot, ok := m.Slot(node)
	if !ok {
		return nil, tss.ErrAuth
	}
	id, e := store.LoadIdentity(home)
	if e != nil {
		return nil, e
	}
	member, _ := m.Route(slot)
	desc := id.Descriptor()
	if !member.SameIdentity(desc.PeerID, desc.IdentityPublic[:]) {
		return nil, tss.ErrAuth
	}
	return &SigningWorker{home: home, node: node, m: m, root: root, local: slot, id: id}, nil
}

// Run loads only this worker's encrypted share. A signing session is consumed
// durably before the native SDK may generate nonces. The public ready callback
// is not a final successful resource/cleanup report.
func (w *SigningWorker) Run(ctx context.Context, onReady func(SigningSummary) error) (summary SigningSummary, retErr error) {
	if e := ctx.Err(); e != nil {
		return summary, e
	}
	if !w.started.CompareAndSwap(false, true) {
		return summary, tss.ErrReplay
	}
	beforeFD, e := fdCount()
	if e != nil {
		return summary, e
	}
	beforeG := runtime.NumGoroutine()
	keys, e := keystore.Open(w.home)
	if e != nil {
		return summary, e
	}
	defer func() {
		retErr = errors.Join(retErr, keys.Close())
		if retErr != nil {
			summary = SigningSummary{}
		}
	}()
	if e = keys.Recover(); e != nil {
		return summary, e
	}
	if e = keys.RecoverEpochs(); e != nil {
		return summary, e
	}
	if e = keys.RecoverOperations(); e != nil {
		return summary, e
	}
	history, cfg, e := keys.LoadCurrent(w.root, w.node)
	if e != nil {
		return summary, e
	}
	root, e := history.Current()
	if e != nil {
		return summary, e
	}
	if root.NetworkID != w.m.NetworkID || root.Epoch != w.m.OldEpoch || root.Required != w.m.Old.RequiredSigners || len(root.Committee.Members) != len(w.m.Old.Members) || !bytes.Equal(root.RootPoint[:], w.m.RootPoint) || !bytes.Equal(root.ChainCode[:], w.m.ChainCode) {
		return summary, tss.ErrConflict
	}
	for _, p := range root.Committee.Members {
		found := false
		for _, member := range w.m.Old.Members {
			if p.NodeID == member.NodeID && p.Slot == member.Slot && p.PeerID == member.PeerID && p.IdentityPublic == member.IdentityPublic && bytes.Equal(p.DKGAuthPublic, member.DKGAuthPublic) {
				found = true
			}
		}
		if !found {
			return summary, tss.ErrAuth
		}
	}
	member, _ := w.m.Route(w.local)
	// Reject invalid payment commitments before reserving a nonce/session or
	// opening the transport. The SDK adapter independently repeats this check.
	derived, e := bitcoin.DerivePath(bitcoin.PublicRoot{Point: root.RootPoint, ChainCode: root.ChainCode}, w.m.Path)
	if e != nil {
		return summary, e
	}
	approvedOutput, e := bitcoin.BuildOutput(derived)
	if e != nil {
		return summary, e
	}
	_, paymentHash, e := bitcoin.ValidatePaymentRequest(w.m.Payment, approvedOutput)
	if e != nil || !bytes.Equal(paymentHash[:], w.m.MessageDigest) {
		return summary, tss.ErrConfig
	}
	hash, e := w.m.Digest()
	if e != nil {
		return summary, e
	}
	j, e := store.OpenJournal(w.home, w.m.Limits)
	if e != nil {
		return summary, e
	}
	defer func() {
		retErr = errors.Join(retErr, j.Close())
		if retErr != nil {
			summary = SigningSummary{}
		}
	}()
	recovered, e := j.Recover()
	if e != nil {
		return summary, e
	}
	if e = j.ReserveSession(w.m.SessionID, hash); e != nil {
		return summary, e
	}
	if e = keys.ReserveSign(w.root, w.m.OldEpoch, w.m.SessionID, hash); e != nil {
		return summary, e
	}
	reserved := true
	defer func() {
		if reserved {
			retErr = errors.Join(retErr, keys.FinishSign(w.root, w.m.SessionID, false))
			summary = SigningSummary{}
		}
	}()
	boundary := func(name string) error {
		if w.testBoundary != nil {
			return w.testBoundary(name)
		}
		return nil
	}
	if e = boundary("reserved-before-sdk"); e != nil {
		return summary, e
	}
	owned, cancel := context.WithCancel(ctx)
	router := session.NewRouter()
	var host *transport.Host
	var sub *session.Subscription
	var bridge *adapter.Bridge
	var pumps sync.WaitGroup
	public := PublicSummary{NodeID: w.node, PeerID: w.id.PeerID(), PID: os.Getpid(), SessionID: hex.EncodeToString(w.m.SessionID[:]), ManifestHash: hex.EncodeToString(hash[:]), Listener: member.Addresses[0], Recovered: len(recovered), BeforeFD: beforeFD, GoroutinesBefore: beforeG}
	var signature []byte
	var output bitcoin.OutputPlan
	ready := false
	maxStep := int64(0)
	checkStep := func(start time.Time) error {
		elapsed := time.Since(start).Milliseconds()
		if elapsed > maxStep {
			maxStep = elapsed
		}
		if elapsed > 2000 {
			return tss.ErrResource
		}
		return nil
	}
	defer func() {
		start := time.Now()
		cancel()
		router.Close()
		if bridge != nil {
			bridge.Driver().Stop()
		}
		closeCtx, stop := context.WithTimeout(context.Background(), time.Duration(w.m.Limits.CloseMS)*time.Millisecond)
		defer stop()
		if host != nil {
			retErr = errors.Join(retErr, host.Close(closeCtx))
			public.OwnedTasksAfter = host.ActiveTasks()
		}
		joined := make(chan struct{})
		go func() { pumps.Wait(); close(joined) }()
		select {
		case <-joined:
		case <-closeCtx.Done():
			retErr = errors.Join(retErr, tss.ErrResource)
		}
		state := store.Failed
		if retErr == nil && ready {
			state = store.Completed
			public.Status = "completed"
		} else {
			public.Status = "failed"
			if retErr == nil {
				retErr = tss.ErrProtocol
			}
		}
		if sub != nil {
			public.Counters = sub.Snapshot()
		}
		retErr = errors.Join(retErr, j.Finish(w.m.SessionID, state, store.Summary{IngressBytes: public.Counters.IngressBytes, EgressBytes: public.Counters.EgressBytes, Frames: public.Counters.Frames}))
		public.Journal, e = j.Stats()
		retErr = errors.Join(retErr, e, j.Close())
		if reserved {
			retErr = errors.Join(retErr, keys.FinishSign(w.root, w.m.SessionID, false))
			reserved = false
		}
		retErr = errors.Join(retErr, keys.Close())
		for {
			public.AfterFD, e = fdCount()
			public.GoroutinesAfter = runtime.NumGoroutine()
			if e != nil || public.AfterFD <= beforeFD && public.GoroutinesAfter <= beforeG || closeCtx.Err() != nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		retErr = errors.Join(retErr, e)
		public.PeakRSSBytes, e = rss()
		retErr = errors.Join(retErr, e)
		public.CloseMillis = time.Since(start).Milliseconds()
		addr := strings.Split(public.Listener, "/")
		if len(addr) == 5 {
			conn, err := net.DialTimeout("tcp4", net.JoinHostPort(addr[2], addr[4]), 50*time.Millisecond)
			if err == nil {
				conn.Close()
				retErr = errors.Join(retErr, tss.ErrResource)
			}
		}
		if public.AfterFD > beforeFD || public.GoroutinesAfter > beforeG || public.OwnedTasksAfter != 0 || public.PeakRSSBytes > 256<<20 || public.CloseMillis > int64(w.m.Limits.CloseMS) {
			retErr = errors.Join(retErr, tss.ErrResource)
		}
		if retErr == nil {
			summary = SigningSummary{Resources: public, RootID: w.root, Epoch: w.m.OldEpoch, Output: output, Signature: bytes.Clone(signature), MaxSDKStepMillis: maxStep}
		} else {
			summary = SigningSummary{}
		}
	}()
	sub, e = router.Subscribe(w.m, w.local)
	if e != nil {
		return summary, e
	}
	host, e = transport.NewHost(owned, w.id, w.m, w.local, router, sub)
	if e != nil {
		return summary, e
	}
	jobs := make(chan sendJob, 32)
	results := make(chan error, 32)
	pending := 0
	sequence := uint32(0)
	next := func() uint32 { sequence++; return sequence }
	pumps.Add(1)
	go func() {
		defer pumps.Done()
		for {
			select {
			case <-owned.Done():
				return
			case job := <-jobs:
				err := host.Send(owned, job.target, job.frame)
				select {
				case results <- err:
				case <-owned.Done():
					return
				}
				if err != nil {
					return
				}
			}
		}
	}()
	enqueue := func(frames []wire.Frame) error {
		for _, f := range frames {
			for _, role := range w.m.SortedParticipants() {
				if role.RouteSlot == w.local || f.Header.RecipientSlot != 0 && role.RouteSlot != f.Header.RecipientSlot {
					continue
				}
				select {
				case jobs <- sendJob{role.RouteSlot, f}:
					pending++
				default:
					return tss.ErrResource
				}
			}
		}
		return nil
	}
	if e = host.DialPeers(ctx); e != nil {
		return summary, e
	}
	start := time.Now()
	bridge, e = adapter.NewSigningBridge(w.m, w.local, w.id, j, next, cfg, w.root)
	cfg = nil
	if e != nil {
		return summary, e
	}
	if e = checkStep(start); e != nil {
		return summary, e
	}
	sdkOutput := bridge.Driver().Outgoing()
	for {
		if sdkOutput == nil && !ready && pending == 0 {
			start = time.Now()
			sig, out, err := bridge.Driver().SigningResult()
			if e = checkStep(start); e != nil {
				return summary, e
			}
			if err != nil && !errors.Is(err, adapter.ErrNotReady) {
				return summary, err
			}
			if err == nil {
				if e = boundary("result-before-terminal"); e != nil {
					return summary, e
				}
				if e = keys.FinishSign(w.root, w.m.SessionID, true); e != nil {
					return summary, e
				}
				reserved = false
				signature = sig
				output = out
				public.Status = "ready"
				public.GoroutinesReady = runtime.NumGoroutine()
				public.ReadyFD, e = fdCount()
				if e != nil {
					return summary, e
				}
				public.ConnectionsReady, public.StreamsReady = host.NetworkCounts()
				if public.GoroutinesReady > 256 || public.ConnectionsReady > 20 || public.StreamsReady > 40 {
					return summary, tss.ErrResource
				}
				if onReady != nil {
					if e = onReady(SigningSummary{Resources: public, RootID: w.root, Epoch: w.m.OldEpoch, Output: out, Signature: bytes.Clone(sig), MaxSDKStepMillis: maxStep}); e != nil {
						return summary, tss.ErrIO
					}
				}
				ready = true
			}
		}
		select {
		case <-ctx.Done():
			if ready && errors.Is(ctx.Err(), context.Canceled) {
				select {
				case err := <-host.Errors():
					return summary, err
				default:
					return summary, nil
				}
			}
			return summary, ctx.Err()
		case err := <-host.Errors():
			return summary, err
		case err := <-results:
			pending--
			if err != nil {
				return summary, err
			}
		case msg, ok := <-sdkOutput:
			if !ok {
				bridge.Driver().OutputClosed()
				sdkOutput = nil
				continue
			}
			start = time.Now()
			frames, err := bridge.Outgoing(msg)
			if err != nil {
				return summary, err
			}
			if e = checkStep(start); e != nil {
				return summary, e
			}
			if e = boundary("sdk-output"); e != nil {
				return summary, e
			}
			if e = enqueue(frames); e != nil {
				return summary, e
			}
		case f := <-sub.Messages():
			start = time.Now()
			frames, err := bridge.Receive(f)
			if err != nil {
				return summary, err
			}
			if e = checkStep(start); e != nil {
				return summary, e
			}
			if e = enqueue(frames); e != nil {
				return summary, e
			}
		}
	}
}

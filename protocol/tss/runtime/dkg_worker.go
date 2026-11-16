package runtime

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"github.com/dydxprotocol/v4-chain/protocol/tss/session"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	transport "github.com/dydxprotocol/v4-chain/protocol/tss/transport/libp2p"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"net"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type DKGSummary struct {
	Resources             PublicSummary
	Root                  dkg.PublicRoot
	ActivationCertificate []byte
	KeygenCount           uint32
	MaxSDKStepMillis      int64
}
type DKGWorker struct {
	embedded       bool
	activationGate ActivationGate
	home, node     string
	m              manifest.Manifest
	auth           []dkg.AuthDescriptor
	local          uint16
	id             *store.Identity
	started        atomic.Bool
	// Per-instance fault observation is unexported and never configured by the
	// validation CLI. Test binaries use it to stop at exact durable boundaries.
	testBoundary func(string, DKGSummary) error
	testOutgoing func(*protocol.Message) error
}

func NewDKGWorker(home, node string, m manifest.Manifest, auth []dkg.AuthDescriptor) (*DKGWorker, error) {
	if e := dkg.ValidateAuth(m, auth); e != nil {
		return nil, e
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
	return &DKGWorker{home: home, node: node, m: m, auth: append([]dkg.AuthDescriptor(nil), auth...), local: slot, id: id}, nil
}

// Run has ONE owner for SDK input, certification, prepare, and activation. SDK
// completion does not stop network service. The coordinator cancels only after
// every independent worker has published its own durable active status.
func (w *DKGWorker) Run(ctx context.Context, onReady func(DKGSummary) error) (summary DKGSummary, retErr error) {
	if e := ctx.Err(); e != nil {
		return summary, e
	}
	if !w.started.CompareAndSwap(false, true) {
		return summary, tss.ErrReplay
	}
	beforeFD, e := fdCount()
	if e != nil {
		return summary, tss.ErrIO
	}
	beforeG := runtime.NumGoroutine()
	keys, e := keystore.Open(w.home)
	if e != nil {
		return summary, e
	}
	defer func() {
		retErr = errors.Join(retErr, keys.Close())
		if retErr != nil {
			summary = DKGSummary{}
		}
	}()
	if e = keys.Recover(); e != nil {
		return summary, e
	}
	if e = keys.CanStartDKG(); e != nil {
		return summary, e
	}
	if e = keys.CheckAuth(w.auth[w.local-1], w.id); e != nil {
		return summary, e
	}
	j, e := store.OpenJournal(w.home, w.m.Limits)
	if e != nil {
		return summary, e
	}
	defer func() {
		retErr = errors.Join(retErr, j.Close())
		if retErr != nil {
			summary = DKGSummary{}
		}
	}()
	recovered, e := j.Recover()
	if e != nil {
		return summary, e
	}
	hash, e := w.m.Digest()
	if e != nil {
		return summary, e
	}
	if e = j.ReserveSession(w.m.SessionID, hash); e != nil {
		return summary, e
	}
	owned, cancel := context.WithCancel(ctx)
	router := session.NewRouter()
	var host *transport.Host
	var sub *session.Subscription
	var bridge *adapter.Bridge
	var pumps sync.WaitGroup
	ready := false
	pending := 0
	sequence := uint32(0)
	next := func() uint32 { sequence++; return sequence }
	member, _ := w.m.Route(w.local)
	public := PublicSummary{NodeID: w.node, PeerID: w.id.PeerID(), PID: os.Getpid(), SessionID: hex.EncodeToString(w.m.SessionID[:]), ManifestHash: hex.EncodeToString(hash[:]), Status: "active", Listener: member.Addresses[0], Recovered: len(recovered), BeforeFD: beforeFD, GoroutinesBefore: beforeG}
	var root dkg.PublicRoot
	var certRaw []byte
	var keygenCount uint32
	var maxStep int64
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
	boundary := func(stage string) error {
		if w.testBoundary == nil {
			return nil
		}
		return w.testBoundary(stage, DKGSummary{Resources: public, Root: root, ActivationCertificate: certRaw, KeygenCount: keygenCount})
	}
	// Close the stores before measuring descriptors; the outer deferred Close is
	// idempotent in bbolt/Home and propagates errors only once below.
	defer func() {
		start := time.Now()
		// Best-effort authenticated public abort; never send native SDK error
		// strings or private data. One shared deadline bounds all recipients.
		if retErr != nil && host != nil {
			abort, e := wire.NewFrame(w.m, wire.Abort, w.local, 0, 102, next(), []byte{0, 1}, w.id)
			if e == nil {
				abortCtx, stopAbort := context.WithTimeout(context.Background(), 200*time.Millisecond)
				for _, role := range w.m.SortedParticipants() {
					if role.RouteSlot != w.local {
						_ = host.Send(abortCtx, role.RouteSlot, abort)
					}
				}
				stopAbort()
			}
		}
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
		if sub != nil {
			public.Counters = sub.Snapshot()
		}
		status := store.Failed
		if retErr == nil && ready {
			status = store.Completed
			public.Status = "completed"
		} else {
			public.Status = "failed"
			if retErr == nil {
				retErr = tss.ErrProtocol
			}
			retErr = errors.Join(retErr, keys.Recover())
		}
		retErr = errors.Join(retErr, j.Finish(w.m.SessionID, status, store.Summary{IngressBytes: public.Counters.IngressBytes, EgressBytes: public.Counters.EgressBytes, Frames: public.Counters.Frames}))
		public.Journal, e = j.Stats()
		retErr = errors.Join(retErr, e, j.Close(), keys.Close())
		for {
			public.AfterFD, e = fdCount()
			public.GoroutinesAfter = runtime.NumGoroutine()
			if e != nil || w.embedded || public.AfterFD <= beforeFD && public.GoroutinesAfter <= beforeG || closeCtx.Err() != nil {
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
				_ = conn.Close()
				retErr = errors.Join(retErr, tss.ErrResource)
			}
		}
		if processBudgetExceeded(w.embedded, public.AfterFD, beforeFD, public.GoroutinesAfter, beforeG, public.PeakRSSBytes) || public.OwnedTasksAfter != 0 || public.CloseMillis > int64(w.m.Limits.CloseMS) {
			retErr = errors.Join(retErr, tss.ErrResource)
		}
		if retErr == nil {
			summary = DKGSummary{Resources: public, Root: root, ActivationCertificate: certRaw, KeygenCount: 1, MaxSDKStepMillis: maxStep}
		} else {
			summary = DKGSummary{}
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
	pumps.Add(1)
	go func() {
		defer pumps.Done()
		for {
			select {
			case <-owned.Done():
				return
			case job := <-jobs:
				e := host.Send(owned, job.target, job.frame)
				select {
				case results <- e:
				case <-owned.Done():
					return
				}
				if e != nil {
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
	if e = boundary("before-sdk"); e != nil {
		return summary, e
	}
	stepStarted := time.Now()
	bridge, e = adapter.NewBridge(w.m, w.local, w.id, j, next)
	if e != nil {
		return summary, e
	}
	if e = checkStep(stepStarted); e != nil {
		return summary, e
	}
	keygenCount = 1
	output := bridge.Driver().Outgoing()
	var sdkOutput <-chan *protocol.Message = output
	prepared := false
	active := false
	votes := map[uint16]wire.Frame{}
	var incomingCert *dkg.ActivationCertificate
	certificateSent := false
	acceptControl := func(f wire.Frame) error {
		v, ok := w.m.Route(f.Header.SenderSlot)
		if !ok || f.Header.RecipientSlot != 0 || f.Header.NetworkID != w.m.NetworkID || f.Header.SessionID != w.m.SessionID || f.Header.ManifestHash != hash {
			return tss.ErrAuth
		}
		if e := f.Verify(v.IdentityPublic); e != nil {
			return e
		}
		if f.Header.Kind == wire.Abort {
			if f.Header.Phase != 102 || len(f.Payload) != 2 || f.Payload[0] != 0 || f.Payload[1] != 1 {
				return tss.ErrProtocol
			}
			return tss.ErrProtocol
		}
		if f.Header.Kind != wire.Data {
			return tss.ErrProtocol
		}
		if f.Header.Phase == dkg.PreparedPhase {
			if len(f.Payload) != 66 {
				return tss.ErrProtocol
			}
			if old, ok := votes[f.Header.SenderSlot]; ok {
				if old.Hash() != f.Hash() {
					return tss.ErrConflict
				}
				return nil
			}
			if len(votes) >= len(w.m.Next.Members) {
				return tss.ErrResource
			}
			votes[f.Header.SenderSlot] = f
			return nil
		}
		if f.Header.Phase == dkg.ActivationPhase {
			c, e := dkg.DecodeActivation(f.Payload)
			if e != nil {
				return e
			}
			d, e := c.Manifest.Digest()
			if e != nil || d != hash {
				return tss.ErrAuth
			}
			if incomingCert != nil {
				a, _ := incomingCert.Root.Digest()
				b, _ := c.Root.Digest()
				if a != b {
					return tss.ErrConflict
				}
			}
			incomingCert = &c
			return nil
		}
		return tss.ErrProtocol
	}
	var activation <-chan error
	activationStarted, activationApproved := false, false
	for {
		if !prepared && sdkOutput == nil {
			stepStarted = time.Now()
			cfg, p, e := bridge.Driver().Result()
			if limit := checkStep(stepStarted); limit != nil {
				return summary, limit
			}
			if e != nil && !errors.Is(e, adapter.ErrNotReady) {
				return summary, e
			}
			if e == nil {
				root, e = dkg.NewPublicRoot(w.m, w.auth, p)
				if e != nil {
					return summary, e
				}
				if e = keys.Prepare(root, w.local, cfg); e != nil {
					return summary, e
				}
				payload, e := dkg.PreparePayload(root)
				if e != nil {
					return summary, e
				}
				vote, e := wire.NewFrame(w.m, wire.Data, w.local, 0, dkg.PreparedPhase, next(), payload, w.id)
				if e != nil {
					return summary, e
				}
				if e = keys.PersistVote(w.m, root.RootID, vote); e != nil {
					return summary, e
				}
				votes[w.local] = vote
				prepared = true
				if e = boundary("prepared-vote"); e != nil {
					return summary, e
				}
				if e = enqueue([]wire.Frame{vote}); e != nil {
					return summary, e
				}
				if e = boundary("prepared-sent"); e != nil {
					return summary, e
				}
			}
		}
		if prepared && !certificateSent && len(votes) == len(w.m.Next.Members) {
			c := dkg.ActivationCertificate{Manifest: w.m, Auth: w.auth, Root: root}
			for slot := uint16(1); slot <= root.N; slot++ {
				c.Prepared = append(c.Prepared, votes[slot])
			}
			raw, e := c.Canonical()
			if e != nil {
				return summary, e
			}
			f, e := wire.NewFrame(w.m, wire.Data, w.local, 0, dkg.ActivationPhase, next(), raw, w.id)
			if e != nil {
				return summary, e
			}
			if e = enqueue([]wire.Frame{f}); e != nil {
				return summary, e
			}
			certificateSent = true
			incomingCert = &c
		}
		if prepared && !active && incomingCert != nil {
			if w.activationGate != nil && !activationStarted {
				raw, err := incomingCert.Canonical()
				if err != nil {
					return summary, err
				}
				activation = beginCommittedActivation(owned, w.activationGate, raw, &pumps)
				activationStarted = true
			}
		}
		if prepared && !active && incomingCert != nil && (w.activationGate == nil || activationApproved) {
			if e = keys.Activate(*incomingCert); e != nil {
				return summary, e
			}
			certRaw, e = incomingCert.Canonical()
			if e != nil {
				return summary, e
			}
			active = true
			if e = boundary("active"); e != nil {
				return summary, e
			}
		}
		if active && !ready && pending == 0 {
			public.GoroutinesReady = runtime.NumGoroutine()
			public.ReadyFD, e = fdCount()
			if e != nil {
				return summary, tss.ErrIO
			}
			public.ConnectionsReady, public.StreamsReady = host.NetworkCounts()
			if (!w.embedded && public.GoroutinesReady > 256) || public.ConnectionsReady > 20 || public.StreamsReady > 40 {
				return summary, tss.ErrResource
			}
			public.Status = "ready"
			if onReady != nil {
				if e = onReady(DKGSummary{Resources: public, Root: root, ActivationCertificate: certRaw, KeygenCount: 1, MaxSDKStepMillis: maxStep}); e != nil {
					return summary, tss.ErrIO
				}
			}
			ready = true
		}
		select {
		case err := <-activation:
			activation = nil
			if err != nil {
				return summary, err
			}
			activationApproved = true
		case <-ctx.Done():
			select {
			case err := <-host.Errors():
				return summary, err
			default:
			}
			if ready && errors.Is(ctx.Err(), context.Canceled) {
				return summary, nil
			}
			return summary, ctx.Err()
		case e := <-host.Errors():
			return summary, e
		case e := <-results:
			pending--
			if e != nil {
				return summary, e
			}
		case msg, ok := <-sdkOutput:
			if !ok {
				bridge.Driver().OutputClosed()
				sdkOutput = nil
				continue
			}
			stepStarted = time.Now()
			if w.testOutgoing != nil {
				if e = w.testOutgoing(msg); e != nil {
					return summary, e
				}
			}
			out, e := bridge.Outgoing(msg)
			if e != nil {
				return summary, e
			}
			if e = checkStep(stepStarted); e != nil {
				return summary, e
			}
			if e = enqueue(out); e != nil {
				return summary, e
			}
		case f := <-sub.Messages():
			if f.Header.Phase >= 100 {
				if e = acceptControl(f); e != nil {
					return summary, e
				}
				continue
			}
			stepStarted = time.Now()
			out, e := bridge.Receive(f)
			if e != nil {
				return summary, e
			}
			if e = checkStep(stepStarted); e != nil {
				return summary, e
			}
			if e = boundary("after-accept"); e != nil {
				return summary, e
			}
			if e = enqueue(out); e != nil {
				return summary, e
			}
		}
	}
}

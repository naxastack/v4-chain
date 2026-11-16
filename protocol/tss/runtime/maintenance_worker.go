package runtime

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	kyber "github.com/dydxprotocol/v4-chain/protocol/tss/maintenance/kyber"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"github.com/dydxprotocol/v4-chain/protocol/tss/session"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	transport "github.com/dydxprotocol/v4-chain/protocol/tss/transport/libp2p"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
	"net"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type MaintenanceSummary struct {
	Resources        PublicSummary
	History          maintenance.History
	State            string
	MaxSDKStepMillis int64
}
type MaintenanceWorker struct {
	embedded       bool
	activationGate ActivationGate
	home, node     string
	m              manifest.Manifest
	history        maintenance.History
	local          uint16
	id             *store.Identity
	started        atomic.Bool
	testBoundary   func(string) error
	testHost       func(*transport.Host)
}

func NewMaintenanceWorker(home, node string, m manifest.Manifest, h maintenance.History) (*MaintenanceWorker, error) {
	if m.Operation != manifest.Refresh && m.Operation != manifest.Reshare {
		return nil, tss.ErrOperationNotImplemented
	}
	if e := m.ValidateTransport(); e != nil {
		return nil, e
	}
	raw, e := json.Marshal(m)
	if e != nil {
		return nil, e
	}
	m, e = manifest.Decode(raw)
	if e != nil {
		return nil, e
	}
	raw, e = h.Canonical()
	if e != nil {
		return nil, e
	}
	if e = maintenance.Decode(raw, &h, maintenance.MaxHistoryBytes); e != nil {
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
	return &MaintenanceWorker{home: home, node: node, m: m, history: h, local: slot, id: id}, nil
}

func (w *MaintenanceWorker) Run(ctx context.Context, onReady func(MaintenanceSummary) error) (summary MaintenanceSummary, retErr error) {
	stage := "local-recovery"
	defer func() {
		if retErr != nil {
			retErr = &MaintenanceStageError{Stage: stage, Err: retErr}
		}
	}()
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
			summary = MaintenanceSummary{}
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
	old, e := w.history.Current()
	if e != nil {
		return summary, e
	}
	role := manifest.RoleMember{}
	for _, r := range w.m.Participants {
		if r.RouteSlot == w.local {
			role = r
		}
	}
	auth, e := keys.Auth(w.m.NetworkID, w.node, w.id)
	if e != nil {
		return summary, e
	}
	member, _ := w.m.Route(w.local)
	if string(auth.AuthPublic[:]) != string(member.DKGAuthPublic) {
		return summary, tss.ErrAuth
	}
	var cfg *frost.Config
	if role.OldDealer {
		_, cfg, e = keys.LoadCurrent(old.RootID, w.node)
		if e != nil {
			return summary, e
		}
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
			summary = MaintenanceSummary{}
		}
	}()
	recovered, e := j.Recover()
	if e != nil {
		return summary, e
	}
	if e = j.ReserveSession(w.m.SessionID, hash); e != nil {
		return summary, e
	}
	if e = keys.BeginEpoch(w.m, w.history, w.node); e != nil {
		return summary, e
	}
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
	var refresh *adapter.Bridge
	var reshare *kyber.Bridge
	var pumps sync.WaitGroup
	public := PublicSummary{NodeID: w.node, PeerID: w.id.PeerID(), PID: os.Getpid(), SessionID: hex.EncodeToString(w.m.SessionID[:]), ManifestHash: hex.EncodeToString(hash[:]), Listener: member.Addresses[0], Recovered: len(recovered), BeforeFD: beforeFD, GoroutinesBefore: beforeG}
	ready := false
	maxStep := int64(0)
	state := "blocked"
	history := w.history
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
		if refresh != nil {
			refresh.Driver().Stop()
		}
		if reshare != nil {
			reshare.Driver().Stop()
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
		terminal := store.Failed
		if retErr == nil && ready {
			terminal = store.Completed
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
		retErr = errors.Join(retErr, j.Finish(w.m.SessionID, terminal, store.Summary{IngressBytes: public.Counters.IngressBytes, EgressBytes: public.Counters.EgressBytes, Frames: public.Counters.Frames}))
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
			c, err := net.DialTimeout("tcp4", net.JoinHostPort(addr[2], addr[4]), 50*time.Millisecond)
			if err == nil {
				c.Close()
				retErr = errors.Join(retErr, tss.ErrResource)
			}
		}
		if processBudgetExceeded(w.embedded, public.AfterFD, beforeFD, public.GoroutinesAfter, beforeG, public.PeakRSSBytes) || public.OwnedTasksAfter != 0 || public.CloseMillis > int64(w.m.Limits.CloseMS) {
			retErr = errors.Join(retErr, tss.ErrResource)
		}
		if retErr == nil {
			summary = MaintenanceSummary{Resources: public, History: history, State: state, MaxSDKStepMillis: maxStep}
		} else {
			summary = MaintenanceSummary{}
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
	// One bounded job owns one frame, not one copy per broadcast recipient.
	// The sole sender expands its fanout sequentially, with no additional queue.
	pumps.Add(1)
	go func() {
		defer pumps.Done()
		for {
			select {
			case <-owned.Done():
				return
			case job := <-jobs:
				var err error
				for _, r := range w.m.SortedParticipants() {
					if r.RouteSlot == w.local || job.target != 0 && r.RouteSlot != job.target {
						continue
					}
					if err = host.Send(owned, r.RouteSlot, job.frame); err != nil {
						break
					}
				}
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
			select {
			case jobs <- sendJob{f.Header.RecipientSlot, f}:
				pending++
			default:
				return tss.ErrResource
			}
		}
		return nil
	}
	stage = "peer-dial"
	if e = host.DialPeers(ctx); e != nil {
		return summary, e
	}
	if w.testHost != nil {
		w.testHost(host)
	}
	if e = boundary("connected-before-protocol"); e != nil {
		return summary, e
	}
	stage = "sdk-construction"
	var sdkOutput <-chan *protocol.Message
	start := time.Now()
	if w.m.Operation == manifest.Refresh {
		refresh, e = adapter.NewRefreshBridge(w.m, w.local, w.id, j, next, cfg, old.RootID)
		if e == nil {
			sdkOutput = refresh.Driver().Outgoing()
		}
	} else {
		e = keys.WithAuthSecret(w.m.NetworkID, w.node, w.id, func(secret []byte) error {
			var err error
			reshare, err = kyber.NewBridge(w.m, old, w.local, secret, cfg, w.id, j, next)
			return err
		})
		if e == nil {
			frames, err := reshare.Start()
			if err != nil {
				return summary, err
			}
			e = enqueue(frames)
		}
	}
	cfg = nil
	if e != nil {
		return summary, e
	}
	if e = checkStep(start); e != nil {
		return summary, e
	}
	stage = "protocol-loop"
	var localConfig *frost.Config
	var candidate *maintenance.PublicContext
	localDone := false
	candidateSent := false
	prepared := false
	active := false
	sentCert := false
	votes := map[uint16]wire.Frame{}
	var cert *maintenance.Certificate
	acceptControl := func(f wire.Frame) error {
		member, ok := w.m.Route(f.Header.SenderSlot)
		if !ok || f.Header.RecipientSlot != 0 || f.Header.Kind != wire.Data || f.Header.NetworkID != w.m.NetworkID || f.Header.SessionID != w.m.SessionID || f.Header.ManifestHash != hash {
			return tss.ErrAuth
		}
		if err := f.Verify(member.IdentityPublic); err != nil {
			return err
		}
		switch f.Header.Phase {
		case maintenance.CandidatePhase:
			receiver := false
			for _, r := range w.m.Participants {
				if r.RouteSlot == f.Header.SenderSlot {
					receiver = r.NewReceiver
				}
			}
			if !receiver {
				return tss.ErrAuth
			}
			var p maintenance.PublicContext
			if err := maintenance.Decode(f.Payload, &p, 16384); err != nil {
				return err
			}
			if err := maintenance.ValidateTransition(w.m, old, p); err != nil {
				return err
			}
			if candidate != nil {
				a, _ := maintenance.Digest(*candidate)
				b, _ := maintenance.Digest(p)
				if a != b {
					return tss.ErrConflict
				}
			} else {
				candidate = &p
			}
			return nil
		case maintenance.PreparedPhase:
			if len(f.Payload) != 32 {
				return tss.ErrProtocol
			}
			if previous, ok := votes[f.Header.SenderSlot]; ok {
				if previous.Hash() != f.Hash() {
					return tss.ErrConflict
				}
				return nil
			}
			if len(votes) >= len(w.m.Participants) {
				return tss.ErrResource
			}
			votes[f.Header.SenderSlot] = f
			return nil
		case maintenance.ActivationPhase:
			var c maintenance.Certificate
			if err := maintenance.Decode(f.Payload, &c, maintenance.MaxCertificateBytes); err != nil {
				return err
			}
			if _, err := c.Canonical(); err != nil {
				return err
			}
			h, err := c.Manifest.Digest()
			if err != nil || h != hash {
				return tss.ErrAuth
			}
			if cert != nil {
				a, _ := cert.Canonical()
				b, _ := c.Canonical()
				if string(a) != string(b) {
					return tss.ErrConflict
				}
			}
			cert = &c
			return nil
		default:
			return tss.ErrProtocol
		}
	}
	var activation <-chan error
	activationStarted, activationApproved := false, false
	for {
		stage = "sdk-result"
		if !localDone && (refresh == nil || sdkOutput == nil) {
			start = time.Now()
			var p maintenance.PublicContext
			var err error
			if refresh != nil {
				var public adapter.PublicResult
				localConfig, public, err = refresh.Driver().RefreshResult()
				if err == nil {
					p = old
					p.Epoch = w.m.NextEpoch
					p.Committee = w.m.Next
					p.Required = w.m.Next.RequiredSigners
					p.Shares = public.VerificationShares
				}
			} else {
				localConfig, p, err = reshare.Driver().Result()
			}
			if e = checkStep(start); e != nil {
				return summary, e
			}
			if err != nil && !errors.Is(err, adapter.ErrNotReady) && !errors.Is(err, kyber.ErrNotReady) {
				return summary, err
			}
			if err == nil {
				localDone = true
				if role.NewReceiver {
					if e = maintenance.ValidateTransition(w.m, old, p); e != nil {
						return summary, e
					}
					if candidate != nil {
						a, _ := maintenance.Digest(*candidate)
						b, _ := maintenance.Digest(p)
						if a != b {
							return summary, tss.ErrConflict
						}
					}
					candidate = &p
				}
			}
		}
		if localDone && role.NewReceiver && !candidateSent {
			stage = "candidate-broadcast"
			raw, err := json.Marshal(candidate)
			if err != nil {
				return summary, tss.ErrProtocol
			}
			f, err := wire.NewFrame(w.m, wire.Data, w.local, 0, maintenance.CandidatePhase, next(), raw, w.id)
			if err != nil {
				return summary, err
			}
			if e = enqueue([]wire.Frame{f}); e != nil {
				return summary, e
			}
			candidateSent = true
		}
		if localDone && candidate != nil && !prepared {
			stage = "local-prepare"
			if e = keys.PrepareEpoch(old.RootID, w.m.SessionID, *candidate, localConfig); e != nil {
				return summary, e
			}
			localConfig = nil
			payload, err := maintenance.PreparePayload(w.m, old, *candidate)
			if err != nil {
				return summary, err
			}
			vote, err := wire.NewFrame(w.m, wire.Data, w.local, 0, maintenance.PreparedPhase, next(), payload, w.id)
			if err != nil {
				return summary, err
			}
			if e = keys.PersistEpochVote(old.RootID, w.m.SessionID, vote); e != nil {
				return summary, e
			}
			prepared = true
			votes[w.local] = vote
			if e = boundary("prepared-before-send"); e != nil {
				return summary, e
			}
			if e = enqueue([]wire.Frame{vote}); e != nil {
				return summary, e
			}
		}
		if prepared && !sentCert && len(votes) == len(w.m.Participants) {
			stage = "certificate-prepare"
			c := maintenance.Certificate{Manifest: w.m, Old: old, Next: *candidate}
			for slot := uint16(1); int(slot) <= len(w.m.Participants); slot++ {
				c.Prepared = append(c.Prepared, votes[slot])
			}
			raw, err := c.Canonical()
			if err != nil {
				return summary, err
			}
			f, err := wire.NewFrame(w.m, wire.Data, w.local, 0, maintenance.ActivationPhase, next(), raw, w.id)
			if err != nil {
				return summary, err
			}
			if e = enqueue([]wire.Frame{f}); e != nil {
				return summary, e
			}
			cert = &c
			sentCert = true
		}
		if prepared && cert != nil && !active {
			if w.activationGate != nil && !activationStarted {
				raw, err := cert.Canonical()
				if err != nil {
					return summary, err
				}
				activation = beginCommittedActivation(owned, w.activationGate, raw, &pumps)
				activationStarted = true
			}
		}
		if prepared && cert != nil && !active && (w.activationGate == nil || activationApproved) {
			if e = boundary("before-activate"); e != nil {
				return summary, e
			}
			if e = keys.ActivateEpoch(*cert); e != nil {
				return summary, e
			}
			history.Steps = append(history.Steps, *cert)
			state = "retired"
			if role.NewReceiver {
				state = "active"
			}
			active = true
			if e = boundary("active-before-ready"); e != nil {
				return summary, e
			}
		}
		if active && !ready && pending == 0 {
			public.Status = "ready"
			public.GoroutinesReady = runtime.NumGoroutine()
			public.ReadyFD, e = fdCount()
			if e != nil {
				return summary, e
			}
			public.ConnectionsReady, public.StreamsReady = host.NetworkCounts()
			if (!w.embedded && public.GoroutinesReady > 256) || public.ConnectionsReady > 20 || public.StreamsReady > 40 {
				return summary, tss.ErrResource
			}
			if onReady != nil {
				if e = onReady(MaintenanceSummary{Resources: public, History: history, State: state, MaxSDKStepMillis: maxStep}); e != nil {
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
			if ready && errors.Is(ctx.Err(), context.Canceled) {
				select {
				case err := <-host.Errors():
					stage = "peer-ingress"
					return summary, err
				default:
					return summary, nil
				}
			}
			return summary, ctx.Err()
		case err := <-host.Errors():
			stage = "peer-ingress"
			return summary, err
		case err := <-results:
			stage = "peer-egress"
			pending--
			if err != nil {
				return summary, err
			}
		case msg, ok := <-sdkOutput:
			stage = "refresh-outgoing"
			if !ok {
				refresh.Driver().OutputClosed()
				sdkOutput = nil
				continue
			}
			start = time.Now()
			frames, err := refresh.Outgoing(msg)
			if err != nil {
				return summary, err
			}
			if e = checkStep(start); e != nil {
				return summary, e
			}
			if e = enqueue(frames); e != nil {
				return summary, e
			}
		case f := <-sub.Messages():
			stage = "protocol-control"
			if f.Header.Phase >= 100 {
				if e = acceptControl(f); e != nil {
					return summary, e
				}
				continue
			}
			start = time.Now()
			var frames []wire.Frame
			var err error
			if refresh != nil {
				frames, err = refresh.Receive(f)
			} else {
				stage = "reshare-receive"
				frames, err = reshare.Receive(f)
			}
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

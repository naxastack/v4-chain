// Package runtime owns one embedded, cancellable protocol worker.
package runtime

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/session"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	transport "github.com/dydxprotocol/v4-chain/protocol/tss/transport/libp2p"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
)

const publicBroadcast = "naxa/public-probe/broadcast/v1"
const privateProbe = "naxa/public-probe/private/1-to-2/v1"

type PublicSummary struct {
	NodeID, PeerID, SessionID, ManifestHash, Status, Listener             string
	PID                                                                   int
	Broadcasts, PrivateMessages                                           uint32
	Counters                                                              session.Counters
	Journal                                                               store.JournalStats
	Recovered                                                             int
	BeforeFD, AfterFD, GoroutinesBefore, GoroutinesReady, GoroutinesAfter int
	ReadyFD, ConnectionsReady, StreamsReady                               int
	OwnedTasksAfter                                                       int32
	PeakRSSBytes                                                          uint64
	CloseMillis                                                           int64
}
type Worker struct {
	home, node string
	m          manifest.Manifest
	local      uint16
	id         *store.Identity
	started    atomic.Bool
	ready      chan struct{}
}
type sendJob struct {
	target uint16
	frame  wire.Frame
}

func NewWorker(home, node string, m manifest.Manifest) (*Worker, error) {
	// This constructor remains the communication probe, not the DKG driver.
	if m.Operation != manifest.Probe {
		return nil, tss.ErrOperationNotImplemented
	}
	if err := m.ValidateRuntime(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	m, err = manifest.Decode(raw)
	if err != nil {
		return nil, err
	}
	slot, ok := m.Slot(node)
	if !ok {
		return nil, tss.ErrConfig
	}
	id, err := store.LoadIdentity(home)
	if err != nil {
		return nil, err
	}
	member, _ := m.Route(slot)
	d := id.Descriptor()
	if !member.SameIdentity(d.PeerID, d.IdentityPublic[:]) {
		return nil, tss.ErrAuth
	}
	return &Worker{home: home, node: node, m: m, local: slot, id: id, ready: make(chan struct{})}, nil
}
func (w *Worker) Ready() <-chan struct{} { return w.ready }
func fdCount() (int, error)              { files, e := os.ReadDir("/proc/self/fd"); return len(files), e }
func rss() (uint64, error) {
	b, e := os.ReadFile("/proc/self/status")
	if e != nil {
		return 0, e
	}
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] == "VmHWM:" {
			n, e := strconv.ParseUint(fields[1], 10, 64)
			return n * 1024, e
		}
	}
	return 0, tss.ErrIO
}

// Run keeps servicing the completed probe until its owner cancels the lifetime.
// onReady is public progress only, not a successful final report. The tool
// coordinates shutdown only after ALL independent workers are ready. Deadline
// expiry, incomplete work or a protocol error never becomes success.
func (w *Worker) Run(ctx context.Context, onReady func(PublicSummary) error) (summary PublicSummary, retErr error) {
	if err := ctx.Err(); err != nil {
		return summary, err
	}
	if !w.started.CompareAndSwap(false, true) {
		return summary, tss.ErrReplay
	}
	beforeFD, err := fdCount()
	if err != nil {
		return summary, errors.Join(tss.ErrIO, err)
	}
	beforeG := runtime.NumGoroutine()
	j, err := store.OpenJournal(w.home, w.m.Limits)
	if err != nil {
		return summary, err
	}
	recovered, err := j.Recover()
	if err != nil {
		j.Close()
		return summary, err
	}
	hash, err := w.m.Digest()
	if err != nil {
		j.Close()
		return summary, err
	}
	if err := j.ReserveSession(w.m.SessionID, hash); err != nil {
		j.Close()
		return summary, err
	}
	owned, cancel := context.WithCancel(context.Background())
	r := session.NewRouter()
	var h *transport.Host
	var sub *session.Subscription
	var pump sync.WaitGroup
	var pending int
	var sequence atomic.Uint32
	var broadcasts, private uint32
	isReady := false
	member, _ := w.m.Route(w.local)
	provisional := PublicSummary{NodeID: w.node, PeerID: w.id.PeerID(), PID: os.Getpid(), SessionID: hex.EncodeToString(w.m.SessionID[:]), ManifestHash: hex.EncodeToString(hash[:]), Status: "active", Listener: member.Addresses[0], Recovered: len(recovered), BeforeFD: beforeFD, GoroutinesBefore: beforeG}
	results := make(chan error, 32)
	defer func() {
		started := time.Now()
		cancel()
		r.Close()
		closeCtx, stop := context.WithTimeout(context.Background(), time.Duration(w.m.Limits.CloseMS)*time.Millisecond)
		defer stop()
		if h != nil {
			retErr = errors.Join(retErr, h.Close(closeCtx))
		}
		if h != nil {
			provisional.OwnedTasksAfter = h.ActiveTasks()
			if provisional.OwnedTasksAfter != 0 {
				retErr = errors.Join(retErr, tss.ErrResource)
			}
		}
		joined := make(chan struct{})
		go func() { pump.Wait(); close(joined) }()
		select {
		case <-joined:
		case <-closeCtx.Done():
			retErr = errors.Join(retErr, tss.ErrResource, closeCtx.Err())
		}
		if sub != nil {
			provisional.Counters = sub.Snapshot()
		}
		provisional.Broadcasts, provisional.PrivateMessages = broadcasts, private
		status := store.Failed
		if retErr == nil && isReady {
			status = store.Completed
			provisional.Status = "completed"
		} else {
			provisional.Status = "failed"
			if retErr == nil {
				retErr = tss.ErrProtocol
			}
		}
		retErr = errors.Join(retErr, j.Finish(w.m.SessionID, status, store.Summary{Broadcasts: broadcasts, PrivateMessages: private, IngressBytes: provisional.Counters.IngressBytes, EgressBytes: provisional.Counters.EgressBytes, Frames: provisional.Counters.Frames}))
		stats, e := j.Stats()
		provisional.Journal = stats
		retErr = errors.Join(retErr, e, j.Close())
		for {
			provisional.AfterFD, e = fdCount()
			provisional.GoroutinesAfter = runtime.NumGoroutine()
			if e != nil || (provisional.AfterFD <= beforeFD && provisional.GoroutinesAfter <= beforeG) || closeCtx.Err() != nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		retErr = errors.Join(retErr, e)
		provisional.PeakRSSBytes, e = rss()
		retErr = errors.Join(retErr, e)
		// A closed host must not leave its listener accepting connections.
		addr := strings.Split(provisional.Listener, "/")
		if len(addr) == 5 {
			c, e := net.DialTimeout("tcp4", net.JoinHostPort(addr[2], addr[4]), 50*time.Millisecond)
			if e == nil {
				c.Close()
				retErr = errors.Join(retErr, tss.ErrResource)
			}
		}
		provisional.CloseMillis = time.Since(started).Milliseconds()
		if provisional.AfterFD > beforeFD || provisional.GoroutinesAfter > beforeG || provisional.PeakRSSBytes > 256<<20 || provisional.GoroutinesReady > 256 || provisional.CloseMillis > int64(w.m.Limits.CloseMS) {
			retErr = errors.Join(retErr, tss.ErrResource)
		}
		if retErr != nil {
			summary = PublicSummary{}
		} else {
			summary = provisional
		}
	}()
	sub, err = r.Subscribe(w.m, w.local)
	if err != nil {
		return summary, err
	}
	h, err = transport.NewHost(owned, w.id, w.m, w.local, r, sub)
	if err != nil {
		return summary, err
	}
	jobs := make(chan sendJob, 32)
	pump.Add(1)
	go func() {
		defer pump.Done()
		for {
			select {
			case <-owned.Done():
				return
			case job := <-jobs:
				err := h.Send(owned, job.target, job.frame)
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
	if err := h.DialPeers(ctx); err != nil {
		return summary, err
	}
	next := func() uint32 { return sequence.Add(1) }
	b, err := session.NewBroadcast(w.m, w.local, w.id, j, next)
	if err != nil {
		return summary, err
	}
	enqueue := func(target uint16, f wire.Frame) error {
		select {
		case jobs <- sendJob{target, f}:
			pending++
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-owned.Done():
			return owned.Err()
		}
	}
	all := func(f wire.Frame) error {
		for _, role := range w.m.SortedParticipants() {
			if role.RouteSlot != w.local {
				if err := enqueue(role.RouteSlot, f); err != nil {
					return err
				}
			}
		}
		return nil
	}
	var certificate func(wire.Frame) error
	certificate = func(f wire.Frame) error {
		statement, fresh, err := b.OnCertificate(f)
		if err != nil {
			return err
		}
		if !fresh {
			return nil
		}
		if statement.Header.SenderSlot != 1 || statement.Header.Phase != 1 || statement.Header.Sequence != 1 || string(statement.Payload) != publicBroadcast {
			return tss.ErrProtocol
		}
		broadcasts++
		if broadcasts > 1 {
			return tss.ErrProtocol
		}
		forward, err := wire.NewFrame(w.m, wire.Certificate, w.local, 0, f.Header.Phase, next(), f.Payload, w.id)
		if err != nil {
			return err
		}
		return all(forward)
	}
	onStatement := func(f wire.Frame) error {
		if f.Header.SenderSlot != 1 || f.Header.Phase != 1 || f.Header.Sequence != 1 || string(f.Payload) != publicBroadcast {
			return tss.ErrProtocol
		}
		echo, err := b.OnStatement(f)
		if err != nil {
			return err
		}
		if err := all(echo); err != nil {
			return err
		}
		cert, err := b.OnEcho(echo)
		if err != nil {
			return err
		}
		if cert != nil {
			return certificate(*cert)
		}
		return nil
	}
	if w.local == 1 {
		statement, err := wire.NewFrame(w.m, wire.Data, w.local, 0, 1, next(), []byte(publicBroadcast), w.id)
		if err != nil {
			return summary, err
		}
		if err := all(statement); err != nil {
			return summary, err
		}
		if err := onStatement(statement); err != nil {
			return summary, err
		}
		privateFrame, err := wire.NewFrame(w.m, wire.Data, w.local, 2, 1, next(), []byte(privateProbe), w.id)
		if err != nil {
			return summary, err
		}
		if err := enqueue(2, privateFrame); err != nil {
			return summary, err
		}
	}
	for {
		wantPrivate := uint32(0)
		if w.local == 2 {
			wantPrivate = 1
		}
		if !isReady && broadcasts == 1 && private == wantPrivate && pending == 0 {
			provisional.Status = "ready"
			provisional.Broadcasts, provisional.PrivateMessages = broadcasts, private
			provisional.Counters = sub.Snapshot()
			provisional.GoroutinesReady = runtime.NumGoroutine()
			provisional.ReadyFD, err = fdCount()
			if err != nil {
				return summary, errors.Join(tss.ErrIO, err)
			}
			provisional.ConnectionsReady, provisional.StreamsReady = h.NetworkCounts()
			if provisional.ConnectionsReady > 20 || provisional.StreamsReady > 40 {
				return summary, tss.ErrResource
			}
			if provisional.GoroutinesReady > 256 {
				return summary, tss.ErrResource
			}
			if onReady != nil {
				if err := onReady(provisional); err != nil {
					return summary, errors.Join(tss.ErrIO, err)
				}
			}
			isReady = true
			close(w.ready)
		}
		select {
		case <-ctx.Done():
			select {
			case err := <-h.Errors():
				return summary, err
			default:
			}
			if isReady && errors.Is(ctx.Err(), context.Canceled) {
				return summary, nil
			}
			return summary, ctx.Err()
		case err := <-h.Errors():
			return summary, err
		case err := <-results:
			pending--
			if err != nil {
				return summary, err
			}
		case f := <-sub.Messages():
			switch f.Header.Kind {
			case wire.Data:
				if f.Header.RecipientSlot == 0 {
					if err := onStatement(f); err != nil {
						return summary, err
					}
				} else {
					if w.local != 2 || f.Header.SenderSlot != 1 || f.Header.Phase != 1 || f.Header.Sequence != 3 || string(f.Payload) != privateProbe {
						return summary, tss.ErrProtocol
					}
					private++
					if private > 1 {
						return summary, tss.ErrProtocol
					}
				}
			case wire.Echo:
				cert, err := b.OnEcho(f)
				if err != nil {
					return summary, err
				}
				if cert != nil {
					if err := certificate(*cert); err != nil {
						return summary, err
					}
				}
			case wire.Certificate:
				if err := certificate(f); err != nil {
					return summary, err
				}
			case wire.Abort:
				return summary, tss.ErrProtocol
			default:
				return summary, fmt.Errorf("%w: unexpected frame", tss.ErrProtocol)
			}
		}
	}
}

package consensus

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	p2pmock "github.com/cometbft/cometbft/p2p/mock"
	sm "github.com/cometbft/cometbft/state"
	"github.com/cometbft/cometbft/types"
	"github.com/stretchr/testify/require"
)

func naxaShutdownReactor(t *testing.T) *Reactor {
	t.Helper()
	css, cleanup := randConsensusNet(t, 1, "naxa_shutdown", newMockTickerFunc(true), newKVStore)
	t.Cleanup(cleanup)
	r := NewReactor(css[0], true)
	r.SetEventBus(css[0].eventBus)
	require.NoError(t, r.Start())
	t.Cleanup(func() {
		if r.IsRunning() {
			_ = r.Stop()
		}
	})
	return r
}

func TestNaxaReactorStopJoinsInFlightWorker(t *testing.T) {
	r := naxaShutdownReactor(t)
	entered, release := make(chan struct{}), make(chan struct{})
	require.True(t, r.startRoutine(func() { close(entered); <-release }))
	<-entered
	done := make(chan error, 1)
	go func() { done <- r.Stop() }()
	select {
	case err := <-done:
		close(release)
		t.Fatalf("stop returned before worker released: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("stop failed to join released worker")
	}
	require.False(t, r.startRoutine(func() { t.Error("worker admitted after stop") }))
	require.Error(t, r.Stop())
}

func TestNaxaReactorStopCancelsLongWait(t *testing.T) {
	r := naxaShutdownReactor(t)
	entered, left := make(chan struct{}), make(chan bool, 1)
	require.True(t, r.startRoutine(func() { close(entered); left <- r.waitPeer(nil, time.Hour) }))
	<-entered
	done := make(chan error, 1)
	go func() { done <- r.Stop() }()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("long peer wait ignored shutdown")
	}
	require.False(t, <-left)
}

func TestNaxaReactorConcurrentStartStop(t *testing.T) {
	r := naxaShutdownReactor(t)
	var callers sync.WaitGroup
	var active atomic.Int64
	for i := 0; i < 100; i++ {
		callers.Add(1)
		go func() {
			defer callers.Done()
			r.startRoutine(func() { active.Add(1); defer active.Add(-1); <-r.routinesStop })
		}()
	}
	require.NoError(t, r.Stop())
	callers.Wait()
	require.Zero(t, active.Load())
	require.False(t, r.startRoutine(func() { t.Error("late worker admitted") }))
}

type naxaGatedCommitStore struct {
	sm.BlockStore
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (*naxaGatedCommitStore) Height() int64 { return 2 }
func (*naxaGatedCommitStore) Base() int64   { return 1 }
func (s *naxaGatedCommitStore) LoadSeenCommit(int64) *types.Commit {
	s.once.Do(func() { close(s.entered) })
	<-s.release
	return nil
}

// Hit the exact LoadCommit -> LoadSeenCommit path from the observed panic.
func TestNaxaReactorStopJoinsCommitRead(t *testing.T) {
	r := naxaShutdownReactor(t)
	g := &naxaGatedCommitStore{entered: make(chan struct{}), release: make(chan struct{})}
	r.conS.mtx.Lock()
	g.BlockStore = r.conS.blockStore
	r.conS.blockStore = g
	r.conS.mtx.Unlock()
	var release sync.Once
	defer release.Do(func() { close(g.release) })
	peer := p2pmock.NewPeer(nil)
	defer peer.Stop()
	ps := NewPeerState(peer)
	ps.PRS.Height, ps.PRS.Round, ps.PRS.CatchupCommitRound = 2, 0, 0
	require.True(t, r.startRoutine(func() { r.queryMaj23Routine(peer, ps) }))
	select {
	case <-g.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("commit read path not reached")
	}
	done := make(chan error, 1)
	go func() { done <- r.Stop() }()
	select {
	case err := <-done:
		t.Fatalf("block store could close during commit read: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	release.Do(func() { close(g.release) })
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("commit read did not join after release")
	}
}

func TestNaxaReactorNeverStartedStop(t *testing.T) {
	css, cleanup := randConsensusNet(t, 1, "naxa_never_started", newMockTickerFunc(true), newKVStore)
	t.Cleanup(cleanup)
	r := NewReactor(css[0], true)
	r.SetEventBus(css[0].eventBus)
	t.Cleanup(func() {
		if r.IsRunning() {
			_ = r.Stop()
		}
	})
	require.Error(t, r.Stop())
	require.False(t, r.startRoutine(func() { t.Error("worker admitted before start") }))
	require.NoError(t, r.Start())
	require.NoError(t, r.Stop())
}

func TestNaxaReactorStartFailureClosesWorkers(t *testing.T) {
	css, cleanup := randConsensusNet(t, 1, "naxa_start_failure", newMockTickerFunc(true), newKVStore)
	t.Cleanup(cleanup)
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, []byte("not a directory"), 0600))
	configCopy := *css[0].config
	configCopy.SetWalFile(filepath.Join(blocker, "wal"))
	css[0].config = &configCopy
	r := NewReactor(css[0], false)
	r.SetEventBus(css[0].eventBus)
	t.Cleanup(func() {
		if r.IsRunning() {
			_ = r.Stop()
		}
	})
	require.Error(t, r.Start())
	select {
	case <-r.routinesStop:
	default:
		t.Fatal("failed startup did not cancel owned workers")
	}
	done := make(chan struct{})
	go func() { r.routinesWG.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("failed startup left workers alive")
	}
	require.False(t, r.startRoutine(func() { t.Error("failed reactor admitted a worker") }))
}

func TestNaxaPeerDisconnectCancelsWait(t *testing.T) {
	r := naxaShutdownReactor(t)
	peer := p2pmock.NewPeer(nil)
	done := make(chan bool, 1)
	require.True(t, r.startRoutine(func() { done <- r.waitPeer(peer, time.Hour) }))
	require.NoError(t, peer.Stop())
	select {
	case result := <-done:
		require.False(t, result)
	case <-time.After(3 * time.Second):
		t.Fatal("peer disconnect did not cancel wait")
	}
}

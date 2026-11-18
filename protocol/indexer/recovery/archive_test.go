package recovery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/cosmos/gogoproto/proto"
	manager "github.com/dydxprotocol/v4-chain/protocol/indexer/indexer_manager"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func record(t *testing.T, h int64) Record {
	t.Helper()
	b, e := proto.Marshal(&manager.IndexerTendermintBlock{Height: uint32(h), Time: time.Unix(h, 0).UTC()})
	require.NoError(t, e)
	hash := sha256.Sum256([]byte{byte(h)})
	return NewRecord("test-chain", h, hex.EncodeToString(hash[:]), b)
}
func TestArchiveOnlyCommittedOrderedAndDurable(t *testing.T) {
	dir := t.TempDir()
	a, e := Open(dir, "test-chain", 1<<20)
	require.NoError(t, e)
	zero, one, two := record(t, 0), record(t, 1), record(t, 2)
	for _, r := range []Record{zero, one, two} {
		require.NoError(t, a.Stage(r))
	}
	_, e = a.Read(1)
	require.ErrorIs(t, e, ErrMissing)
	require.NoError(t, a.Confirm(0, zero.BlockHash))
	require.NoError(t, a.Confirm(2, two.BlockHash))
	var sent []int64
	e = a.Pump(context.Background(), nil, func(_ context.Context, r Record) error { sent = append(sent, r.Height); return nil }, 128)
	require.ErrorIs(t, e, ErrMissing)
	require.Equal(t, []int64{0}, sent)
	require.NoError(t, a.Confirm(1, one.BlockHash))
	require.NoError(t, a.Close())
	a, e = Open(dir, "test-chain", 1<<20)
	require.NoError(t, e)
	require.EqualValues(t, 1, a.Next())
	e = a.Pump(context.Background(), nil, func(_ context.Context, r Record) error { sent = append(sent, r.Height); return nil }, 2)
	require.NoError(t, e)
	require.Equal(t, []int64{0, 1, 2}, sent)
	require.EqualValues(t, 3, a.Next())
}
func TestArchiveAckCrashDuplicatesButNeverSkips(t *testing.T) {
	dir := t.TempDir()
	a, e := Open(dir, "test-chain", 1<<20)
	require.NoError(t, e)
	r := record(t, 0)
	require.NoError(t, a.Stage(r))
	require.NoError(t, a.Confirm(0, r.BlockHash))
	failed := errors.New("Kafka exhausted retries")
	require.ErrorIs(t, a.Pump(context.Background(), nil, func(context.Context, Record) error { return failed }, 1), failed)
	require.Zero(t, a.Next())
	// Kafka accepted, process crashed before MarkSent: re-open must replay.
	require.NoError(t, a.Close())
	a, e = Open(dir, "test-chain", 1<<20)
	require.NoError(t, e)
	require.NoError(t, a.Pump(context.Background(), nil, func(context.Context, Record) error { return nil }, 1))
	require.EqualValues(t, 1, a.Next())
	require.Error(t, a.MarkSent(2, r.Digest))
}
func TestArchiveConflictsCapacityAndCorruption(t *testing.T) {
	dir := t.TempDir()
	a, e := Open(dir, "test-chain", 1<<20)
	require.NoError(t, e)
	r := record(t, 0)
	require.NoError(t, a.Stage(r))
	require.NoError(t, a.Stage(r))
	other := r
	other.BlockHash = "cd" + r.BlockHash[2:]
	require.ErrorIs(t, a.Stage(other), ErrConflict)
	require.ErrorIs(t, a.Confirm(0, other.BlockHash), ErrConflict)
	require.NoError(t, a.Confirm(0, r.BlockHash))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "0000000000.block"), []byte("corrupt"), 0600))
	_, e = a.Read(0)
	require.Error(t, e)
	small, e := Open(t.TempDir(), "test-chain", 8)
	require.NoError(t, e)
	require.ErrorIs(t, small.Stage(record(t, 0)), ErrCapacity)
	wrong, e := Open(t.TempDir(), "other-chain", 1<<20)
	require.NoError(t, e)
	require.Error(t, wrong.Stage(record(t, 0)))
}

type fakeHistory struct{ records map[int64]Record }

func (h fakeHistory) Read(_ context.Context, height int64) (Record, error) {
	r, ok := h.records[height]
	if !ok {
		return Record{}, ErrMissing
	}
	return r, nil
}
func TestArchiveRebuildWhenLocalAndKafkaMissing(t *testing.T) {
	a, e := Open(t.TempDir(), "test-chain", 1<<20)
	require.NoError(t, e)
	h := fakeHistory{map[int64]Record{0: record(t, 0), 1: record(t, 1)}}
	var got []int64
	require.NoError(t, a.Pump(context.Background(), h, func(_ context.Context, r Record) error { got = append(got, r.Height); return nil }, 2))
	require.Equal(t, []int64{0, 1}, got)
	r, e := a.Read(1)
	require.NoError(t, e)
	require.Equal(t, h.records[1].Payload, r.Payload)
	e = a.Pump(context.Background(), h, func(context.Context, Record) error { t.Fatal("missing history must not send"); return nil }, 1)
	require.ErrorIs(t, e, ErrMissing)
	require.EqualValues(t, 2, a.Next())
}
func TestArchiveCancellationAndInvalidPayload(t *testing.T) {
	a, e := Open(t.TempDir(), "test-chain", 1<<20)
	require.NoError(t, e)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, a.Pump(ctx, nil, func(context.Context, Record) error { t.Fatal("canceled"); return nil }, 1), context.Canceled)
	r := record(t, 0)
	r.Payload = []byte("invalid")
	require.Error(t, a.Stage(r))
	r = record(t, 0)
	r.Height = 3
	require.Error(t, a.Stage(r))
	r = record(t, 0)
	r.Payload = make([]byte, MaxPayload+1)
	require.Error(t, a.Stage(r))
}

func TestCanonicalHistoryReplacesOnlyAnUncommittedCandidate(t *testing.T) {
	a, e := Open(t.TempDir(), "test-chain", 1<<20)
	require.NoError(t, e)
	defer a.Close()
	candidate := record(t, 0)
	candidate.BlockHash = "cd" + candidate.BlockHash[2:]
	require.NoError(t, a.Stage(candidate))
	canonical := record(t, 0)
	require.NoError(t, a.Pump(context.Background(), fakeHistory{map[int64]Record{0: canonical}}, func(_ context.Context, r Record) error { require.Equal(t, canonical, r); return nil }, 1))
	got, e := a.Read(0)
	require.NoError(t, e)
	require.Equal(t, canonical, got)
}

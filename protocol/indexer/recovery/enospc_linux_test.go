//go:build linux

package recovery

import (
	"github.com/cosmos/gogoproto/proto"
	manager "github.com/dydxprotocol/v4-chain/protocol/indexer/indexer_manager"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestArchiveRealENOSPCLeavesNoAcknowledgedBlock(t *testing.T) {
	root := os.Getenv("NAXA_T02_ENOSPC_ROOT")
	if root == "" {
		t.Skip("explicit isolated quota volume required")
	}
	var fs syscall.Statfs_t
	require.NoError(t, syscall.Statfs(root, &fs))
	require.EqualValues(t, 0x01021994, fs.Type, "only a dedicated tmpfs is permitted")
	require.LessOrEqual(t, fs.Blocks*uint64(fs.Bsize), uint64(128<<20), "never fill root or a large shared filesystem")
	dir, e := os.MkdirTemp(root, "d8-t02-archive-")
	require.NoError(t, e)
	defer os.RemoveAll(dir)
	a, e := Open(filepath.Join(dir, "archive"), "test-chain", 8<<20)
	require.NoError(t, e)
	defer a.Close()
	data, e := proto.Marshal(&manager.IndexerTendermintBlock{Height: 0, Time: time.Unix(1, 0), Events: []*manager.IndexerTendermintEvent{{Subtype: "quota-fixture", DataBytes: make([]byte, 1<<20)}}})
	require.NoError(t, e)
	r := NewRecord("test-chain", 0, record(t, 0).BlockHash, data)
	filler, e := os.Create(filepath.Join(dir, "filler"))
	require.NoError(t, e)
	defer filler.Close()
	require.NoError(t, syscall.Statfs(root, &fs))
	available := int64(fs.Bavail) * fs.Bsize
	require.Greater(t, available, int64(8<<20))
	require.NoError(t, syscall.Fallocate(int(filler.Fd()), 0, 0, available-4096))
	e = a.Stage(r)
	require.ErrorIs(t, e, syscall.ENOSPC)
	require.Zero(t, a.Next())
	_, e = a.Read(0)
	require.ErrorIs(t, e, ErrMissing)
	require.NoError(t, filler.Close())
	require.NoError(t, os.Remove(filler.Name()))
	require.NoError(t, a.Stage(r))
	require.NoError(t, a.Confirm(0, r.BlockHash))
}

package tss

import (
	"bytes"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"path/filepath"
	"testing"
)

func TestDiscoveryPersistsBeforeAdvancingAndDetectsConflict(t *testing.T) {
	home := filepath.Join(t.TempDir(), "discovery")
	if _, e := store.InitIdentity(home); e != nil {
		t.Fatal(e)
	}
	d, e := OpenDiscovery(home)
	if e != nil {
		t.Fatal(e)
	}
	task := types.TSSCeremony{TaskId: bytes.Repeat([]byte{1}, 32), Sequence: 1}
	if e = d.Append(task); e != nil {
		t.Fatal(e)
	}
	if d.Cursor() != 1 {
		t.Fatal("cursor not advanced")
	}
	if e = d.Close(); e != nil {
		t.Fatal(e)
	}
	d, e = OpenDiscovery(home)
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	if d.Cursor() != 1 {
		t.Fatal("lost discovered task")
	}
	task.TaskId[0] = 2
	if d.Append(task) == nil {
		t.Fatal("sequence rebound")
	}
	task.Sequence = 3
	if d.Append(task) == nil {
		t.Fatal("discovery gap accepted")
	}
}

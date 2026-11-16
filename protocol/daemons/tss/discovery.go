package tss

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"os"
	"path/filepath"
	"sync"
)

// Discovery stores immutable PUBLIC discovery snapshots. They are not current
// authorization: every unfinished task must be queried again at committed state.
// The journal supplies exclusive ownership; use a separate scheduler home.
type Discovery struct {
	mu     sync.Mutex
	home   string
	owner  *store.Journal
	cursor uint64
	size   uint64
	closed bool
}

func discoveryFile(home string, seq uint64) string {
	return filepath.Join(home, fmt.Sprintf("task-%020d.public", seq))
}
func OpenDiscovery(home string) (*Discovery, error) {
	owner, e := store.OpenJournal(home, manifest.DefaultLimits())
	if e != nil {
		return nil, e
	}
	d := &Discovery{home: home, owner: owner}
	for seq := uint64(1); seq <= 4096; seq++ {
		raw, e := store.ReadPublic(discoveryFile(home, seq), 256<<10)
		if errors.Is(e, os.ErrNotExist) {
			break
		}
		if e != nil {
			owner.Close()
			return nil, e
		}
		var task types.TSSCeremony
		if task.Unmarshal(raw) != nil || task.Sequence != seq || len(task.TaskId) != 32 {
			owner.Close()
			return nil, errors.New("corrupt TSS discovery record")
		}
		d.cursor = seq
		d.size += uint64(len(raw))
		if d.size > 64<<20 {
			owner.Close()
			return nil, errors.New("TSS discovery capacity exceeded")
		}
	}
	return d, nil
}
func (d *Discovery) Cursor() uint64 { d.mu.Lock(); defer d.mu.Unlock(); return d.cursor }
func (d *Discovery) Append(task types.TSSCeremony) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || len(task.TaskId) != 32 || task.Sequence == 0 || task.Sequence > 4096 {
		return errors.New("invalid TSS discovery request")
	}
	raw, e := task.Marshal()
	if e != nil {
		return e
	}
	if len(raw) > 256<<10 {
		return errors.New("TSS discovery record too large")
	}
	if task.Sequence <= d.cursor {
		old, e := store.ReadPublic(discoveryFile(d.home, task.Sequence), 256<<10)
		if e != nil {
			return e
		}
		var previous types.TSSCeremony
		if previous.Unmarshal(old) != nil || !bytes.Equal(previous.TaskId, task.TaskId) {
			return errors.New("TSS discovery sequence conflict")
		}
		return nil // Later status is queried live, not overwritten in discovery history.
	}
	if task.Sequence != d.cursor+1 || d.size+uint64(len(raw)) > 64<<20 {
		return errors.New("TSS discovery gap or capacity exceeded")
	}
	if e = store.WritePublicExclusive(discoveryFile(d.home, task.Sequence), raw); e != nil {
		return e
	}
	d.cursor = task.Sequence
	d.size += uint64(len(raw))
	return nil
}
func (d *Discovery) Tasks() ([]types.TSSCeremony, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil, errors.New("TSS discovery closed")
	}
	out := make([]types.TSSCeremony, 0, d.cursor)
	for seq := uint64(1); seq <= d.cursor; seq++ {
		raw, e := store.ReadPublic(discoveryFile(d.home, seq), 256<<10)
		if e != nil {
			return nil, e
		}
		var t types.TSSCeremony
		if e = t.Unmarshal(raw); e != nil {
			return nil, e
		}
		out = append(out, t)
	}
	return out, nil
}
func (d *Discovery) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil
	}
	d.closed = true
	return d.owner.Close()
}

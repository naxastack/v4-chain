// Package recovery retains committed Indexer blocks independently of Kafka.
package recovery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/cosmos/gogoproto/proto"
	manager "github.com/dydxprotocol/v4-chain/protocol/indexer/indexer_manager"
)

var ErrClosed = errors.New("indexer archive closed")
var ErrMissing = errors.New("indexer block unavailable")
var ErrConflict = errors.New("indexer block conflicts")
var ErrCapacity = errors.New("indexer archive capacity exceeded")

const MaxPayload = (4 << 20) - 4096
const MaxRecords = 16384

type Record struct {
	Chain     string `json:"chain"`
	Height    int64  `json:"height"`
	BlockHash string `json:"blockHash"`
	Payload   []byte `json:"payload"`
	Digest    string `json:"digest"`
}

func NewRecord(chain string, height int64, hash string, payload []byte) Record {
	d := sha256.Sum256(payload)
	return Record{Chain: chain, Height: height, BlockHash: strings.ToLower(hash), Payload: append([]byte(nil), payload...), Digest: hex.EncodeToString(d[:])}
}
func (r Record) Validate() error {
	if r.Chain == "" || len(r.Chain) > 128 || r.Height < 0 || r.Height > int64(^uint32(0)) || len(r.Payload) == 0 || len(r.Payload) > MaxPayload {
		return fmt.Errorf("invalid indexer record limits")
	}
	hash, e := hex.DecodeString(r.BlockHash)
	if e != nil || len(hash) != 32 {
		return fmt.Errorf("invalid block hash")
	}
	d := sha256.Sum256(r.Payload)
	if r.Digest != hex.EncodeToString(d[:]) {
		return ErrConflict
	}
	var block manager.IndexerTendermintBlock
	if e := proto.Unmarshal(r.Payload, &block); e != nil || int64(block.Height) != r.Height {
		return fmt.Errorf("invalid indexer block payload")
	}
	return nil
}

type manifest struct {
	Chain    string `json:"chain"`
	LastSent int64  `json:"lastSent"`
}
type Archive struct {
	mu             sync.Mutex
	path, chain    string
	maxBytes, used int64
	count          int
	state          manifest
	lock           *os.File
}

func Open(path, chain string, maxBytes int64) (*Archive, error) {
	if chain == "" || maxBytes <= 0 {
		return nil, fmt.Errorf("invalid archive configuration")
	}
	if e := os.MkdirAll(path, 0700); e != nil {
		return nil, e
	}
	info, e := os.Lstat(path)
	if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("invalid archive directory")
	}
	lock, e := lockArchive(filepath.Join(path, "lock"))
	if e != nil {
		return nil, e
	}
	a := &Archive{path: path, chain: chain, maxBytes: maxBytes, state: manifest{chain, -1}, lock: lock}
	success := false
	defer func() {
		if !success {
			lock.Close()
		}
	}()
	if b, e := os.ReadFile(filepath.Join(path, "manifest.json")); e == nil {
		if e = json.Unmarshal(b, &a.state); e != nil {
			return nil, e
		}
		if a.state.Chain != chain || a.state.LastSent < -1 {
			return nil, ErrConflict
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return nil, e
	}
	dir, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer dir.Close()
	for {
		entries, e := dir.ReadDir(128)
		for _, ent := range entries {
			if strings.HasPrefix(ent.Name(), ".pending-") {
				if !ent.Type().IsRegular() {
					return nil, ErrConflict
				}
				if e := os.Remove(filepath.Join(path, ent.Name())); e != nil {
					return nil, e
				}
				continue
			}
			if strings.HasSuffix(ent.Name(), ".block") || strings.HasSuffix(ent.Name(), ".stage") {
				info, err := ent.Info()
				if err != nil {
					return nil, err
				}
				if !info.Mode().IsRegular() {
					return nil, ErrConflict
				}
				a.used += info.Size()
				a.count++
				if a.used > maxBytes || a.count > MaxRecords {
					return nil, ErrCapacity
				}
			}
		}
		if errors.Is(e, io.EOF) {
			break
		}
		if e != nil {
			return nil, e
		}
	}
	if _, e := os.Stat(filepath.Join(path, "manifest.json")); errors.Is(e, os.ErrNotExist) {
		body, e := json.Marshal(a.state)
		if e != nil {
			return nil, e
		}
		if e = atomicWrite(path, filepath.Join(path, "manifest.json"), body); e != nil {
			return nil, e
		}
	}
	success = true
	return a, nil
}
func (a *Archive) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.lock == nil {
		return nil
	}
	e := a.lock.Close()
	a.lock = nil
	return e
}
func (a *Archive) file(height int64, ext string) string {
	return filepath.Join(a.path, fmt.Sprintf("%010d.%s", height, ext))
}
func (a *Archive) read(path string) (Record, error) {
	entry, e := os.Lstat(path)
	if errors.Is(e, os.ErrNotExist) {
		return Record{}, ErrMissing
	}
	if e != nil {
		return Record{}, e
	}
	if !entry.Mode().IsRegular() {
		return Record{}, ErrConflict
	}
	f, e := os.Open(path)
	if errors.Is(e, os.ErrNotExist) {
		return Record{}, ErrMissing
	}
	if e != nil {
		return Record{}, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return Record{}, e
	}
	if !info.Mode().IsRegular() || info.Size() > MaxPayload*2 {
		return Record{}, ErrCapacity
	}
	b, e := io.ReadAll(io.LimitReader(f, MaxPayload*2+1))
	if e != nil {
		return Record{}, e
	}
	var r Record
	if e = json.Unmarshal(b, &r); e != nil {
		return r, e
	}
	if e = r.Validate(); e != nil {
		return r, e
	}
	if r.Chain != a.chain {
		return r, ErrConflict
	}
	return r, nil
}
func atomicWrite(dir, path string, b []byte) error {
	f, e := os.CreateTemp(dir, ".pending-")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(b)
	}
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	if e = os.Rename(name, path); e != nil {
		return e
	}
	d, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func (a *Archive) Stage(r Record) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.lock == nil {
		return ErrClosed
	}
	if e := r.Validate(); e != nil {
		return e
	}
	if r.Chain != a.chain {
		return ErrConflict
	}
	for _, ext := range []string{"block", "stage"} {
		existing, e := a.read(a.file(r.Height, ext))
		if e == nil {
			if existing.Digest == r.Digest && existing.BlockHash == r.BlockHash {
				return nil
			}
			return ErrConflict
		}
		if !errors.Is(e, ErrMissing) {
			return e
		}
	}
	b, e := json.Marshal(r)
	if e != nil {
		return e
	}
	if int64(len(b))+a.used > a.maxBytes || a.count >= MaxRecords {
		return ErrCapacity
	}
	if e = atomicWrite(a.path, a.file(r.Height, "stage"), b); e != nil {
		return e
	}
	a.used += int64(len(b))
	a.count++
	return nil
}
func (a *Archive) Confirm(height int64, hash string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.lock == nil {
		return ErrClosed
	}
	if r, e := a.read(a.file(height, "block")); e == nil {
		if r.BlockHash != strings.ToLower(hash) {
			return ErrConflict
		}
		return nil
	} else if !errors.Is(e, ErrMissing) {
		return e
	}
	r, e := a.read(a.file(height, "stage"))
	if e != nil {
		return e
	}
	if r.BlockHash != strings.ToLower(hash) {
		return ErrConflict
	}
	if e = os.Rename(a.file(height, "stage"), a.file(height, "block")); e != nil {
		return e
	}
	d, e := os.Open(a.path)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func (a *Archive) Read(height int64) (Record, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.lock == nil {
		return Record{}, ErrClosed
	}
	if height < 0 {
		return Record{}, ErrMissing
	}
	r, e := a.read(a.file(height, "block"))
	if e == nil && r.Height != height {
		return Record{}, ErrConflict
	}
	return r, e
}
func (a *Archive) Next() int64 { a.mu.Lock(); defer a.mu.Unlock(); return a.state.LastSent + 1 }
func (a *Archive) MarkSent(height int64, digest string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.lock == nil {
		return ErrClosed
	}
	if height != a.state.LastSent+1 {
		return ErrConflict
	}
	r, e := a.read(a.file(height, "block"))
	if e != nil {
		return e
	}
	if r.Digest != digest {
		return ErrConflict
	}
	state := manifest{a.chain, height}
	b, e := json.Marshal(state)
	if e != nil {
		return e
	}
	if e = atomicWrite(a.path, filepath.Join(a.path, "manifest.json"), b); e != nil {
		return e
	}
	a.state = state
	return nil
}

type History interface {
	Read(context.Context, int64) (Record, error)
}
type SendFunc func(context.Context, Record) error

// Pump never holds the archive mutex across network calls. One runtime owns the
// ordered pump; a filesystem lock prevents two processes owning the same outbox.
func (a *Archive) Pump(ctx context.Context, history History, send SendFunc, limit int) error {
	if limit < 1 || limit > 128 {
		return fmt.Errorf("invalid pump batch")
	}
	for i := 0; i < limit; i++ {
		if e := ctx.Err(); e != nil {
			return e
		}
		height := a.Next()
		r, e := a.Read(height)
		if errors.Is(e, ErrMissing) && history != nil {
			r, e = history.Read(ctx, height)
			if e == nil && (r.Chain != a.chain || r.Height != height) {
				return ErrConflict
			}
			if e == nil {
				e = a.restoreCanonical(r)
			}
		}
		if e != nil {
			return e
		}
		if e = send(ctx, r); e != nil {
			return e
		}
		if e = a.MarkSent(height, r.Digest); e != nil {
			return e
		}
	}
	return nil
}

// restoreCanonical is only used after History has verified the application's
// committed height and canonical block hash. A speculative candidate may be
// replaced; an existing committed record is never silently overwritten.
func (a *Archive) restoreCanonical(r Record) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.lock == nil {
		return ErrClosed
	}
	if e := r.Validate(); e != nil {
		return e
	}
	if r.Chain != a.chain {
		return ErrConflict
	}
	if existing, e := a.read(a.file(r.Height, "block")); e == nil {
		if existing.Digest != r.Digest || existing.BlockHash != r.BlockHash {
			return ErrConflict
		}
		return nil
	} else if !errors.Is(e, ErrMissing) {
		return e
	}
	oldSize := int64(0)
	exists := false
	if info, e := os.Lstat(a.file(r.Height, "stage")); e == nil {
		if !info.Mode().IsRegular() {
			return ErrConflict
		}
		oldSize = info.Size()
		exists = true
	} else if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	body, e := json.Marshal(r)
	if e != nil {
		return e
	}
	delta := int64(len(body)) - oldSize
	if a.used+delta > a.maxBytes || (!exists && a.count >= MaxRecords) {
		return ErrCapacity
	}
	if e = atomicWrite(a.path, a.file(r.Height, "stage"), body); e != nil {
		return e
	}
	a.used += delta
	if !exists {
		a.count++
	}
	if e = os.Rename(a.file(r.Height, "stage"), a.file(r.Height, "block")); e != nil {
		return e
	}
	dir, e := os.Open(a.path)
	if e != nil {
		return e
	}
	defer dir.Close()
	return dir.Sync()
}

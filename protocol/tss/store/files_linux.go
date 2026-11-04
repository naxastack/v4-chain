//go:build linux

package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"golang.org/x/sys/unix"
)

// Home holds a directory capability. Every component is opened without following
// symlinks; child files are opened relative to the held descriptor, not a path.
type Home struct {
	fd       int
	once     sync.Once
	closeErr error
	mu       sync.RWMutex
	closed   bool
}

func OpenHome(path string, create bool) (*Home, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" {
		return nil, fmt.Errorf("%w: absolute owned home required", tss.ErrConfig)
	}
	fd, err := syscall.Open("/", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, errors.Join(tss.ErrIO, err)
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for i, part := range parts {
		next, e := syscall.Openat(fd, part, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		if e == syscall.ENOENT && create && i == len(parts)-1 {
			if e = syscall.Mkdirat(fd, part, 0700); e == nil {
				e = syscall.Fsync(fd)
			}
			if e == nil {
				next, e = syscall.Openat(fd, part, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
			}
		}
		_ = syscall.Close(fd)
		if e != nil {
			return nil, errors.Join(tss.ErrConfig, e)
		}
		fd = next
	}
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		syscall.Close(fd)
		return nil, errors.Join(tss.ErrIO, err)
	}
	if st.Uid != uint32(os.Geteuid()) || st.Mode&0777 != 0700 {
		syscall.Close(fd)
		return nil, fmt.Errorf("%w: home ownership/mode", tss.ErrConfig)
	}
	return &Home{fd: fd}, nil
}
func (h *Home) Close() error {
	h.once.Do(func() { h.mu.Lock(); defer h.mu.Unlock(); h.closed = true; h.closeErr = syscall.Close(h.fd) })
	return h.closeErr
}

// OpenFile opens a single private regular file relative to the held directory.
// Callers must use O_EXCL for creation; existing files cannot be truncated.
func (h *Home) OpenFile(name string, flag int) (*os.File, error) {
	if flag&os.O_TRUNC != 0 || flag&os.O_CREATE != 0 && flag&os.O_EXCL == 0 {
		return nil, tss.ErrConfig
	}
	return h.open(name, flag)
}

// Sync persists newly created directory entries before they can authorize votes.
func (h *Home) Sync() error {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.closed {
		return tss.ErrIO
	}
	return syscall.Fsync(h.fd)
}

func (h *Home) open(name string, flag int) (*os.File, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.closed {
		return nil, tss.ErrIO
	}
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return nil, tss.ErrConfig
	}
	fd, err := syscall.Openat(h.fd, name, flag|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0600)
	if err != nil {
		return nil, errors.Join(tss.ErrIO, err)
	}
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		syscall.Close(fd)
		return nil, errors.Join(tss.ErrIO, err)
	}
	if st.Mode&syscall.S_IFMT != syscall.S_IFREG || st.Mode&0777 != 0600 || st.Uid != uint32(os.Geteuid()) || st.Nlink != 1 {
		syscall.Close(fd)
		return nil, fmt.Errorf("%w: file ownership/mode/type/link", tss.ErrConfig)
	}
	return os.NewFile(uintptr(fd), name), nil
}
func WritePublicExclusive(path string, raw []byte) error {
	if len(raw) > 1<<20 {
		return tss.ErrResource
	}
	h, err := OpenHome(filepath.Dir(path), false)
	if err != nil {
		return err
	}
	defer h.Close()
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return errors.Join(tss.ErrIO, err)
	}
	temporary := ".public-" + hex.EncodeToString(nonce[:]) + ".tmp"
	f, err := h.open(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return err
	}
	defer unix.Unlinkat(h.fd, temporary, 0)
	_, w := f.Write(raw)
	s := f.Sync()
	c := f.Close()
	if err := errors.Join(w, s, c); err != nil {
		return errors.Join(tss.ErrIO, err)
	}
	// A public readiness/report file must never be visible half-written, and
	// must never overwrite an existing output (including a symbolic link).
	if err := unix.Renameat2(h.fd, temporary, h.fd, filepath.Base(path), unix.RENAME_NOREPLACE); err != nil {
		return errors.Join(tss.ErrIO, err)
	}
	return syscall.Fsync(h.fd)
}
func ReadPublic(path string, max int) ([]byte, error) {
	if max <= 0 || max > 1<<20 {
		return nil, tss.ErrConfig
	}
	h, err := OpenHome(filepath.Dir(path), false)
	if err != nil {
		return nil, err
	}
	defer h.Close()
	f, err := h.open(filepath.Base(path), os.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(max+1)))
	if err != nil {
		return nil, errors.Join(tss.ErrIO, err)
	}
	if len(b) > max {
		return nil, tss.ErrResource
	}
	return b, nil
}

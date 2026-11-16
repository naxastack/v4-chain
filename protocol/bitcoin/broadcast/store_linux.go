//go:build linux

package broadcast

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

const MaxJournalBytes = 256 << 10
const MaxRecords = 64

var ErrSchedule = errors.New("payment broadcast scheduling unavailable")

type Domain struct {
	ChainID                     string
	NaxaGenesis, BitcoinGenesis [32]byte
}
type AttemptRecord struct {
	PermitID, TxID [32]byte
	Attempts       uint32
	Class          string
	InFlight       bool
	NextUnixNano   int64
}
type JournalState struct {
	Version            uint32
	Domain             Domain
	Cursor             [32]byte
	GlobalNextUnixNano int64
	Records            []AttemptRecord
}
type Journal struct {
	mu            sync.Mutex
	path          string
	dirfd, lockfd int
	state         JournalState
	closed, fault bool
}

func OpenJournal(path string, domain Domain) (j *Journal, err error) {
	if len(domain.ChainID) == 0 || len(domain.ChainID) > 128 || domain.NaxaGenesis == ([32]byte{}) || domain.BitcoinGenesis == ([32]byte{}) {
		return nil, ErrSchedule
	}
	fd, e := openPrivateDir(path)
	if e != nil {
		return nil, e
	}
	lock, e := unix.Openat(fd, "journal.lock", unix.O_CREAT|unix.O_RDWR|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if e != nil {
		unix.Close(fd)
		return nil, e
	}
	cleanup := func() { unix.Close(lock); unix.Close(fd) }
	if e = checkRegular(lock); e != nil {
		cleanup()
		return nil, e
	}
	if e = unix.Flock(lock, unix.LOCK_EX|unix.LOCK_NB); e != nil {
		cleanup()
		return nil, e
	}
	j = &Journal{path: path, dirfd: fd, lockfd: lock, state: JournalState{Version: 1, Domain: domain}}
	fail := func(e error) (*Journal, error) { cleanup(); return nil, e }
	raw, e := readJournalAt(fd, "journal.json")
	if e != nil && !errors.Is(e, unix.ENOENT) {
		return fail(e)
	}
	if e == nil {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.DisallowUnknownFields()
		if d.Decode(&j.state) != nil || d.Decode(new(any)) != io.EOF || validateJournal(j.state, domain) != nil {
			return fail(ErrSchedule)
		}
	}
	// An interrupted staging write is not silently adopted or erased.
	temp, te := unix.Openat(fd, "journal.tmp", unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if te == nil {
		unix.Close(temp)
		return fail(fmt.Errorf("%w: interrupted journal staging file", ErrSchedule))
	}
	if !errors.Is(te, unix.ENOENT) {
		return fail(te)
	}
	for i := range j.state.Records {
		if j.state.Records[i].InFlight {
			j.state.Records[i].InFlight = false
			j.state.Records[i].Class = "unknown"
		}
	}
	// Persisted wall-clock deadlines cannot suspend a restarted node forever.
	now := time.Now()
	if j.state.GlobalNextUnixNano > now.Add(5*time.Second).UnixNano() {
		j.state.GlobalNextUnixNano = now.Add(5 * time.Second).UnixNano()
	}
	for i := range j.state.Records {
		if j.state.Records[i].NextUnixNano > now.Add(5*time.Minute).UnixNano() {
			j.state.Records[i].NextUnixNano = now.Add(5 * time.Minute).UnixNano()
		}
	}
	if e = j.persist(j.state); e != nil {
		return fail(e)
	}
	return j, nil
}
func openPrivateDir(path string) (int, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return -1, ErrSchedule
	}
	fd, e := unix.Open("/", unix.O_DIRECTORY|unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if e != nil {
		return -1, e
	}
	for _, part := range strings.Split(strings.TrimPrefix(path, "/"), "/") {
		if part == "" || part == "." || part == ".." {
			unix.Close(fd)
			return -1, ErrSchedule
		}
		next, e := unix.Openat(fd, part, unix.O_DIRECTORY|unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		unix.Close(fd)
		if e != nil {
			return -1, e
		}
		fd = next
	}
	var st unix.Stat_t
	if e = unix.Fstat(fd, &st); e != nil || st.Uid != uint32(os.Geteuid()) || st.Mode&0077 != 0 {
		unix.Close(fd)
		return -1, ErrSchedule
	}
	return fd, nil
}
func checkRegular(fd int) error {
	var st unix.Stat_t
	if e := unix.Fstat(fd, &st); e != nil {
		return e
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || st.Uid != uint32(os.Geteuid()) || st.Mode&0077 != 0 {
		return ErrSchedule
	}
	return nil
}
func readJournalAt(fd int, name string) ([]byte, error) {
	f, e := unix.Openat(fd, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if e != nil {
		return nil, e
	}
	file := os.NewFile(uintptr(f), name)
	defer file.Close()
	if e = checkRegular(f); e != nil {
		return nil, e
	}
	raw, e := io.ReadAll(io.LimitReader(file, MaxJournalBytes+1))
	if e != nil {
		return nil, e
	}
	if len(raw) > MaxJournalBytes {
		return nil, ErrSchedule
	}
	return raw, nil
}
func validateJournal(s JournalState, domain Domain) error {
	if s.Version != 1 || s.Domain != domain || len(s.Records) > MaxRecords || s.GlobalNextUnixNano < 0 {
		return ErrSchedule
	}
	inFlight := 0
	for i, r := range s.Records {
		if r.PermitID == ([32]byte{}) || r.TxID == ([32]byte{}) || r.Attempts == 0 || r.NextUnixNano < 0 {
			return ErrSchedule
		}
		switch r.Class {
		case "in_flight", "written", "unknown", "unreachable", "closed":
		default:
			return ErrSchedule
		}
		if r.InFlight {
			inFlight++
			if r.Class != "in_flight" {
				return ErrSchedule
			}
		}
		if !r.InFlight && r.Class == "in_flight" {
			return ErrSchedule
		}
		for k := 0; k < i; k++ {
			if s.Records[k].PermitID == r.PermitID {
				return ErrSchedule
			}
		}
	}
	if inFlight > 1 {
		return ErrSchedule
	}
	return nil
}
func (j *Journal) persist(s JournalState) error {
	if e := validateJournal(s, j.state.Domain); e != nil {
		return e
	}
	raw, e := json.Marshal(s)
	if e != nil {
		return e
	}
	if len(raw) > MaxJournalBytes {
		return ErrSchedule
	}
	fd, e := unix.Openat(j.dirfd, "journal.tmp", unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if e != nil {
		return e
	}
	file := os.NewFile(uintptr(fd), "journal.tmp")
	complete := false
	defer func() {
		file.Close()
		if !complete {
			_ = unix.Unlinkat(j.dirfd, "journal.tmp", 0)
		}
	}()
	if n, e := file.Write(raw); e != nil {
		return e
	} else if n != len(raw) {
		return io.ErrShortWrite
	}
	if e = file.Sync(); e != nil {
		return e
	}
	if e = file.Close(); e != nil {
		return e
	}
	if e = unix.Renameat(j.dirfd, "journal.tmp", j.dirfd, "journal.json"); e != nil {
		return e
	}
	complete = true
	return unix.Fsync(j.dirfd)
}
func (j *Journal) Snapshot() JournalState {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := j.state
	out.Records = append([]AttemptRecord(nil), out.Records...)
	return out
}
func (j *Journal) update(fn func(*JournalState) error) error {
	if j.closed || j.fault {
		return ErrSchedule
	}
	next := j.state
	next.Records = append([]AttemptRecord(nil), next.Records...)
	if e := fn(&next); e != nil {
		return e
	}
	if e := j.persist(next); e != nil {
		j.fault = true
		return e
	}
	j.state = next
	return nil
}
func (j *Journal) SetCursor(cursor [32]byte) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.fault {
		return ErrSchedule
	}
	if j.state.Cursor == cursor {
		return nil
	}
	return j.update(func(s *JournalState) error { s.Cursor = cursor; return nil })
}
func boundedDue(next int64, now time.Time, _ time.Duration) bool {
	// A persisted wall-clock rollback is clamped by the caller's recovery policy.
	return next == 0 || next <= now.UnixNano()
}

// RebaseClock bounds delays after a backwards wall-clock adjustment. The
// runtime still has a single worker; rebasing never issues an attempt itself.
func (j *Journal) RebaseClock(now time.Time) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.update(func(s *JournalState) error {
		if s.GlobalNextUnixNano > now.Add(5*time.Second).UnixNano() {
			s.GlobalNextUnixNano = now.Add(5 * time.Second).UnixNano()
		}
		for i := range s.Records {
			if s.Records[i].NextUnixNano > now.Add(5*time.Minute).UnixNano() {
				s.Records[i].NextUnixNano = now.Add(5 * time.Minute).UnixNano()
			}
		}
		return nil
	})
}
func (j *Journal) Due(id [32]byte, now time.Time) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.fault || !boundedDue(j.state.GlobalNextUnixNano, now, 5*time.Second) {
		return false
	}
	for _, r := range j.state.Records {
		if r.InFlight {
			return false
		}
		if r.PermitID == id && !boundedDue(r.NextUnixNano, now, 5*time.Minute) {
			return false
		}
	}
	return true
}
func (j *Journal) Begin(id, tx [32]byte, now time.Time) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if id == ([32]byte{}) || tx == ([32]byte{}) || now.UnixNano() <= 0 {
		return ErrSchedule
	}
	return j.update(func(s *JournalState) error {
		if !boundedDue(s.GlobalNextUnixNano, now, 5*time.Second) {
			return ErrSchedule
		}
		index := -1
		for i, r := range s.Records {
			if r.InFlight {
				return ErrSchedule
			}
			if r.PermitID == id {
				index = i
				if r.TxID != tx || !boundedDue(r.NextUnixNano, now, 5*time.Minute) {
					return ErrSchedule
				}
			}
		}
		var record AttemptRecord
		if index >= 0 {
			record = s.Records[index]
			s.Records = append(s.Records[:index], s.Records[index+1:]...)
		} else {
			if len(s.Records) == MaxRecords {
				s.Records = s.Records[1:]
			}
			record = AttemptRecord{PermitID: id, TxID: tx}
		}
		if record.Attempts == ^uint32(0) {
			return ErrSchedule
		}
		record.Attempts++
		record.InFlight = true
		record.Class = "in_flight"
		s.Records = append(s.Records, record)
		s.GlobalNextUnixNano = now.Add(5 * time.Second).UnixNano()
		return nil
	})
}
func (j *Journal) Finish(id [32]byte, class string, now time.Time) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.update(func(s *JournalState) error {
		switch class {
		case "written", "unknown", "unreachable", "closed":
		default:
			return ErrSchedule
		}
		for i := range s.Records {
			r := &s.Records[i]
			if r.PermitID != id {
				continue
			}
			if !r.InFlight {
				return ErrSchedule
			}
			delay := 5 * time.Second
			switch r.Attempts {
			case 1:
			case 2:
				delay = 15 * time.Second
			case 3:
				delay = time.Minute
			default:
				delay = 5 * time.Minute
			}
			r.InFlight = false
			r.Class = class
			r.NextUnixNano = now.Add(delay).UnixNano()
			return nil
		}
		return ErrSchedule
	})
}
func (j *Journal) Close() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return nil
	}
	j.closed = true
	a := unix.Close(j.lockfd)
	b := unix.Close(j.dirfd)
	if a != nil {
		return a
	}
	return b
}

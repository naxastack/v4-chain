// bitcoin-p2p-source-demo is historical process-isolation validation only.
// It must never be required by a deployed naxa node.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/btcsuite/btcd/chaincfg/v2"
	"github.com/btcsuite/btcd/chainhash/v2"
	"github.com/btcsuite/btcwallet/walletdb"
	_ "github.com/btcsuite/btcwallet/walletdb/bdb"
	"github.com/lightninglabs/neutrino"
)

type request struct {
	Version int
	ID      uint64
	Op      string
	Height  int64
	Hash    string
}
type response struct {
	Version          int
	ID               uint64
	Error, Hash      string
	Raw              []byte
	Headers, Filters uint32
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "bitcoin-p2p-source-demo:", err)
		os.Exit(1)
	}
}

func run() error {
	state := flag.String("state-dir", "", "private quota-backed state directory")
	peerArg := flag.String("peers", "", "one or two explicit loopback peers")
	flag.Parse()
	if err := requireCgroup(); err != nil {
		return err
	}
	peers := strings.Split(*peerArg, ",")
	if len(peers) < 1 || len(peers) > 2 {
		return errors.New("invalid peer count")
	}
	allowed := map[string]bool{}
	for _, peer := range peers {
		host, port, err := net.SplitHostPort(peer)
		n, e := strconv.Atoi(port)
		if err != nil || e != nil || n < 1 || n > 65535 || !net.ParseIP(host).IsLoopback() || allowed[peer] {
			return errors.New("invalid peer")
		}
		allowed[peer] = true
	}
	var fs syscall.Statfs_t
	if !filepath.IsAbs(*state) {
		return errors.New("absolute state directory required")
	}
	if err := syscall.Statfs(*state, &fs); err != nil {
		return err
	}
	if fs.Type != 0x01021994 || fs.Bsize <= 0 || fs.Blocks == 0 || fs.Blocks > uint64((1<<30)/fs.Bsize) || fs.Flags&14 != 14 {
		return errors.New("quota tmpfs required")
	}
	path := filepath.Join(*state, "filters.db")
	var db walletdb.DB
	var err error
	if _, e := os.Stat(path); errors.Is(e, os.ErrNotExist) {
		db, err = walletdb.Create("bdb", path, true, time.Second, false)
	} else {
		db, err = walletdb.Open("bdb", path, true, time.Second, false)
	}
	if err != nil {
		return err
	}
	defer db.Close()
	neutrino.DisableDNSSeed = true
	neutrino.MaxPeers = 2
	neutrino.TargetOutbound = 2
	svc, err := neutrino.NewChainService(neutrino.Config{
		DataDir: *state, Database: db, ChainParams: chaincfg.RegressionNetParams, ConnectPeers: peers,
		BlockCacheSize: 16 << 20, FilterCacheSize: 8 << 20,
		Dialer: func(addr net.Addr) (net.Conn, error) {
			if !allowed[addr.String()] {
				return nil, errors.New("unconfigured peer refused")
			}
			return net.DialTimeout(addr.Network(), addr.String(), 5*time.Second)
		},
	})
	if err != nil {
		return err
	}
	if err := svc.Start(context.Background()); err != nil {
		return err
	}
	var once sync.Once
	stop := func() { once.Do(func() { _ = svc.Stop() }) }
	defer stop()
	quit := make(chan struct{})
	defer close(quit)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	go func() {
		select {
		case <-signals:
			stop()
			_ = os.Stdin.Close()
		case <-quit:
		}
	}()
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 4096), 4096)
	// Observe EOF even while the dispatcher is blocked in upstream GetBlock.
	// Losing the supervisor must stop the service, not leave it running until
	// RuntimeMaxSec. The unbuffered handoff introduces no request backlog.
	incoming := make(chan []byte)
	scanErr := make(chan error, 1)
	go func() {
		defer close(incoming)
		for scanner.Scan() {
			line := append([]byte(nil), scanner.Bytes()...)
			select {
			case incoming <- line:
			case <-quit:
				return
			}
		}
		scanErr <- scanner.Err()
		stop()
	}()
	encoder := json.NewEncoder(os.Stdout)
	var last uint64
	for line := range incoming {
		var req request
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			return err
		}
		if err := dec.Decode(new(any)); err != io.EOF {
			return errors.New("trailing request")
		}
		if req.Version != 1 || req.ID <= last {
			return errors.New("request version/id mismatch")
		}
		last = req.ID
		r := response{Version: 1, ID: req.ID}
		switch req.Op {
		case "status":
			_, r.Headers, err = svc.BlockHeaders.ChainTip()
			if err == nil {
				_, r.Filters, err = svc.RegFilterHeaders.ChainTip()
			}
		case "hash":
			if req.Height < 0 || req.Height > int64(^uint32(0)) {
				err = errors.New("invalid height")
				break
			}
			var h *chainhash.Hash
			h, err = svc.GetBlockHash(req.Height)
			if err == nil {
				r.Hash = h.String()
			}
		case "block":
			var h *chainhash.Hash
			h, err = chainhash.NewHashFromStr(req.Hash)
			if err == nil {
				b, e := svc.GetBlock(*h)
				err = e
				if err == nil {
					if b.MsgBlock().SerializeSize() > 4_000_000 {
						err = errors.New("raw block limit")
					} else {
						var raw bytes.Buffer
						err = b.MsgBlock().Serialize(&raw)
						r.Raw = raw.Bytes()
					}
				}
			}
		default:
			err = errors.New("unsupported read operation")
		}
		if err != nil {
			r.Error = err.Error()
			r.Raw = nil
		}
		if err := encoder.Encode(r); err != nil {
			return err
		}
	}
	return <-scanErr
}

func boundedLimit(raw []byte, maximum uint64, allowZero bool) bool {
	n, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
	return err == nil && n <= maximum && (allowZero || n > 0)
}

// Refuse accidental unsupervised execution, even outside the Source wrapper.
func requireCgroup() error {
	raw, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return err
	}
	path := ""
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "0::/") {
			path = strings.TrimPrefix(line, "0::/")
		}
	}
	if path == "" || strings.Contains(path, "..") {
		return errors.New("bounded cgroup v2 service required")
	}
	base := filepath.Join("/sys/fs/cgroup", path)
	for _, limit := range []struct {
		name    string
		maximum uint64
		zero    bool
	}{{"memory.max", 512 << 20, false}, {"memory.swap.max", 0, true}, {"pids.max", 64, false}} {
		raw, err := os.ReadFile(filepath.Join(base, limit.name))
		if err != nil || !boundedLimit(raw, limit.maximum, limit.zero) {
			return fmt.Errorf("required kernel bound missing: %s", limit.name)
		}
	}
	return nil
}

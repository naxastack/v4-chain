package neutrinobackend

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
)

// This test proxy uses upstream wire encoding. It changes semantic payloads
// while preserving a correct wire checksum, so transport parsing alone cannot
// make the test pass. It is not a naxa deployment component.
func corruptingPeer(t *testing.T, target, mode string) (string, *atomic.Int32) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	seen := new(atomic.Int32)
	var mu sync.Mutex
	connections := make(map[net.Conn]bool)
	closed := false
	var handlers sync.WaitGroup
	acceptDone := make(chan struct{})
	track := func(c net.Conn) bool {
		mu.Lock()
		defer mu.Unlock()
		if closed {
			c.Close()
			return false
		}
		connections[c] = true
		return true
	}
	go func() {
		defer close(acceptDone)
		for {
			down, e := l.Accept()
			if e != nil {
				return
			}
			if !track(down) {
				return
			}
			handlers.Add(1)
			go func() {
				defer handlers.Done()
				defer down.Close()
				up, e := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", target)
				if e != nil {
					return
				}
				defer up.Close()
				if !track(up) {
					return
				}
				copied := make(chan struct{})
				go func() { defer close(copied); _, _ = io.Copy(up, down); up.Close() }()
				defer func() { down.Close(); up.Close(); <-copied }()
				for {
					_, msg, _, e := wire.ReadMessageWithEncodingN(up, wire.ProtocolVersion, chaincfg.RegressionNetParams.Net, wire.WitnessEncoding)
					if errors.Is(e, wire.ErrUnknownMessage) {
						continue
					}
					if e != nil {
						return
					}
					network := chaincfg.RegressionNetParams.Net
					if mode == "network" {
						network = wire.MainNet
						seen.Add(1)
					}
					if h, ok := msg.(*wire.MsgHeaders); ok && mode == "headers" && len(h.Headers) > 0 {
						h.Headers[0].Bits = 0
						seen.Add(1)
					}
					if v, ok := msg.(*wire.MsgVersion); ok && mode == "filters" {
						v.Services &^= wire.SFNodeCF
						seen.Add(1)
					}
					if block, ok := msg.(*wire.MsgBlock); ok && mode == "blocks" && len(block.Transactions) > 1 {
						block.Transactions[1].TxOut[0].Value++
						seen.Add(1)
					}
					if _, e = wire.WriteMessageWithEncodingN(down, msg, wire.ProtocolVersion, network, wire.WitnessEncoding); e != nil {
						return
					}
				}
			}()
		}
	}()
	t.Cleanup(func() {
		cancel()
		l.Close()
		<-acceptDone
		mu.Lock()
		closed = true
		for c := range connections {
			c.Close()
		}
		mu.Unlock()
		handlers.Wait()
	})
	return l.Addr().String(), seen
}

func TestRealP2PRejectsWrongNetworkHeadersAndBlocks(t *testing.T) {
	if os.Getenv("NAXA_CORE_BIN") == "" {
		t.Skip("explicit isolated Core binaries required")
	}
	a := startCore(t, "")
	b := startCore(t, a.peer)
	a.must(t, "createwallet", "adversarial")
	address := string(a.must(t, "getnewaddress"))
	a.must(t, "generatetoaddress", "101", address)
	a.must(t, "sendtoaddress", string(a.must(t, "getnewaddress")), "0.1")
	var hashes []string
	if err := json.Unmarshal(a.must(t, "generatetoaddress", "1", address), &hashes); err != nil {
		t.Fatal(err)
	}
	hash, err := chainhash.NewHashFromStr(hashes[0])
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 30*time.Second, func() bool { return string(b.must(t, "getbestblockhash")) == hash.String() })
	for _, mode := range []string{"network", "headers", "filters", "blocks"} {
		t.Run(mode, func(t *testing.T) {
			p1, n1 := corruptingPeer(t, a.peer, mode)
			p2, n2 := corruptingPeer(t, b.peer, mode)
			dir := testStateDir(t)
			backend, e := NewNeutrinoBackend(NeutrinoConfig{StateDir: dir, QuotaRoot: filepath.Dir(dir), Peers: []string{p1, p2}})
			if e != nil {
				t.Fatal(e)
			}
			s, e := New(context.Background(), backend, DefaultLimits())
			if e != nil {
				t.Fatal(e)
			}
			t.Cleanup(func() { _ = s.Close() })
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if mode == "blocks" {
				ready, stop := context.WithTimeout(context.Background(), 30*time.Second)
				if e = s.WaitHeight(ready, 102); e != nil {
					stop()
					t.Fatal(e)
				}
				stop()
				// Give the actual request its own deadline after readiness.
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				if raw, e := s.Block(ctx, *hash); e == nil || len(raw) != 0 {
					t.Fatal("malformed Merkle body accepted", e)
				}
			} else {
				if e = s.WaitHeight(ctx, 102); e == nil {
					t.Fatal("invalid source became ready")
				}
				_, height, e := backend.svc.BlockHeaders.ChainTip()
				if e != nil || height != 0 {
					t.Fatal("invalid headers advanced tip", height, e)
				}
			}
			if n1.Load()+n2.Load() == 0 {
				t.Fatal("corruption was never exercised")
			}
			if e = s.Close(); e != nil {
				t.Fatal(e)
			}
			if n := headerDescriptors(t, dir); n != 0 {
				t.Fatal("adversarial close leaked descriptors", n)
			}
			t.Logf("rejected %s after %d actual corrupt wire messages", mode, n1.Load()+n2.Load())
		})
	}
}

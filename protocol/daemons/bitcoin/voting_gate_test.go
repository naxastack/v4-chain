package bitcoin_test

import (
	"io"
	"net"
	"sync"
	"testing"
	"time"
)

// bitcoinLinkGate affects Bitcoin alone, never the validator's Comet links.
// Connections accepted before isolation are closed as well as new connections.
type bitcoinLinkGate struct {
	mu          sync.Mutex
	listener    net.Listener
	target      string
	enabled     bool
	connections map[net.Conn]bool
	wg          sync.WaitGroup
}

func newBitcoinLinkGate(t *testing.T, target string) *bitcoinLinkGate {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	g := &bitcoinLinkGate{listener: l, target: target, enabled: true, connections: make(map[net.Conn]bool)}
	g.wg.Add(1)
	go func() {
		defer g.wg.Done()
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			g.mu.Lock()
			if !g.enabled {
				g.mu.Unlock()
				_ = c.Close()
				continue
			}
			g.connections[c] = true
			g.wg.Add(1)
			g.mu.Unlock()
			go g.forward(c)
		}
	}()
	t.Cleanup(func() { _ = l.Close(); g.setEnabled(false); g.wg.Wait() })
	return g
}

func (g *bitcoinLinkGate) forward(c net.Conn) {
	defer g.wg.Done()
	defer func() { _ = c.Close(); g.mu.Lock(); delete(g.connections, c); g.mu.Unlock() }()
	u, err := net.DialTimeout("tcp", g.target, 2*time.Second)
	if err != nil {
		return
	}
	defer func() { _ = u.Close(); g.mu.Lock(); delete(g.connections, u); g.mu.Unlock() }()
	g.mu.Lock()
	if !g.enabled {
		g.mu.Unlock()
		return
	}
	g.connections[u] = true
	g.mu.Unlock()
	done := make(chan struct{})
	go func() { _, _ = io.Copy(u, c); _ = u.Close(); close(done) }()
	_, _ = io.Copy(c, u)
	_ = c.Close()
	<-done
}

func (g *bitcoinLinkGate) setEnabled(enabled bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.enabled = enabled
	if !enabled {
		for c := range g.connections {
			_ = c.Close()
		}
	}
}

func TestBitcoinLinkGateIsolationAndRecovery(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
		}
	}()
	g := newBitcoinLinkGate(t, l.Addr().String())
	connect := func() net.Conn {
		c, e := net.DialTimeout("tcp", g.listener.Addr().String(), time.Second)
		if e != nil {
			t.Fatal(e)
		}
		_ = c.SetDeadline(time.Now().Add(2 * time.Second))
		return c
	}
	echo := func(c net.Conn) {
		if _, e := c.Write([]byte{7}); e != nil {
			t.Fatal(e)
		}
		b := make([]byte, 1)
		if _, e := io.ReadFull(c, b); e != nil || b[0] != 7 {
			t.Fatalf("echo %v %v", b, e)
		}
	}
	c := connect()
	defer c.Close()
	echo(c)
	g.setEnabled(false)
	closed := func(c net.Conn) {
		t.Helper()
		_, e := c.Read(make([]byte, 1))
		if e == nil {
			t.Fatal("connection survived isolation")
		}
		if timeout, ok := e.(net.Error); ok && timeout.Timeout() {
			t.Fatal("timeout is not evidence of a closed connection")
		}
	}
	closed(c)
	c2 := connect()
	defer c2.Close()
	closed(c2)
	g.setEnabled(true)
	c3 := connect()
	defer c3.Close()
	echo(c3)
}

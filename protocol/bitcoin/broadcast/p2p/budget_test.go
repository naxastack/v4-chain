package p2p

import (
	"encoding/binary"
	"errors"
	"net"
	"os"
	"runtime"
	"testing"
	"time"
)

func TestFrameMessageCountBudget(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	go func() {
		for i := 0; i < MaxIncomingMessages+1; i++ {
			if _, e := b.Write(make([]byte, 24)); e != nil {
				return
			}
		}
	}()
	c := NewBoundedConn(a)
	header := make([]byte, 24)
	for i := 0; i < MaxIncomingMessages; i++ {
		if n, e := c.Read(header); e != nil || n != 24 {
			t.Fatalf("header %d: %d %v", i, n, e)
		}
	}
	if _, e := c.Read(header); !errors.Is(e, ErrBudget) {
		t.Fatalf("message budget: %v", e)
	}
}
func TestFrameTotalBudget(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	go func() {
		for i := 0; i < 20; i++ {
			h := make([]byte, 24)
			binary.LittleEndian.PutUint32(h[16:], MaxIncomingPayload)
			if _, e := b.Write(h); e != nil {
				return
			}
			if _, e := b.Write(make([]byte, MaxIncomingPayload)); e != nil {
				return
			}
		}
	}()
	c := NewBoundedConn(a)
	out := make([]byte, 1024)
	for {
		_, e := c.Read(out)
		if e != nil {
			if !errors.Is(e, ErrBudget) {
				t.Fatal(e)
			}
			break
		}
	}
	if c.readBytes > MaxConnectionBytes {
		t.Fatalf("read %d", c.readBytes)
	}
}
func TestWriteBudget(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	c := NewBoundedConn(a)
	if n, e := c.Write(make([]byte, MaxConnectionBytes+1)); n != 0 || !errors.Is(e, ErrBudget) {
		t.Fatalf("write %d %v", n, e)
	}
}
func TestSenderNoResourcesAfterRepeatedCancellation(t *testing.T) {
	// Warm up the runtime poller before taking a descriptor baseline.
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	ln.Close()
	before, _ := os.ReadDir("/proc/self/fd")
	tasks := runtime.NumGoroutine()
	for i := 0; i < 20; i++ {
		TestSenderCancelAndClose(t)
	}
	after, _ := os.ReadDir("/proc/self/fd")
	if len(before) > 0 && len(after) > len(before) {
		t.Fatalf("descriptors leaked: %d -> %d", len(before), len(after))
	}
	// Each submit joins its owned workers; this is a supplementary process check.
	deadline := time.Now().Add(time.Second)
	for runtime.NumGoroutine() > tasks+1 && time.Now().Before(deadline) {
		runtime.Gosched()
	}
	if got := runtime.NumGoroutine(); got > tasks+1 {
		t.Fatalf("tasks grew: %d -> %d", tasks, got)
	}
}

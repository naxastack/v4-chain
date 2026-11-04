package transport

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOwnedConnectionPoolClosesWithoutGlobalSideEffects(t *testing.T) {
	closed := make(chan struct{}, 2)
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }))
	s.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			closed <- struct{}{}
		}
	}
	s.Start()
	defer s.Close()
	c, other := New(), New()
	defer other.Close()
	if c.HTTP.Transport == http.DefaultTransport || c.HTTP.Transport == other.HTTP.Transport {
		t.Fatal("shared pool")
	}
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, s.URL, nil)
	if _, err := c.Do(req); err != nil {
		t.Fatal(err)
	}
	c.Close()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("idle socket not released")
	}
	if _, err := other.Do(req); err != nil {
		t.Fatal("other client affected", err)
	}
	other.Close()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("second socket not released")
	}
}

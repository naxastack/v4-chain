package tss

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCommittedQueryPinsHeightAndRejectsMismatch(t *testing.T) {
	bad := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-cosmos-block-height") != "12" {
			t.Error("missing pinned height")
		}
		w.Header().Set("Content-Type", "application/json")
		if bad {
			_, _ = w.Write([]byte(`{"height":"13","last_sequence":"0","next_sequence":"0","tasks":[]}`))
		} else {
			_, _ = w.Write([]byte(`{"height":"12","last_sequence":"0","next_sequence":"0","tasks":[]}`))
		}
	}))
	defer server.Close()
	c, e := NewStateClient(server.URL)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if _, e = c.State(context.Background(), 0, nil, 12); e != nil {
		t.Fatal(e)
	}
	bad = true
	if _, e = c.State(context.Background(), 0, nil, 12); e == nil {
		t.Fatal("mixed committed height accepted")
	}
}
func TestStateClientRejectsExternalAndRedirect(t *testing.T) {
	for _, u := range []string{"http://example.com:1317", "http://127.0.0.1:1317/path", "http://user@127.0.0.1:1317"} {
		if _, e := NewStateClient(u); e == nil {
			t.Fatal("accepted", u)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "http://example.com", 302) }))
	defer server.Close()
	c, e := NewStateClient(server.URL)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if _, e = c.State(context.Background(), 0, nil, 0); e == nil {
		t.Fatal("followed redirect")
	}
}

package transport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBoundsCancellationStatusAndRedirect(t *testing.T) {
	for _, kind := range []string{"oversized", "status", "redirect", "cancel"} {
		t.Run(kind, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch kind {
				case "oversized":
					_, _ = w.Write([]byte(strings.Repeat("x", 65)))
				case "status":
					w.WriteHeader(500)
				case "redirect":
					http.Redirect(w, r, "http://127.0.0.1:1", 302)
				case "cancel":
					<-r.Context().Done()
				}
			}))
			defer server.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, "GET", server.URL, nil)
			client := New()
			client.Limit = 64
			if _, e := client.Do(req); e == nil {
				t.Fatal("expected bounded failure")
			}
		})
	}
	for _, url := range []string{"https://example.com", "http://127.0.0.1@evil.com", "http://127.0.0.1/a", "http://127.0.0.1?x=1"} {
		if Endpoint(url) == nil {
			t.Fatal(url)
		}
	}
}

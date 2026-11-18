package recovery

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	abci "github.com/cometbft/cometbft/abci/types"
)

const HistoryEventType = "naxa_indexer_history_v1"
const MaxResponseBytes = 6 << 20

func HistoryEvent(r Record) (abci.Event, error) {
	if e := r.Validate(); e != nil {
		return abci.Event{}, e
	}
	b, e := json.Marshal(r)
	if e != nil {
		return abci.Event{}, e
	}
	return abci.Event{Type: HistoryEventType, Attributes: []abci.EventAttribute{{Key: "record", Value: string(b), Index: false}}}, nil
}
func ExtractHistory(chain string, height int64, hash string, events []abci.Event) (Record, error) {
	var found *Record
	for _, event := range events {
		if event.Type != HistoryEventType {
			continue
		}
		for _, attr := range event.Attributes {
			if attr.Key != "record" {
				continue
			}
			if len(attr.Value) > MaxResponseBytes {
				return Record{}, ErrCapacity
			}
			var r Record
			if e := json.Unmarshal([]byte(attr.Value), &r); e != nil {
				return Record{}, e
			}
			if r.Height != height {
				continue
			}
			if e := r.Validate(); e != nil {
				return Record{}, e
			}
			if r.Chain != chain || (height > 0 && r.BlockHash != strings.ToLower(hash)) {
				return Record{}, ErrConflict
			}
			if found != nil {
				return Record{}, ErrConflict
			}
			copy := r
			found = &copy
		}
	}
	if found == nil {
		return Record{}, ErrMissing
	}
	return *found, nil
}

type HistoryFunc func(context.Context, int64) (Record, error)

func (f HistoryFunc) Read(ctx context.Context, height int64) (Record, error) { return f(ctx, height) }

// Handler serves one committed block at a time. History must validate both the
// committed node height and canonical block identity, never merely a local file.
func Handler(token string, history History) http.Handler {
	slots := make(chan struct{}, 2)
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if req.Method != http.MethodGet {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		supplied := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
		if len(token) < 32 || subtle.ConstantTimeCompare([]byte(supplied), []byte(token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		height, e := strconv.ParseInt(req.URL.Query().Get("height"), 10, 64)
		if e != nil || height < 0 {
			http.Error(w, "invalid height", http.StatusBadRequest)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			http.Error(w, "busy", http.StatusTooManyRequests)
			return
		}
		ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
		defer cancel()
		r, e := history.Read(ctx, height)
		if e != nil {
			code := http.StatusServiceUnavailable
			if errors.Is(e, ErrMissing) {
				code = http.StatusNotFound
			}
			http.Error(w, "committed history unavailable", code)
			return
		}
		if e = r.Validate(); e != nil {
			http.Error(w, "invalid history", http.StatusServiceUnavailable)
			return
		}
		b, e := json.Marshal(r)
		if e != nil || len(b) > MaxResponseBytes {
			http.Error(w, "history response limit", http.StatusRequestEntityTooLarge)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, string(b))
	})
}

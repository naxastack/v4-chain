package recovery

import (
	"context"
	abci "github.com/cometbft/cometbft/abci/types"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRetainedBlockResultsReconstructExactRecord(t *testing.T) {
	r := record(t, 1)
	ev, e := HistoryEvent(r)
	require.NoError(t, e)
	got, e := ExtractHistory("test-chain", 1, r.BlockHash, []abci.Event{ev})
	require.NoError(t, e)
	require.Equal(t, r, got)
	_, e = ExtractHistory("wrong-chain", 1, r.BlockHash, []abci.Event{ev})
	require.ErrorIs(t, e, ErrConflict)
	_, e = ExtractHistory("test-chain", 1, "ff"+r.BlockHash[2:], []abci.Event{ev})
	require.ErrorIs(t, e, ErrConflict)
	_, e = ExtractHistory("test-chain", 1, r.BlockHash, nil)
	require.ErrorIs(t, e, ErrMissing)
}
func TestRecoveryReadRequiresAuthenticationAndCommittedHistory(t *testing.T) {
	token := "01234567890123456789012345678901"
	h := Handler(token, HistoryFunc(func(ctx context.Context, height int64) (Record, error) {
		if height != 1 {
			return Record{}, ErrMissing
		}
		return record(t, 1), nil
	}))
	for _, tc := range []struct {
		height, token string
		status        int
	}{{"1", "", http.StatusUnauthorized}, {"bad", token, http.StatusBadRequest}, {"2", token, http.StatusNotFound}, {"1", token, http.StatusOK}} {
		req := httptest.NewRequest("GET", "/naxa/indexer/block?height="+tc.height, nil)
		req.Header.Set("Authorization", "Bearer "+tc.token)
		out := httptest.NewRecorder()
		h.ServeHTTP(out, req)
		require.Equal(t, tc.status, out.Code)
	}
}

package tss_test

import (
	"context"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"testing"
)

func TestStableExitCodes(t *testing.T) {
	for _, c := range []struct {
		err  error
		want int
	}{{nil, 0}, {tss.ErrConfig, 2}, {tss.ErrOperationNotImplemented, 2}, {tss.ErrAuth, 3}, {tss.ErrReplay, 3}, {tss.ErrConflict, 3}, {tss.ErrIO, 4}, {tss.ErrResource, 5}, {context.Canceled, 5}, {context.DeadlineExceeded, 5}} {
		if got := tss.ExitCode(c.err); got != c.want {
			t.Fatalf("exit code %d != %d", got, c.want)
		}
	}
}

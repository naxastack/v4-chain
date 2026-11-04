package tss

import (
	"context"
	"errors"
)

var (
	ErrConfig                  = errors.New("invalid configuration")
	ErrAuth                    = errors.New("authentication rejected")
	ErrProtocol                = errors.New("protocol rejected")
	ErrIO                      = errors.New("storage or process I/O failed")
	ErrResource                = errors.New("resource limit exceeded")
	ErrReplay                  = errors.New("session or message replay")
	ErrConflict                = errors.New("conflicting authenticated message")
	ErrOperationNotImplemented = errors.New("operation not implemented")
)

// ExitCode classifies errors without exposing peer-supplied strings or secrets.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrResource) {
		return 5
	}
	if errors.Is(err, ErrIO) {
		return 4
	}
	if errors.Is(err, ErrConfig) || errors.Is(err, ErrOperationNotImplemented) {
		return 2
	}
	return 3
}

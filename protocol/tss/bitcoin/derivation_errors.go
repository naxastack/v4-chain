package bitcoin

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidChild       = errors.New("deterministically invalid public child")
	ErrInvalidOutputTweak = errors.New("deterministically invalid Taproot output")
)

// DerivationError identifies the zero-based failing child, or len(Path) for output.
// Invalid roots, malformed encodings and internal failures are never retryable.
type DerivationError struct {
	Step int
	Kind error
}

func (e *DerivationError) Error() string {
	return fmt.Sprintf("public derivation step %d: %v", e.Step, e.Kind)
}
func (e *DerivationError) Unwrap() error { return e.Kind }

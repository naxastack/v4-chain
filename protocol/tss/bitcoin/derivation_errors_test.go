package bitcoin

import (
	"bytes"
	"errors"
	"testing"
)

func TestPublicDerivationErrorClassification(t *testing.T) {
	root := testRoot(t)
	for _, step := range []int{0, 1} {
		call := 0
		_, err := derivePath(root, []uint32{0, 1}, func(b []byte) []byte {
			if call == step {
				copy(b[:32], bytes.Repeat([]byte{255}, 32))
			}
			call++
			return b
		})
		var typed *DerivationError
		if !errors.Is(err, ErrInvalidChild) || !errors.As(err, &typed) || typed.Step != step {
			t.Fatal("missing typed child failure", err)
		}
	}
	_, err := DerivePath(PublicRoot{}, []uint32{0, 1})
	if err == nil || errors.Is(err, ErrInvalidChild) {
		t.Fatal("invalid root classified as retryable child", err)
	}
	plan, err := DerivePath(root, []uint32{0, 1})
	if err != nil {
		t.Fatal(err)
	}
	_, err = buildOutput(plan, func([]byte) []byte { return bytes.Repeat([]byte{255}, 32) })
	if !errors.Is(err, ErrInvalidOutputTweak) {
		t.Fatal("missing typed output failure", err)
	}
	_, err = derivePath(root, []uint32{0, 1}, func(b []byte) []byte { return b[:63] })
	if err == nil || errors.Is(err, ErrInvalidChild) {
		t.Fatal("malformed HMAC classified as child", err)
	}
}

// Package nodegenesis hashes the original genesis bytes without normalization.
package nodegenesis

import (
	"crypto/sha256"
	"io"
	"os"
)

func HashGenesisFile(path string) (out [32]byte, err error) {
	f, e := os.Open(path)
	if e != nil {
		return out, e
	}
	h := sha256.New()
	_, e = io.CopyBuffer(h, f, make([]byte, 32768))
	closeErr := f.Close()
	if e != nil {
		return out, e
	}
	if closeErr != nil {
		return out, closeErr
	}
	copy(out[:], h.Sum(nil))
	return out, nil
}

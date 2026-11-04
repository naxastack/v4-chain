package neutrino

import (
	"errors"
	"io"
	"sync/atomic"
)

// CloseHeaderStores releases owned header files after Stop has returned AND
// external callers have joined. It does not close the caller-owned walletdb.
// Keeping this separate from Stop avoids closing files under external reads.
func (s *ChainService) CloseHeaderStores() error {
	if atomic.LoadInt32(&s.shutdown) == 0 {
		return errors.New("stop service and join callers before closing headers")
	}
	s.connManager.Wait()
	return s.closeHeaderStores()
}

func (s *ChainService) closeHeaderStores() error {
	var result error
	for _, store := range []any{s.BlockHeaders, s.RegFilterHeaders} {
		if store == nil {
			continue
		}
		closer, ok := store.(io.Closer)
		if !ok {
			result = errors.Join(result, errors.New("header store has no Close"))
			continue
		}
		result = errors.Join(result, closer.Close())
	}
	return result
}

package headerfs

import "errors"

// Close releases the owned flat file. The caller must first stop its workers
// and join readers. The database is caller-owned and is not closed here.
func (h *headerStore) Close() error {
	h.mtx.Lock()
	defer h.mtx.Unlock()
	h.closeOnce.Do(func() { h.closeErr = errors.Join(h.file.Sync(), h.file.Close()) })
	return h.closeErr
}

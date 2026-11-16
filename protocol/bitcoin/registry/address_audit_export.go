package registry

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"io"
)

type AddressAuditSummary struct{ Requests, Registrations, Revisions, Rows, Bytes uint64 }
type addressAuditReader struct {
	kv.Reader
	ctx context.Context
}

func (r addressAuditReader) Get(k []byte) ([]byte, error) {
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	return r.Reader.Get(k)
}
func (r addressAuditReader) ForEach(p []byte, visit func([]byte, []byte) error) error {
	return r.Reader.ForEach(p, func(k, v []byte) error {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		return visit(k, v)
	})
}
func AuditDerivedState(ctx context.Context, s kv.Store) (out AddressAuditSummary, err error) {
	if ctx == nil || s == nil {
		return out, ErrEvidence
	}
	err = s.View(func(base kv.Reader) error {
		r := addressAuditReader{base, ctx}
		if err := auditDerivedState(r); err != nil {
			return err
		}
		m, e := readAddressMeta(r)
		if e != nil {
			return e
		}
		out.Requests = m.NextRequest
		out.Registrations = m.Registrations + m.LegacyRegistrations
		out.Revisions = m.Revision
		return r.ForEach([]byte(addressPrefix), func(k, v []byte) error {
			var e error
			out.Rows, e = checkedAdd(out.Rows, 1)
			if e != nil {
				return e
			}
			out.Bytes, e = checkedAdd(out.Bytes, uint64(len(k)+len(v)))
			return e
		})
	})
	if err != nil {
		out = AddressAuditSummary{}
	}
	return
}
func writeAddressBytes(w io.Writer, b []byte) error {
	n, e := w.Write(b)
	if e != nil {
		return e
	}
	if n != len(b) {
		return io.ErrShortWrite
	}
	return nil
}
func ExportDerivedStateTo(ctx context.Context, s kv.Store, out io.Writer) error {
	if ctx == nil || s == nil || out == nil {
		return ErrEvidence
	}
	return s.View(func(base kv.Reader) error {
		r := addressAuditReader{base, ctx}
		if err := ctx.Err(); err != nil {
			return err
		}
		meta, e := r.Get(addressMetaKey())
		if e != nil {
			return e
		}
		if meta == nil {
			return r.ForEach([]byte(addressPrefix), func(_, _ []byte) error { return ErrState })
		}
		if e = auditDerivedState(r); e != nil {
			return e
		}
		if e = writeAddressBytes(out, []byte(`{"Format":2,"Rows":[`)); e != nil {
			return e
		}
		first := true
		if e = r.ForEach([]byte(addressPrefix), func(k, v []byte) error {
			row, e := json.Marshal(addressSnapshotRow{k, v})
			if e != nil {
				return e
			}
			if !first {
				if e = writeAddressBytes(out, []byte(",")); e != nil {
					return e
				}
			}
			first = false
			return writeAddressBytes(out, row)
		}); e != nil {
			return e
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		return writeAddressBytes(out, []byte("]}"))
	})
}

type boundedAddressBuffer struct{ bytes.Buffer }

func (w *boundedAddressBuffer) Write(b []byte) (int, error) {
	if len(b) > MaxDerivedSnapshotBytes-w.Len() {
		return 0, ErrCapacity
	}
	return w.Buffer.Write(b)
}

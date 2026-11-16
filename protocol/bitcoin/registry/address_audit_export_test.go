package registry

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
)

type auditTestWriter struct {
	mode   string
	cancel context.CancelFunc
	bytes  int
}

func (w *auditTestWriter) Write(b []byte) (int, error) {
	if len(b) > 2<<20 {
		return 0, errors.New("unbounded row")
	}
	switch w.mode {
	case "error":
		return 0, io.ErrClosedPipe
	case "short":
		return len(b) - 1, nil
	case "zero":
		return 0, nil
	}
	w.bytes += len(b)
	if w.cancel != nil {
		w.cancel()
	}
	return len(b), nil
}
func TestT02BStreamingExportAndWriteFailures(t *testing.T) {
	s, p, at := derivedFixture(t)
	if _, e := RequestDerived(s, p.ChainID, []byte("alice"), at, p.Root, testPublicDeriver{}); e != nil {
		t.Fatal(e)
	}
	var streamed bytes.Buffer
	if e := ExportDerivedStateTo(context.Background(), s, &streamed); e != nil {
		t.Fatal(e)
	}
	bounded, e := ExportDerivedState(s)
	if e != nil || !bytes.Equal(bounded, streamed.Bytes()) {
		t.Fatal("stream changed format", e)
	}
	summary, e := AuditDerivedState(context.Background(), s)
	if e != nil || summary.Requests != 1 || summary.Revisions != 1 || summary.Rows == 0 {
		t.Fatal(summary, e)
	}
	for _, mode := range []string{"error", "short", "zero"} {
		if e := ExportDerivedStateTo(context.Background(), s, &auditTestWriter{mode: mode}); e == nil {
			t.Fatal("writer failure ignored", mode)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := ExportDerivedStateTo(ctx, s, io.Discard); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	if e := ExportDerivedStateTo(ctx, s, &auditTestWriter{cancel: cancel}); !errors.Is(e, context.Canceled) {
		t.Fatal("mid-output cancellation ignored", e)
	}
}
func TestT02BBoundedGenesisOutputBoundary(t *testing.T) {
	var w boundedAddressBuffer
	// Exercise the real byte boundary without constructing millions of records.
	chunk := make([]byte, 1<<20)
	for i := 0; i < 128; i++ {
		if _, e := w.Write(chunk); e != nil {
			t.Fatal(i, e)
		}
	}
	if _, e := w.Write([]byte{1}); !errors.Is(e, ErrCapacity) {
		t.Fatal(e)
	}
	if w.Len() != MaxDerivedSnapshotBytes {
		t.Fatal("overflow changed buffer")
	}
}

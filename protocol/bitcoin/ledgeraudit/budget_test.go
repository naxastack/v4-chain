package ledgeraudit

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, io.ErrShortWrite }

func TestAuditWriterBudgetsAndFailure(t *testing.T) {
	im, e := read(bytes.NewReader(fixture(t, nil)))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = NewWriter(failingWriter{}, im.header); !errors.Is(e, io.ErrShortWrite) {
		t.Fatal("write failure lost", e)
	}
	var b bytes.Buffer
	w, e := NewWriter(&b, im.header)
	if e != nil {
		t.Fatal(e)
	}
	w.count = MaxRows
	if e = w.Add("supply", []byte("x"), "0"); e == nil {
		t.Fatal("row budget bypassed")
	}
	w.count = 0
	w.size = MaxBytes - 1
	if e = w.Add("supply", []byte("x"), "0"); e == nil {
		t.Fatal("byte budget bypassed")
	}
	if _, e = ReadAndAudit(bytes.NewReader(b.Bytes())); e == nil {
		t.Fatal("failed publication accepted without footer")
	}
}

package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
)

func TestInvalidCapacityRejectedBeforeCreatingState(t *testing.T) {
	for _, n := range []int{0, 1, 11, 100} {
		if _, e := NewPlan(context.Background(), "/not-a-binary", t.TempDir(), n); e == nil {
			t.Fatalf("capacity %d accepted", n)
		}
	}
}
func TestPublicReportDoesNotOverwrite(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "owned")
	if e := os.Mkdir(parent, 0700); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(parent, "report.json")
	if e := store.WritePublicExclusive(path, []byte(`{}`)); e != nil {
		t.Fatal(e)
	}
	if e := SaveReport(path, Report{}); e == nil {
		t.Fatal("old report overwritten")
	}
}

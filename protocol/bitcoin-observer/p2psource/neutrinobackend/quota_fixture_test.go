package neutrinobackend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dydxprotocol/v4-chain/bitcoin-observer/storagebudget"
)

func testStateDir(t *testing.T) string {
	t.Helper()
	root := os.Getenv("NAXA_BTC_QUOTA_ROOT")
	if root == "" {
		t.Skip("requires explicit kernel-limited validation storage root")
	}
	if err := storagebudget.Check(root, 1<<30, 16<<20); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(root, "d12-b2-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// Only remove this test's freshly allocated, validated absolute child.
		if !filepath.IsAbs(dir) || filepath.Dir(dir) != root || !strings.HasPrefix(filepath.Base(dir), "d12-b2-") {
			t.Error("unsafe fixture cleanup refused")
			return
		}
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	return dir
}

package bitcoin_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNodeRootDiskGateParsingAndThreshold(t *testing.T) {
	for _, v := range []struct {
		text string
		want uint64
		bad  bool
	}{
		{"Avail\n16106127360\n", 15 << 30, false}, {"Avail\n16106127359\n", (15 << 30) - 1, false},
		{"Avail\n 0\n", 0, false}, {"", 0, true}, {"Avail\n-1\n", 0, true},
		{"Avail\nunknown\n", 0, true}, {"Avail\n18446744073709551616\n", 0, true}, {"Avail\n1\n2\n", 0, true},
	} {
		n, e := parseNodeDiskFree([]byte(v.text))
		if (e != nil) != v.bad || (!v.bad && n != v.want) {
			t.Fatal(v, n, e)
		}
	}
	if nodeStartupMinimumFree != 15<<30 {
		t.Fatal("frozen startup threshold changed")
	}
}
func TestNodeRuntimeScriptUsesTheSameRootDiskThreshold(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("source location unavailable")
	}
	path := filepath.Join(filepath.Dir(file), "..", "..", "bitcoin-observer", "tools", "embeddedcompatibility", "check-node-runtime.sh")
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(b), fmt.Sprintf("minimum_free_bytes=%d", nodeStartupMinimumFree)) {
		t.Fatal("shell and direct Go test thresholds diverged")
	}
}

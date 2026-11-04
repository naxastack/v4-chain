package bitcoin_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

// Validation fixtures only. These are not node deployment requirements.
const nodeStartupMinimumFree uint64 = 15 << 30
const nodeRuntimeMinimumFree uint64 = 10 << 30

func parseNodeDiskFree(out []byte) (uint64, error) {
	fields := bytes.Fields(out)
	if len(fields) != 2 || string(fields[0]) != "Avail" {
		return 0, errors.New("invalid root disk availability output")
	}
	return strconv.ParseUint(string(fields[1]), 10, 64)
}
func requireNodeDiskSpace(t *testing.T, minimum uint64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "df", "--output=avail", "-B1", "/")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, e := cmd.Output()
	if e != nil {
		t.Fatalf("cannot check root disk gate: %v", e)
	}
	free, e := parseNodeDiskFree(out)
	if e != nil {
		t.Fatal(e)
	}
	if free < minimum {
		t.Fatalf("root disk gate: available=%d required=%d; no cleanup or threshold waiver", free, minimum)
	}
}

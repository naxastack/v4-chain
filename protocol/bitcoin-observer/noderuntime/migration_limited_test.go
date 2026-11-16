package noderuntime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dydxprotocol/v4-chain/bitcoin-observer/statemigration"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/storagebudget"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

// This opt-in test uses only its newly created, uniquely named fixtures beneath
// the already-mounted limited filesystem. It never mounts or fills the root FS.
func TestMigrationLimitedFilesystemAndNodeCommand(t *testing.T) {
	root := os.Getenv("NAXA_BTC_MIGRATION_QUOTA_ROOT")
	if root == "" {
		t.Skip("explicit limited filesystem required")
	}
	if e := storagebudget.Check(root, 1<<30, 64<<20); e != nil {
		t.Fatal(e)
	}
	prefix := fmt.Sprintf("d19-t02-migration-%d-", time.Now().UnixNano())
	o, before := migrationFixtureAt(t, root, prefix, false)
	t.Cleanup(func() {
		if t.Failed() {
			t.Log("retained isolated fixtures", o.SourceDir, o.TargetDir)
			return
		}
		for _, p := range []string{o.SourceDir, o.TargetDir} {
			if filepath.Dir(p) != root || !strings.HasPrefix(filepath.Base(p), prefix) {
				t.Error("unsafe cleanup path", p)
				return
			}
			if e := os.RemoveAll(p); e != nil {
				t.Error(e)
			}
		}
		if e := os.Remove(bindingPath(root, o.SourceDir)); e != nil && !os.IsNotExist(e) {
			t.Error(e)
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	binary := os.Getenv("NAXA_BTC_MIGRATION_BIN")
	for _, mode := range []string{"check", "apply"} {
		var report MigrationReport
		if binary != "" {
			args := []string{"migrate-btc-registry-state", "--source-dir", o.SourceDir, "--target-dir", o.TargetDir, "--quota-root", root, "--chain-id", o.ChainID, "--observer-account", o.Account, "--" + mode}
			command := exec.CommandContext(ctx, binary, args...)
			var stdout, stderr bytes.Buffer
			command.Stdout = &stdout
			command.Stderr = &stderr
			e := command.Run()
			t.Logf("COMMAND %s %s\nSTDOUT %s\nSTDERR %s\nRESULT %v", binary, strings.Join(args, " "), stdout.String(), stderr.String(), e)
			if e != nil {
				t.Fatal(e)
			}
			if e = json.Unmarshal(stdout.Bytes(), &report); e != nil {
				t.Fatal(e)
			}
		} else {
			o.Check = mode == "check"
			o.Apply = mode == "apply"
			var e error
			report, e = MigrateRegistryState(ctx, o)
			if e != nil {
				t.Fatal(e)
			}
			t.Logf("API %s report=%+v", mode, report)
		}
		if mode == "check" && (report.Complete || report.BindingPublished) {
			t.Fatal(report)
		}
		if mode == "apply" && (!report.Complete || !report.BindingPublished || report.CopiedRecords != before.Records) {
			t.Fatal(report)
		}
	}
	source, e := store.OpenRecordedExisting(o.SourceDir)
	if e != nil {
		t.Fatal(e)
	}
	defer source.Close()
	after, e := statemigration.Inspect(ctx, source)
	if e != nil || after != before {
		t.Fatal("source changed", after, e)
	}
	target, e := store.OpenRecordedExisting(o.TargetDir)
	if e != nil {
		t.Fatal(e)
	}
	defer target.Close()
	if e = statemigration.EnsureOperational(target, &before.ID); e != nil {
		t.Fatal(e)
	}
}

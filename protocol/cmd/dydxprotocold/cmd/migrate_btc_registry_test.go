package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestMigrationCommandIsOfflineAndHasExplicitModes(t *testing.T) {
	command := MigrateBTCRegistryStateCmd()
	if command.PersistentPreRunE == nil {
		t.Fatal("inherited online/server initialization")
	}
	if e := command.PersistentPreRunE(command, nil); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"source-dir", "target-dir", "quota-root", "chain-id", "observer-account", "check", "apply"} {
		if command.Flags().Lookup(name) == nil {
			t.Fatal(name)
		}
	}
	var out bytes.Buffer
	command.SetOut(&out)
	command.SetErr(&out)
	command.SetArgs([]string{"--source-dir", "/missing/old", "--target-dir", "/missing/new", "--quota-root", "/missing", "--chain-id", "naxa-test", "--observer-account", "observer"})
	if e := command.Execute(); e == nil || !strings.Contains(e.Error(), "configuration") {
		t.Fatal("missing mode accepted", e)
	}
}

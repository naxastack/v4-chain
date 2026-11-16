package cli

import "testing"

func TestTSSCommandRegistration(t *testing.T) {
	for _, tc := range []struct {
		query bool
		name  string
	}{{false, "submit-tss-activation"}, {true, "tss-state"}} {
		root := GetTxCmd()
		if tc.query {
			root = GetQueryCmd()
		}
		cmd, _, e := root.Find([]string{tc.name})
		if e != nil || cmd == root {
			t.Fatalf("missing %s: %v", tc.name, e)
		}
		if e := cmd.Args(cmd, []string{}); e == nil && !tc.query {
			t.Fatal("activation without arguments accepted")
		}
	}
}

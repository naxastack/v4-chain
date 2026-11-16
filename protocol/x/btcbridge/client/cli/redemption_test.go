package cli

import (
	"testing"
)

func TestWithdrawalCommandsAndExplicitFlags(t *testing.T) {
	for _, name := range []string{"configure-withdrawal-params", "request-withdrawal", "propose-withdrawal-plan", "revoke-withdrawal-plan", "cancel-withdrawal", "submit-withdrawal-payment"} {
		root := GetTxCmd()
		c, _, e := root.Find([]string{name})
		if e != nil || c == root {
			t.Fatal(name, e)
		}
		if c.Flags().Lookup("from") == nil {
			t.Fatal("missing signer", name)
		}
	}
	for _, name := range []string{"withdrawal-params", "withdrawal", "withdrawal-plan", "withdrawal-input", "withdrawals", "withdrawal-settlement"} {
		root := GetQueryCmd()
		c, _, e := root.Find([]string{name})
		if e != nil || c == root {
			t.Fatal(name, e)
		}
		if c.Flags().Lookup("height") == nil {
			t.Fatal("missing fixed-height query", name)
		}
	}
}

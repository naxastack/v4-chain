package btcinputvalidation

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	w "github.com/dydxprotocol/v4-chain/protocol/tools/btcinputvalidation/wiretypes/naxa/btc/validation/v1"
)

func TestPreparedControlDomain(t *testing.T) {
	if os.Getenv("D10_PREPARED_SCRIPTS") != "1" {
		t.Skip("explicit isolated fixture opt-in required")
	}
	root := "/home/peter/naxa-btc-scan-regtest-1/public"
	raw, err := os.ReadFile(filepath.Join(root, "bitcoin-genesis.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(raw)) != "0f9188f13cb7b2c71f2a335e3a4fc328bf5beb436012afca590b1a11466e2206" {
		t.Fatal("wrong fixture network")
	}
	genesis, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	for i, j := 0, len(genesis)-1; i < j; i, j = i+1, j-1 {
		genesis[i], genesis[j] = genesis[j], genesis[i]
	}
	payload := &w.ScriptSetPayload{BitcoinGenesis: genesis, Version: 1}
	owners := make(map[string]bool)
	for _, name := range []string{"alice", "bob", "internal"} {
		raw, err = os.ReadFile(filepath.Join(root, name+"-bitcoin.json"))
		if err != nil {
			t.Fatal(err)
		}
		var address struct {
			Address      string
			ScriptPubKey string
			IsMine       bool
		}
		if err := json.Unmarshal(raw, &address); err != nil {
			t.Fatal(err)
		}
		if !address.IsMine || !strings.HasPrefix(address.Address, "bcrt1") {
			t.Fatal("uncontrolled/non-regtest script")
		}
		script, err := hex.DecodeString(address.ScriptPubKey)
		if err != nil || len(script) != 22 || script[0] != 0 || script[1] != 20 {
			t.Fatal("expected test P2WPKH script")
		}
		payload.Scripts = append(payload.Scripts, script)
		if name != "internal" {
			raw, err = os.ReadFile(filepath.Join(root, name+"-account.json"))
			if err != nil {
				t.Fatal(err)
			}
			var owner struct{ Address string }
			if err := json.Unmarshal(raw, &owner); err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(owner.Address, "dydx1") || owners[owner.Address] {
				t.Fatal("invalid/duplicate prepared owner")
			}
			owners[owner.Address] = true
		}
	}
	body, err := Canonical(payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckCanonical(body, new(w.ScriptSetPayload)); err != nil {
		t.Fatal(err)
	}
	t.Logf("prepared_script_set_body=%x", body)
	t.Logf("prepared_script_set_digest=%x", digest("naxa/btc/phase1/scripts/v1", body))
	t.Log("Test-wallet control only: not a registered user binding, DKG/TSS or production custody proof")
}

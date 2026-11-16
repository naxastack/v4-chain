package bitcoin_test

import (
	"encoding/json"
	"testing"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
)

func TestT07PaymentBlockWithoutTxIndex(t *testing.T) {
	id := chainhash.Hash{1}
	for _, present := range []bool{true, false} {
		calls := 0
		block, err := t07PaymentBlock(func(args ...string) []byte {
			calls++
			if len(args) != 3 || args[0] != "getblock" || args[2] != "1" {
				t.Errorf("transaction index must not be required: %q", args)
				return nil
			}
			ids := []string{"coinbase"}
			if args[1] == "new-b" && present {
				ids = append(ids, id.String())
			}
			raw, _ := json.Marshal(map[string]any{"tx": ids})
			return raw
		}, []string{"new-a", "new-b"}, id)
		if present && (err != nil || block != "new-b") {
			t.Fatalf("confirmed payment not found: %q %v", block, err)
		}
		if !present && (err == nil || block != "") {
			t.Fatal("missing payment accepted")
		}
		if calls != 2 {
			t.Fatalf("wrong bounded block lookup count: %d", calls)
		}
	}
}

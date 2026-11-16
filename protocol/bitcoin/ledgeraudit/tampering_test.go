package ledgeraudit

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
)

// Rebuild the envelope digest: semantic checks must reject these internally
// inconsistent public records even when the transport checksum is correct.
func TestAuditRejectsSemanticTampering(t *testing.T) {
	for _, name := range []string{"summary", "escrow", "reserved", "negative", "noncanonical", "source-limit", "signed-budget"} {
		t.Run(name, func(t *testing.T) {
			state := "credited"
			if name == "escrow" {
				state = "locked"
			}
			if name == "signed-budget" {
				state = "settled"
			}
			im := accountingFixture(t, state)
			for key, row := range im.rows {
				switch {
				case name == "summary" && key == "bridge/"+issuance.Prefix+"summary":
					var v issuance.ReserveSummary
					if err := json.Unmarshal(row.Value, &v); err != nil {
						t.Fatal(err)
					}
					v.SupplySat++
					row.Value, _ = json.Marshal(v)
				case name == "escrow" && key == "bank/escrow/naxabtc":
					delete(im.rows, key)
					continue
				case name == "escrow" && key == "bank/alice/naxabtc":
					row.Value, _ = json.Marshal(Balance{"alice", "naxabtc", "10000"})
				case name == "reserved" && strings.HasPrefix(key, "position/"):
					var p Position
					if err := json.Unmarshal(row.Value, &p); err != nil {
						t.Fatal(err)
					}
					p.Reserved = "1001"
					row.Value, _ = json.Marshal(p)
				case (name == "negative" || name == "noncanonical") && key == "bank/alice/naxabtc":
					value := "-1"
					if name == "noncanonical" {
						value = "010000"
					}
					row.Value, _ = json.Marshal(Balance{"alice", "naxabtc", value})
				case name == "source-limit" && strings.HasPrefix(key, "bridge/"+issuance.Prefix+"source/"):
					var s issuance.Source
					if err := json.Unmarshal(row.Value, &s); err != nil {
						t.Fatal(err)
					}
					s.AmountSat = maxMoney + 1
					row.Value, _ = json.Marshal(s)
				case name == "signed-budget" && strings.HasPrefix(key, "bridge/"+redemption.Prefix+"signed/"):
					var s redemption.SignedWithdrawal
					if err := json.Unmarshal(row.Value, &s); err != nil {
						t.Fatal(err)
					}
					s.SignedTx = make([]byte, 8193)
					row.Value, _ = json.Marshal(s)
				}
				im.rows[key] = row
			}
			_, err := ReadAndAudit(bytes.NewReader(encodeImage(t, im)))
			if err == nil {
				t.Fatal("accepted rechecksummed semantic tampering")
			}
			if name == "escrow" && !strings.Contains(err.Error(), "escrow") {
				t.Fatal("wrong escrow failure", err)
			}
			if name == "signed-budget" && !strings.Contains(err.Error(), "budget") {
				t.Fatal("wrong transaction budget failure", err)
			}
		})
	}
}

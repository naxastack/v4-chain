package ledgeraudit

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
)

func TestAuditRejectsPaymentOutputMismatch(t *testing.T) {
	for _, mode := range []string{"payout-and-fee", "destination"} {
		t.Run(mode, func(t *testing.T) {
			im := accountingFixture(t, "settled")
			for key, row := range im.rows {
				if mode == "payout-and-fee" && strings.HasPrefix(key, "bridge/"+redemption.Prefix+"plan/") {
					var p redemption.Plan
					if err := json.Unmarshal(row.Value, &p); err != nil {
						t.Fatal(err)
					}
					p.ReceiveSat--
					p.FeeSat++
					row.Value, _ = json.Marshal(p)
					im.rows[key] = row
				}
				if mode == "destination" && strings.HasPrefix(key, "bridge/"+redemption.Prefix+"request/") {
					var r redemption.Request
					if err := json.Unmarshal(row.Value, &r); err != nil {
						t.Fatal(err)
					}
					r.Script = []byte{0x53}
					row.Value, _ = json.Marshal(r)
					im.rows[key] = row
				}
			}
			if _, err := ReadAndAudit(bytes.NewReader(encodeImage(t, im))); err == nil {
				t.Fatal("accepted a rechecksummed payment/output mismatch")
			}
		})
	}
}

package classification

import "testing"

// Prospective T02A payment contracts, run explicitly on the old baseline.
// Once old activation fields disappear, preserve the payment expectations and
// replace the fixture setup rather than treating compilation errors as success.
// Classification receives no registration-height or registration-fork gate.
func TestT02APaymentHeightsHaveNoRegistrationBoundary(t *testing.T) {
	for _, height := range []uint32{101, 102, 103} {
		tx, c := fixture()
		c.Position.Height = height
		c.TipHeight = uint32(height + 1)
		got, err := ClassifyTransaction(tx, c)
		if err != nil || !got.Outputs[0].EligibleForCreditChecks {
			t.Fatal(height, got, err)
		}
	}
}

func TestT02AConfirmationGateStillApplies(t *testing.T) {
	tx, c := fixture()
	c.TipHeight = c.Position.Height
	got, err := ClassifyTransaction(tx, c)
	if err != nil {
		t.Fatal(err)
	}
	if got.Outputs[0].EligibleForCreditChecks {
		t.Fatal("K-1 payment must remain ineligible")
	}
}

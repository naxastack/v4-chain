package runtime

import "testing"

func TestEmbeddedResourcesDoNotDisableOwnedLimits(t *testing.T) {
	if processBudgetExceeded(true, 10000, 10, 10000, 10, 1<<30) {
		t.Fatal("whole-node counters used as TSS hard budget")
	}
	if !processBudgetExceeded(false, 10000, 10, 10000, 10, 1<<30) {
		t.Fatal("standalone budget disabled")
	}
	for _, embedded := range []bool{false, true} {
		if !ownedBudgetExceeded(1, 0, 0, 0, 5000) || !ownedBudgetExceeded(0, 21, 0, 0, 5000) || !ownedBudgetExceeded(0, 0, 41, 0, 5000) || !ownedBudgetExceeded(0, 0, 0, 5001, 5000) {
			t.Fatal("owned limits disabled", embedded)
		}
	}
}

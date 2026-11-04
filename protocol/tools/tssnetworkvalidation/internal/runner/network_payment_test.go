package runner

import (
	"context"
	"os"
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
)

func TestRegtestRequiresExplicitAdmissionBeforeSideEffects(t *testing.T) {
	parent := t.TempDir()
	if _, e := RunNetworkRegtest(context.Background(), "not-a-binary", NetworkRegtestOptions{StateParent: parent}); e == nil {
		t.Fatal("implicit Core admission")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := RunNetworkRegtest(ctx, "not-a-binary", NetworkRegtestOptions{StateParent: parent, AllowRegtest: true}); e == nil {
		t.Fatal("cancelled start")
	}
	files, e := os.ReadDir(parent)
	if e != nil || len(files) != 0 {
		t.Fatal("invalid admission wrote state")
	}
}
func TestPaymentSignerSelectionIncludesNewMember(t *testing.T) {
	for _, required := range []uint16{2, 3, 4} {
		c := manifest.Committee{RequiredSigners: required, Members: []manifest.Member{{NodeID: "A", Slot: 1}, {NodeID: "B", Slot: 2}, {NodeID: "C", Slot: 3}, {NodeID: "J001", Slot: 4}}}
		for i := 0; i < 10; i++ {
			s := paymentSigners(c, i)
			if len(s) != int(required) || s[len(s)-1] != 4 {
				t.Fatal("new member not exercised")
			}
			for j, v := range s {
				if v < 1 || v > 4 || j > 0 && s[j-1] >= v {
					t.Fatal("bad exact subset")
				}
			}
		}
	}
}

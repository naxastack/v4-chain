package keeper

import "testing"

func TestTSSAuthorizationMessageRejectsNil(t *testing.T) {
	ctx, k := fixture(t)
	if _, e := NewMsgServerImpl(k).AuthorizeTSSCeremony(ctx, nil); e == nil {
		t.Fatal("nil authorization accepted")
	}
}

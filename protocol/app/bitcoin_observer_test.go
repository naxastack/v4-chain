package app_test

import (
	"testing"

	testapp "github.com/dydxprotocol/v4-chain/protocol/testutil/app"
	"github.com/stretchr/testify/require"
)

func TestBitcoinObserverDefaultDisabledAndOrderedClose(t *testing.T) {
	a := testapp.NewTestAppBuilder(t).Build()
	a.InitChain()
	require.Equal(t, "disabled", a.App.BitcoinObserverStatus().Phase)
	require.False(t, a.App.BitcoinObserverStatus().Running)
	require.NoError(t, a.App.Close())
	require.NoError(t, a.App.Close())
	require.True(t, a.App.BitcoinObserverStatus().Stopped)
}

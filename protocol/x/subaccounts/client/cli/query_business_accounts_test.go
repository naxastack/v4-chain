package cli

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestBusinessAccountsCommand(t *testing.T) {
	requireCommandNames(t, GetQueryCmd("subaccounts"), "business-accounts")
	cmd := CmdQueryBusinessAccounts()
	require.Error(t, cmd.ValidateArgs(nil))
	require.NoError(t, cmd.ValidateArgs([]string{"owner"}))
	require.Error(t, cmd.ValidateArgs([]string{"owner", "extra"}))
}

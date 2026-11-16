package tss

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/keeper"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/spf13/cobra"
	"strconv"
)

// InitNode explicitly creates fresh per-node identity and encrypted auth state.
// It never creates wallet shares, starts DKG or overwrites an existing identity.
func InitNode(home, chain string, wallet []byte, node string, slot uint32, address string) (types.TSSMember, error) {
	var out types.TSSMember
	if chain == "" || len(chain) > 128 || len(wallet) != 32 || bytes.Equal(wallet, make([]byte, 32)) || len(node) == 0 || len(node) > 32 || slot < 1 || slot > 4 {
		return out, errors.New("invalid TSS initialization binding")
	}
	for _, r := range node {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return out, errors.New("invalid TSS node id")
		}
	}
	if e := manifest.ValidateAddress(address); e != nil {
		return out, e
	}
	id, e := store.InitIdentity(home)
	if e != nil {
		return out, e
	}
	keys, e := keystore.Open(home)
	if e != nil {
		return out, e
	}
	auth, e := keys.InitAuth(keeper.TSSNetworkID(chain, chaincfg.RegressionNetParams.GenesisHash[:], wallet), node, id)
	closeErr := keys.Close()
	if e != nil || closeErr != nil {
		return out, errors.Join(e, closeErr)
	}
	return types.TSSMember{NodeId: node, Slot: slot, PeerId: auth.PeerID, IdentityPublic: append([]byte(nil), auth.IdentityPublic[:]...), DkgAuthPublic: append([]byte(nil), auth.AuthPublic[:]...), DkgAuthSignature: append([]byte(nil), auth.Signature[:]...), Addresses: []string{address}}, nil
}

func InitCommand() *cobra.Command {
	return &cobra.Command{Use: "init-tss-node [directory] [chain-id] [wallet-id-hex] [node-id] [slot] [listen-address]", Short: "Create fresh local TSS identity/auth keys and print public registration material", Args: cobra.ExactArgs(6), RunE: func(cmd *cobra.Command, args []string) error {
		if len(args[2]) != 64 {
			return errors.New("wallet id must be 32 bytes")
		}
		wallet, e := hex.DecodeString(args[2])
		if e != nil {
			return e
		}
		slot, e := strconv.ParseUint(args[4], 10, 32)
		if e != nil {
			return e
		}
		member, e := InitNode(args[0], args[1], wallet, args[3], uint32(slot), args[5])
		if e != nil {
			return e
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(member)
	}}
}

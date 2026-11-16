package types

import (
	"bytes"
	"errors"
	"github.com/btcsuite/btcd/chaincfg"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"strconv"
	"strings"
)

// Validate checks bounded public structure. Curve points, identity/PeerID
// correspondence and certificate authorization require the core verifier.
func (c TSSCommittee) Validate() error {
	if c.Version == 0 || len(c.WalletId) != 32 || bytes.Equal(c.WalletId, make([]byte, 32)) || !bytes.Equal(c.BitcoinGenesis, chaincfg.RegressionNetParams.GenesisHash[:]) || c.Algorithm != "secp256k1-schnorr" || len(c.Members) < 3 || len(c.Members) > 4 || c.RequiredSigners < 2 || int(c.RequiredSigners) > len(c.Members) {
		return errors.New("invalid TSS committee")
	}
	switch c.Status {
	case "Uninitialized":
		if c.Epoch != 0 || len(c.RootId) != 0 {
			return errors.New("initial TSS root already bound")
		}
	case "Candidate", "Active":
		if c.Epoch == 0 || len(c.RootId) != 32 || bytes.Equal(c.RootId, make([]byte, 32)) {
			return errors.New("missing active TSS root")
		}
	default:
		return errors.New("unsupported TSS committee state")
	}
	seen := map[string]bool{}
	for i, m := range c.Members {
		if m.Slot != uint32(i+1) || len(m.NodeId) == 0 || len(m.NodeId) > 32 || len(m.PeerId) == 0 || len(m.PeerId) > 128 || len(m.IdentityPublic) != 32 || len(m.DkgAuthPublic) != 33 || len(m.Addresses) != 1 {
			return errors.New("invalid TSS member")
		}
		for _, k := range []string{"node:" + m.NodeId, "peer:" + m.PeerId, "identity:" + string(m.IdentityPublic), "auth:" + string(m.DkgAuthPublic)} {
			if seen[k] {
				return errors.New("duplicate TSS identity")
			}
			seen[k] = true
		}
		a := m.Addresses[0]
		prefix := "/ip4/127.0.0.1/tcp/"
		if !strings.HasPrefix(a, prefix) {
			return errors.New("TSS address outside admitted loopback scope")
		}
		p, e := strconv.Atoi(strings.TrimPrefix(a, prefix))
		if e != nil || p < 1 || p > 65535 || strconv.Itoa(p) != strings.TrimPrefix(a, prefix) {
			return errors.New("invalid TSS port")
		}
	}
	return nil
}
func (m MsgProposeTSSConfig) ValidateBasic() error {
	if _, e := sdk.AccAddressFromBech32(m.Authority); e != nil {
		return e
	}
	if m.Committee == nil {
		return errors.New("missing TSS committee")
	}
	if e := m.Committee.Validate(); e != nil {
		return e
	}
	if m.ExpectedVersion == ^uint64(0) || m.Committee.Version != m.ExpectedVersion+1 {
		return errors.New("invalid TSS configuration version")
	}
	return nil
}
func (m MsgSubmitTSSActivation) ValidateBasic() error {
	if _, e := sdk.AccAddressFromBech32(m.Sender); e != nil {
		return e
	}
	if len(m.TaskId) != 32 || bytes.Equal(m.TaskId, make([]byte, 32)) || len(m.Certificate) == 0 || len(m.Certificate) > 65536 {
		return errors.New("invalid TSS activation request")
	}
	return nil
}

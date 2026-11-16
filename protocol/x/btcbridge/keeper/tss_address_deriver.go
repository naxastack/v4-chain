package keeper

import (
	"errors"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	public "github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
)

// TSSPublicAddressDeriver adapts the already admitted shared public derivation.
// It reads no local key store, starts no SDK session and owns no private share.
type TSSPublicAddressDeriver struct{}

func (TSSPublicAddressDeriver) Derive(root registry.AddressRoot, path []uint32) ([]byte, error) {
	if len(root.Point) != 33 || len(root.ChainCode) != 32 || len(path) != 2 || path[0] != 0 || path[1] >= 1<<31 {
		return nil, registry.ErrEvidence
	}
	var r public.PublicRoot
	copy(r.Point[:], root.Point)
	copy(r.ChainCode[:], root.ChainCode)
	plan, err := public.DerivePath(r, path)
	if err != nil {
		var child *public.DerivationError
		if errors.Is(err, public.ErrInvalidChild) && errors.As(err, &child) && child.Step == 1 {
			return nil, errors.Join(registry.ErrInvalidIndexCandidate, err)
		}
		return nil, err
	}
	out, err := public.BuildOutput(plan)
	if err != nil {
		if errors.Is(err, public.ErrInvalidOutputTweak) {
			return nil, errors.Join(registry.ErrInvalidIndexCandidate, err)
		}
		return nil, err
	}
	return out.Script, nil
}

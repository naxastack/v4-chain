package ports

import (
	"context"
	"errors"
)

// CommittedCommittee is an owned public projection, not a proof of authorization.
// An adapter must supply it from committed state, never an in-flight SDK cache.
// Transport identities and task authorization are validated separately.
type CommittedCommittee struct {
	Uninitialized   bool
	ChainID         string
	Height          uint64
	BlockID         [32]byte
	Version, Epoch  uint64
	Algorithm       string
	Members         []string
	RequiredSigners uint16
}

// MembershipProvider must return an owned immutable view of committed state.
type MembershipProvider interface {
	CommittedView(context.Context) (CommittedCommittee, error)
}

func (v CommittedCommittee) Clone() CommittedCommittee {
	v.Members = append([]string(nil), v.Members...)
	return v
}

// Validate checks the initial D19 structural boundary, not governance approval.
// Larger committees require separate runtime admission and resource evidence.
func (v CommittedCommittee) Validate() error {
	if v.ChainID == "" || len(v.ChainID) > 128 || v.Height == 0 || v.BlockID == ([32]byte{}) || v.Version == 0 || (v.Uninitialized && v.Epoch != 0) || (!v.Uninitialized && v.Epoch == 0) || v.Algorithm != "secp256k1-schnorr" || len(v.Members) < 3 || len(v.Members) > 4 || v.RequiredSigners == 0 || int(v.RequiredSigners) > len(v.Members) {
		return errors.New("invalid committed TSS committee")
	}
	seen := make(map[string]bool, len(v.Members))
	for _, id := range v.Members {
		if len(id) == 0 || len(id) > 32 || seen[id] {
			return errors.New("invalid committed TSS member")
		}
		seen[id] = true
	}
	return nil
}

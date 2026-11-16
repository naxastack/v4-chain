package types

import (
	"bytes"
	"errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

// ValidateAuthorization checks the submitted request before any keeper-assigned
// sequence or execution result exists. Manifest cryptographic binding is checked
// separately by the core adapter, not by treating opaque bytes as authorization.
func (t TSSCeremony) ValidateAuthorization() error {
	if t.RecoveryFromHeight != 0 || t.RecoveryUntilHeight != 0 || len(t.RecoveryCertificate) != 0 || t.RecoveryPriorStatus != "" {
		return errors.New("caller supplied TSS recovery state")
	}
	nonzero := func(b []byte) bool { return len(b) == 32 && !bytes.Equal(b, make([]byte, 32)) }
	if !nonzero(t.TaskId) || !nonzero(t.SessionId) || !nonzero(t.WalletId) || t.Next == nil {
		return errors.New("missing TSS task binding")
	}
	if e := t.Next.Validate(); e != nil {
		return e
	}
	if !bytes.Equal(t.WalletId, t.Next.WalletId) || t.OldVersion == ^uint64(0) || t.Next.Version != t.OldVersion+1 {
		return errors.New("invalid TSS task configuration")
	}
	if t.Operation != "DKG" && t.Operation != "Refresh" && t.Operation != "Reshare" {
		return errors.New("unsupported TSS ceremony")
	}
	if (t.Operation == "DKG") != (t.OldVersion == 0) || ((t.Operation == "DKG") != (t.Next.Status == "Uninitialized")) {
		return errors.New("invalid initial TSS ceremony")
	}
	if len(t.Manifest) == 0 || len(t.Manifest) > 65536 || t.ValidFromHeight == 0 || t.ValidUntilHeight < t.ValidFromHeight {
		return errors.New("invalid TSS task limits")
	}
	if t.Sequence != 0 || t.Status != "" || len(t.ActivationCertificate) != 0 || len(t.PriorTaskId) != 0 {
		return errors.New("caller supplied TSS execution state")
	}
	return nil
}
func (m MsgAuthorizeTSSCeremony) ValidateBasic() error {
	if _, e := sdk.AccAddressFromBech32(m.Authority); e != nil {
		return e
	}
	if m.Task == nil {
		return errors.New("missing TSS task")
	}
	return m.Task.ValidateAuthorization()
}

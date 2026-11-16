package tss

import (
	"bytes"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"

	core "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

// activateLocalShare finishes a committed ceremony from the original certificate
// and the share already stored on this node. It never starts an SDK session.
// A missing share or a conflicting certificate stays unresolved for an operator;
// those outcomes are not reported as transient poll failures.
var ErrLocalRecoveryRequired = errors.New("local TSS activation requires recovery")

func activateLocalShare(home string, task types.TSSCeremony) (retErr error) {
	if task.Status != "Active" {
		return nil
	}
	if len(task.ActivationCertificate) == 0 || len(task.ActivationCertificate) > 65536 || len(task.TaskId) != 32 {
		return errors.Join(ErrLocalRecoveryRequired, core.ErrProtocol)
	}
	if task.Operation != "DKG" && task.Operation != "Refresh" && task.Operation != "Reshare" {
		return errors.Join(ErrLocalRecoveryRequired, core.ErrOperationNotImplemented)
	}
	prepared := filepath.Join(home, "prepared-"+hex.EncodeToString(task.TaskId)+".public")
	raw, e := store.ReadPublic(prepared, 65536)
	if e == nil && !bytes.Equal(raw, task.ActivationCertificate) {
		return errors.Join(ErrLocalRecoveryRequired, core.ErrConflict)
	}
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	keys, e := keystore.Open(home)
	if e != nil {
		return e
	}
	defer func() { retErr = errors.Join(retErr, keys.Close()) }()
	if task.Operation == "DKG" {
		cert, e := dkg.DecodeActivation(task.ActivationCertificate)
		if e != nil {
			return errors.Join(ErrLocalRecoveryRequired, core.ErrProtocol)
		}
		// Before any maintenance, Activate must re-authenticate the sealed root
		// candidate even when its public state already says Active.
		if status, err := keys.CurrentStatus(cert.Root.RootID); err == nil && len(status.History.Steps) > 0 {
			if _, err = status.History.Canonical(); err == nil {
				if original, err := status.History.Initial.Canonical(); err == nil && bytes.Equal(original, task.ActivationCertificate) {
					return nil
				}
			}
		}
		if e = keys.Activate(cert); e != nil {
			return errors.Join(ErrLocalRecoveryRequired, e)
		}
		return nil
	}
	var cert maintenance.Certificate
	if e = maintenance.Decode(task.ActivationCertificate, &cert, maintenance.MaxCertificateBytes); e != nil {
		return errors.Join(ErrLocalRecoveryRequired, core.ErrProtocol)
	}
	if status, err := keys.CurrentStatus(cert.Next.RootID); err == nil {
		if _, err = status.History.Canonical(); err == nil {
			for _, step := range status.History.Steps {
				if original, err := step.Canonical(); err == nil && bytes.Equal(original, task.ActivationCertificate) {
					return nil
				}
			}
		}
	}
	if e = keys.ActivateEpoch(cert); e != nil {
		return errors.Join(ErrLocalRecoveryRequired, e)
	}
	return nil
}

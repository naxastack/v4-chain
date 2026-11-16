package tss

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	tsscore "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	core "github.com/dydxprotocol/v4-chain/protocol/tss/runtime"
	"github.com/dydxprotocol/v4-chain/protocol/tss/service"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/keeper"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"os"
	"path/filepath"
	"time"
)

type StateReader interface {
	State(context.Context, uint64, []byte, int64) (*types.QueryTSSStateResponse, error)
}
type ProtocolRunner struct {
	Config Config
	State  StateReader
}

func (r *ProtocolRunner) Verify(ctx context.Context, request service.Request) error {
	return r.verifyTask(ctx, request, false)
}

// PrepareExecution runs once under the serial scheduler, before reservation.
func (r *ProtocolRunner) PrepareExecution(ctx context.Context, request service.Request) error {
	return r.verifyTask(ctx, request, true)
}

func (r *ProtocolRunner) verifyTask(ctx context.Context, request service.Request, prepare bool) error {
	var task types.TSSCeremony
	if e := task.Unmarshal(request.Payload); e != nil {
		return e
	}
	if !bytes.Equal(task.TaskId, request.ID[:]) {
		return errors.New("TSS request/task mismatch")
	}
	state, e := r.State.State(ctx, 0, task.TaskId, 0)
	if e != nil {
		return e
	}
	if len(state.Tasks) != 1 {
		return errors.New("missing committed TSS authorization")
	}
	live := state.Tasks[0]
	if live.Status != "Authorized" || state.Height < 1 || uint64(state.Height) < live.ValidFromHeight || uint64(state.Height) > live.ValidUntilHeight || !bytes.Equal(live.Manifest, task.Manifest) || live.Attempt != task.Attempt || !bytes.Equal(live.SessionId, task.SessionId) {
		return errors.New("TSS authorization no longer executable")
	}
	live.Sequence = 0
	live.Status = ""
	live.ActivationCertificate = nil
	if e = keeper.VerifyTSSManifest(r.Config.ChainID, live); e != nil {
		return e
	}
	m, e := manifest.Decode(live.Manifest)
	if e != nil {
		return e
	}
	if m.Operation != request.Operation {
		return errors.New("TSS request operation mismatch")
	}
	if _, ok := m.Slot(r.Config.Node); !ok {
		return errors.New("local node not in TSS task")
	}
	if prepare {
		return r.verifyLocalMaintenance(live, m)
	}
	return nil
}

// Readiness is checked before the durable runner reserves an SDK session. A
// lagging old dealer must first reconcile committed epochs, not consume the new
// session in an execution that cannot yet load its required share.
func (r *ProtocolRunner) verifyLocalMaintenance(task types.TSSCeremony, m manifest.Manifest) (retErr error) {
	if m.Operation == manifest.DKG {
		return nil
	}
	dealer := false
	for _, role := range m.Participants {
		if role.NodeID == r.Config.Node {
			dealer = role.OldDealer
		}
	}
	if !dealer {
		return nil
	}
	if task.Next == nil || len(task.Next.RootId) != 32 {
		return ErrLocalRecoveryRequired
	}
	var root [32]byte
	copy(root[:], task.Next.RootId)
	keys, e := keystore.Open(r.Config.Home)
	if e != nil {
		return errors.Join(ErrLocalRecoveryRequired, e)
	}
	defer func() {
		if e := keys.Close(); e != nil {
			retErr = errors.Join(retErr, ErrLocalRecoveryRequired, e)
		}
	}()
	status, e := keys.CurrentStatus(root)
	if e != nil {
		return errors.Join(ErrLocalRecoveryRequired, e)
	}
	current, e := status.History.Current()
	if e != nil {
		return errors.Join(ErrLocalRecoveryRequired, e)
	}
	a, ae := json.Marshal(current.Committee)
	b, be := json.Marshal(m.Old)
	if ae != nil || be != nil || status.State != "active" || status.Blocked || current.RootID != root || current.NetworkID != m.NetworkID || current.Epoch != m.OldEpoch || !bytes.Equal(current.RootPoint[:], m.RootPoint) || !bytes.Equal(current.ChainCode[:], m.ChainCode) || !bytes.Equal(a, b) {
		return ErrLocalRecoveryRequired
	}
	return nil
}

func (r *ProtocolRunner) gate(task types.TSSCeremony) core.ActivationGate {
	return func(ctx context.Context, cert []byte) error {
		path := filepath.Join(r.Config.Home, "prepared-"+hex.EncodeToString(task.TaskId)+".public")
		old, e := store.ReadPublic(path, 65536)
		if errors.Is(e, os.ErrNotExist) {
			if e = store.WritePublicExclusive(path, cert); e != nil {
				return e
			}
		} else if e != nil {
			return e
		} else if !bytes.Equal(old, cert) {
			return errors.New("conflicting local TSS preparation")
		}
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			state, e := r.State.State(ctx, 0, task.TaskId, 0)
			if e == nil && len(state.Tasks) == 1 {
				live := state.Tasks[0]
				if live.Status == "Active" {
					if !bytes.Equal(live.ActivationCertificate, cert) {
						return errors.New("committed TSS certificate conflict")
					}
					return nil
				}
				if live.Status != "Authorized" || uint64(state.Height) > live.ValidUntilHeight {
					return errors.New("TSS activation authorization ended")
				}
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
			}
		}
	}
}

func (r *ProtocolRunner) history(ctx context.Context, wallet []byte, until uint64) (maintenance.History, error) {
	var history maintenance.History
	var after uint64
	var height int64
	for {
		page, e := r.State.State(ctx, after, nil, height)
		if e != nil {
			return history, e
		}
		height = page.Height
		for _, t := range page.Tasks {
			if !bytes.Equal(t.WalletId, wallet) || t.Status != "Active" || t.Next == nil || t.Next.Version > until {
				continue
			}
			if t.Operation == "DKG" {
				c, e := dkg.DecodeActivation(t.ActivationCertificate)
				if e != nil {
					return history, e
				}
				history.Initial = c
			} else {
				var c maintenance.Certificate
				if e := maintenance.Decode(t.ActivationCertificate, &c, maintenance.MaxCertificateBytes); e != nil {
					return history, e
				}
				history.Steps = append(history.Steps, c)
			}
		}
		if page.NextSequence == 0 || page.NextSequence >= page.LastSequence {
			break
		}
		if page.NextSequence <= after {
			return history, errors.New("TSS history cursor did not advance")
		}
		after = page.NextSequence
	}
	_, e := history.Canonical()
	return history, e
}

func (r *ProtocolRunner) Run(ctx context.Context, request service.Request) (retErr error) {
	stage := "authorization"
	defer func() {
		if retErr == nil {
			return
		}
		code := "protocol"
		var maintenanceStage *core.MaintenanceStageError
		if errors.As(retErr, &maintenanceStage) {
			stage = "maintenance-" + maintenanceStage.Stage
		}
		for _, item := range []struct {
			err  error
			code string
		}{{context.Canceled, "cancelled"}, {context.DeadlineExceeded, "deadline"}, {tsscore.ErrAuth, "authorization"}, {tsscore.ErrConfig, "configuration"}, {tsscore.ErrConflict, "conflict"}, {tsscore.ErrReplay, "replay"}, {tsscore.ErrResource, "resource"}, {tsscore.ErrIO, "storage"}} {
			if errors.Is(retErr, item.err) {
				code = item.code
				break
			}
		}
		raw, _ := json.Marshal(struct{ Stage, Code string }{stage, code})
		// Diagnostics cannot authorize replay or replace the original error.
		_ = store.WritePublicExclusive(filepath.Join(r.Config.Home, "failure-"+hex.EncodeToString(request.ID[:])+".public"), raw)
	}()
	if e := r.Verify(ctx, request); e != nil {
		return e
	}
	var task types.TSSCeremony
	if e := task.Unmarshal(request.Payload); e != nil {
		return e
	}
	m, e := manifest.Decode(task.Manifest)
	if e != nil {
		return e
	}
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	if m.Operation == manifest.DKG {
		stage = "dkg-construction"
		var auth []dkg.AuthDescriptor
		for _, member := range task.Next.Members {
			a := dkg.AuthDescriptor{Version: 1, NetworkID: m.NetworkID, NodeID: member.NodeId, PeerID: member.PeerId}
			copy(a.IdentityPublic[:], member.IdentityPublic)
			copy(a.AuthPublic[:], member.DkgAuthPublic)
			copy(a.Signature[:], member.DkgAuthSignature)
			auth = append(auth, a)
		}
		worker, e := core.NewEmbeddedDKGWorker(r.Config.Home, r.Config.Node, m, auth, r.gate(task))
		if e != nil {
			return e
		}
		stage = "dkg-execution"
		summary, err := worker.Run(child, func(core.DKGSummary) error { cancel(); return nil })
		if err != nil {
			return err
		}
		return r.persistResources(request.ID, summary.Resources)
	}
	stage = "maintenance-history"
	history, e := r.history(ctx, task.WalletId, task.OldVersion)
	if e != nil {
		return e
	}
	stage = "maintenance-construction"
	worker, e := core.NewEmbeddedMaintenanceWorker(r.Config.Home, r.Config.Node, m, history, r.gate(task))
	if e != nil {
		return e
	}
	stage = "maintenance-execution"
	summary, err := worker.Run(child, func(core.MaintenanceSummary) error { cancel(); return nil })
	if err != nil {
		return err
	}
	return r.persistResources(request.ID, summary.Resources)
}

// Persist only the core's public counters, after owned resources were closed.
// Secret configurations, SDK messages and wrapping keys are never serialized.
func (r *ProtocolRunner) persistResources(id [32]byte, summary core.PublicSummary) error {
	raw, e := json.Marshal(summary)
	if e != nil {
		return e
	}
	if len(raw) > 65536 {
		return errors.New("oversize TSS resource summary")
	}
	return store.WritePublicExclusive(filepath.Join(r.Config.Home, "resources-"+hex.EncodeToString(id[:])+".public"), raw)
}

package tss

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	core "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/authorization"
	btc "github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	worker "github.com/dydxprotocol/v4-chain/protocol/tss/runtime"
	"github.com/dydxprotocol/v4-chain/protocol/tss/service"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"os"
	"path/filepath"
	"time"
)

type signingJob struct {
	RequestID, PermitID [32]byte
	Attempt             uint32
}
type SigningRunner struct {
	Config    Config
	State     authorization.Reader
	watermark *authorization.Watermark
}

func signingJobID(q signingJob) [32]byte {
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], q.Attempt)
	b := append([]byte("naxa/tss/withdrawal/job/v1"), q.PermitID[:]...)
	return sha256.Sum256(append(b, n[:]...))
}
func decodeSigningJob(r service.Request) (signingJob, error) {
	var q signingJob
	if r.Operation != manifest.Sign || len(r.Payload) > 512 {
		return q, core.ErrAuth
	}
	d := json.NewDecoder(bytes.NewReader(r.Payload))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil {
		return q, core.ErrAuth
	}
	raw, _ := json.Marshal(q)
	if !bytes.Equal(raw, r.Payload) || q.RequestID == ([32]byte{}) || q.PermitID == ([32]byte{}) || q.Attempt < 1 || q.Attempt > 3 || r.ID != signingJobID(q) {
		return q, core.ErrAuth
	}
	return q, nil
}
func (r *SigningRunner) committed(ctx context.Context, query authorization.Query) (authorization.View, error) {
	if !r.Config.Enabled || !r.Config.SigningEnabled || r.Config.GenesisID == ([32]byte{}) || r.State == nil {
		return authorization.View{}, core.ErrAuth
	}
	v, e := r.State.ReadCommitted(ctx, query)
	if e != nil {
		return v, e
	}
	if v.ChainID != r.Config.ChainID || v.Genesis != r.Config.GenesisID || v.Height < 1 || v.CommitID == ([32]byte{}) {
		return v, core.ErrAuth
	}
	if r.watermark != nil {
		if e = r.watermark.Check(v); e != nil {
			return v, e
		}
	}
	return v, nil
}
func (r *SigningRunner) read(ctx context.Context, q signingJob) (authorization.View, error) {
	v, e := r.committed(ctx, authorization.Query{RequestID: q.RequestID})
	if e != nil {
		return v, e
	}
	if !v.Executable || v.Permit.ID != q.PermitID || v.Permit.RequestID != q.RequestID || v.Attempt.Number != q.Attempt || v.Attempt.NotAfterHeight <= uint64(v.Height) || v.Attempt.AuthorizedHeight > uint64(v.Height) || redemption.ValidateAttempt(v.Contract, v.Permit, v.Attempt) != nil {
		return v, core.ErrAuth
	}

	if _, e = maintenance.Digest(v.Public); e != nil {
		return v, e
	}
	if v.Public.RootID != v.Permit.RootID || v.Public.Epoch != v.Permit.Epoch || v.Public.Required != v.Permit.RequiredSigners {
		return v, core.ErrAuth
	}
	// Public root must match the same approved contract's committee and Bitcoin
	// domain; the host already checked this against the committed certificate.
	found := false
	for _, slot := range v.Attempt.Signers {
		for _, m := range v.Public.Committee.Members {
			if m.Slot == slot && m.NodeID == r.Config.Node {
				found = true
			}
		}
	}
	if !found {
		return v, core.ErrAuth
	}
	return v, nil
}
func (r *SigningRunner) Verify(ctx context.Context, request service.Request) error {
	q, e := decodeSigningJob(request)
	if e != nil {
		return e
	}
	_, e = r.read(ctx, q)
	return e
}
func (r *SigningRunner) PrepareExecution(ctx context.Context, request service.Request) (retErr error) {
	q, e := decodeSigningJob(request)
	if e != nil {
		return e
	}
	v, e := r.read(ctx, q)
	if e != nil {
		return e
	}
	keys, e := keystore.Open(r.Config.Home)
	if e != nil {
		return e
	}
	defer func() { retErr = errors.Join(retErr, keys.Close()) }()
	history, _, e := keys.LoadCurrent(v.Permit.RootID, r.Config.Node)
	if e != nil {
		return ErrLocalRecoveryRequired
	}
	p, e := history.Current()
	if e != nil {
		return e
	}
	if p.Epoch != v.Permit.Epoch || p.RootPoint != v.Public.RootPoint || p.ChainCode != v.Public.ChainCode {
		return ErrLocalRecoveryRequired
	}
	needed := 0
	for i := range v.Contract.Plan.Inputs {
		sig, e := store.ReadPublic(inputSignaturePath(r.Config.Home, v.Permit.ID, i), 64)
		if e == nil {
			if e = verifyInputSignature(v, i, sig); e != nil {
				return e
			}
		} else if errors.Is(e, os.ErrNotExist) {
			needed++
		} else {
			return e
		}
	}
	return keys.CheckSignCapacity(needed)
}
func makeSigningManifest(v authorization.View, index int) (manifest.Manifest, error) {
	m := manifest.Manifest{Version: 1, NetworkID: v.Public.NetworkID, SessionID: v.Attempt.SessionIDs[index], Operation: manifest.Sign, Attempt: uint64(v.Attempt.Number), Old: v.Public.Committee, Next: v.Public.Committee, OldEpoch: v.Permit.Epoch, NextEpoch: v.Permit.Epoch, RootPoint: bytes.Clone(v.Public.RootPoint[:]), ChainCode: bytes.Clone(v.Public.ChainCode[:]), Signers: append([]uint16(nil), v.Attempt.Signers...), Path: append([]uint32(nil), v.Contract.Plan.Inputs[index].Path...), ProtocolVersion: core.TransportProtocolID, Limits: manifest.DefaultLimits()}
	for _, slot := range m.Signers {
		found := false
		for _, member := range m.Old.Members {
			if member.Slot == slot {
				m.Participants = append(m.Participants, manifest.RoleMember{RouteSlot: uint16(len(m.Participants) + 1), NodeID: member.NodeID, OldSlot: slot, OldDealer: true})
				found = true
				break
			}
		}
		if !found {
			return m, core.ErrAuth
		}
	}
	var e error
	m.Payment, e = btc.EncodePaymentV2(btc.PaymentV2{Version: 2, Contract: v.Contract, Permit: v.Permit, Attempt: v.Attempt, InputIndex: uint32(index)})
	if e != nil {
		return m, e
	}
	h, e := redemption.InputDigest(v.Contract, uint32(index))
	if e != nil {
		return m, e
	}
	m.MessageDigest = bytes.Clone(h[:])
	return m, m.ValidateTransport()
}
func inputSignaturePath(home string, permit [32]byte, index int) string {
	return filepath.Join(home, fmt.Sprintf("withdrawal-%x-input-%02d.public", permit, index))
}
func SigningResultPath(home string, permit [32]byte) string {
	return filepath.Join(home, "withdrawal-"+hex.EncodeToString(permit[:])+".signed")
}
func verifyInputSignature(v authorization.View, index int, sig []byte) error {
	if len(sig) != 64 {
		return core.ErrAuth
	}
	h, e := redemption.InputDigest(v.Contract, uint32(index))
	if e != nil {
		return e
	}
	parsed, e := schnorr.ParseSignature(sig)
	if e != nil {
		return e
	}
	pub, e := schnorr.ParsePubKey(v.Contract.Plan.Inputs[index].Script[2:])
	if e != nil || !parsed.Verify(h[:], pub) {
		return core.ErrAuth
	}
	return nil
}
func (r *SigningRunner) Run(ctx context.Context, request service.Request) (retErr error) {
	step := "preflight"
	input := -1
	defer func() {
		if retErr == nil {
			return
		}
		code := "protocol"
		for _, v := range []struct {
			e    error
			name string
		}{{context.Canceled, "cancelled"}, {context.DeadlineExceeded, "timeout"}, {core.ErrAuth, "authorization"}, {core.ErrReplay, "replay"}, {core.ErrResource, "resource"}, {authorization.ErrUnavailable, "committed_state"}} {
			if errors.Is(retErr, v.e) {
				code = v.name
				break
			}
		}
		var at interface{ PublicSigningStage() string }
		if errors.As(retErr, &at) {
			step = at.PublicSigningStage()
		}
		raw, _ := json.Marshal(struct {
			Stage, Code, Step string
			Input             int
		}{"withdrawal-signing", code, step, input})
		_ = store.WritePublicExclusive(filepath.Join(r.Config.Home, fmt.Sprintf("failure-%x.public", request.ID)), raw)
	}()

	q, e := decodeSigningJob(request)
	if e != nil {
		return e
	}
	v, e := r.read(ctx, q)
	if e != nil {
		return e
	}
	signatures := make([][]byte, len(v.Contract.Plan.Inputs))
	for i := range signatures {
		input = i
		step = "committed_input"
		if _, e = r.read(ctx, q); e != nil {
			return e
		}
		path := inputSignaturePath(r.Config.Home, q.PermitID, i)
		sig, e := store.ReadPublic(path, 64)
		if e == nil {
			if e = verifyInputSignature(v, i, sig); e != nil {
				return e
			}
			signatures[i] = sig
			continue
		}
		if !errors.Is(e, os.ErrNotExist) {
			return e
		}
		m, e := makeSigningManifest(v, i)
		if e != nil {
			return e
		}
		gate := func(c context.Context, actual manifest.Manifest, root [32]byte) error {
			live, e := r.read(c, q)
			if e != nil {
				return e
			}
			expected, e := makeSigningManifest(live, i)
			if e != nil {
				return e
			}
			a, e := actual.Digest()
			if e != nil {
				return e
			}
			b, e := expected.Digest()
			if e != nil {
				return e
			}
			if a != b || root != live.Permit.RootID {
				return core.ErrAuth
			}
			return nil
		}
		step = "worker_create"
		w, e := worker.NewEmbeddedSigningWorker(r.Config.Home, r.Config.Node, m, v.Permit.RootID, gate)
		if e != nil {
			return e
		}
		child, cancel := context.WithTimeout(ctx, time.Minute)
		monitorDone := make(chan struct{})
		monitorError := make(chan error, 1)
		go func() {
			defer close(monitorDone)
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-child.Done():
					return
				case <-ticker.C:
					if _, e := r.read(child, q); e != nil {
						if child.Err() == nil {
							monitorError <- e
							cancel()
						}
						return
					}
				}
			}
		}()
		step = "worker_run"
		summary, runErr := w.Run(child, func(summary worker.SigningSummary) error {
			if e := verifyInputSignature(v, i, summary.Signature); e != nil {
				return e
			}
			if e := store.WritePublicExclusive(path, summary.Signature); e != nil {
				return e
			}
			signatures[i] = bytes.Clone(summary.Signature)
			cancel()
			return nil
		})
		cancel()
		<-monitorDone
		select {
		case monitorErr := <-monitorError:
			runErr = errors.Join(runErr, monitorErr)
		default:
		}
		if runErr != nil {
			return runErr
		}
		resourceRaw, e := json.Marshal(summary.Resources)
		if e != nil {
			return e
		}
		resourcePath := filepath.Join(r.Config.Home, fmt.Sprintf("withdrawal-%x-attempt-%d-input-%02d-resources.public", q.PermitID, q.Attempt, i))
		if e = store.WritePublicExclusive(resourcePath, resourceRaw); e != nil {
			return e
		}
		if len(signatures[i]) != 64 {
			return core.ErrProtocol
		}
	}
	step = "assemble_transaction"
	var tx wire.MsgTx
	if e = tx.Deserialize(bytes.NewReader(v.Contract.Plan.UnsignedTx)); e != nil {
		return e
	}
	for i, sig := range signatures {
		tx.TxIn[i].Witness = wire.TxWitness{sig}
	}
	var raw bytes.Buffer
	if e = tx.Serialize(&raw); e != nil {
		return e
	}
	if _, e = redemption.VerifySignedTransaction(v.Contract, raw.Bytes()); e != nil {
		return e
	}
	path := SigningResultPath(r.Config.Home, q.PermitID)
	if old, e := store.ReadPublic(path, 8192); e == nil {
		if _, e = redemption.VerifySignedTransaction(v.Contract, old); e != nil {
			return e
		}
	} else {
		if !errors.Is(e, os.ErrNotExist) {
			return e
		}
		if e = store.WritePublicExclusive(path, raw.Bytes()); e != nil {
			return e
		}
	}
	// No account key is implicitly borrowed. An explicitly configured external
	// gas-paying account submits this bounded durable result through the CLI.
	last, e := r.committed(ctx, authorization.Query{RequestID: q.RequestID})
	if e != nil {
		return e
	}
	if last.Signed != nil && last.Permit.ID == q.PermitID {
		_, e = redemption.VerifySignedTransaction(v.Contract, last.Signed.SignedTx)
		return e
	}
	_, e = r.read(ctx, q)
	return e
}
func (r *Runtime) BindSigningStateReader(reader authorization.Reader) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.started || r.closed || r.signing == nil || reader == nil {
		return core.ErrConfig
	}
	r.signing.State = reader
	return nil
}
func (r *Runtime) pollSigning(ctx context.Context) error {
	if r.signing == nil {
		return nil
	}
	if e := r.reconcileSigningResult(ctx); e != nil {
		return e
	}
	r.mu.Lock()
	r.snapshot.SigningPhase = "observing"
	r.mu.Unlock()
	reader := r.signing.State
	if reader == nil {
		return core.ErrAuth
	}
	page, e := r.signing.committed(ctx, authorization.Query{After: r.signAfter, Limit: 20})
	if e != nil {
		return e
	}
	r.signAfter = page.Next
	for _, id := range page.Requests {
		v, e := r.signing.committed(ctx, authorization.Query{RequestID: id})
		if e != nil {
			return e
		}
		q := signingJob{RequestID: id, PermitID: v.Permit.ID, Attempt: v.Attempt.Number}
		job := signingJobID(q)
		if raw, e := store.ReadPublic(SigningResultPath(r.config.Home, q.PermitID), 8192); e == nil {
			if _, e = redemption.VerifySignedTransaction(v.Contract, raw); e != nil {
				return e
			}
			r.mu.Lock()
			r.snapshot.SigningPhase = "awaiting_result_submission"
			r.mu.Unlock()
			continue
		} else if !errors.Is(e, os.ErrNotExist) {
			return e
		}
		if !v.Executable {
			r.mu.Lock()
			r.snapshot.SigningPhase = "blocked"
			if v.Attempt.Number == 0 {
				r.snapshot.SigningPhase = "awaiting_sign_attempt"
			}
			r.mu.Unlock()
			continue
		}
		if _, found, e := r.execution.FindSession(job); e != nil {
			return e
		} else if found {
			continue
		}
		payload, e := json.Marshal(q)
		if e != nil {
			return e
		}
		if e = r.service.Submit(ctx, service.Request{ID: job, Operation: manifest.Sign, Payload: payload}); e == nil {
			copyJob := q
			r.lastSigning = &copyJob
			r.mu.Lock()
			r.snapshot.SigningPhase = "signing"
			r.mu.Unlock()
			return nil
		} else if !errors.Is(e, core.ErrAuth) && !errors.Is(e, core.ErrReplay) && !errors.Is(e, core.ErrResource) && !errors.Is(e, ErrLocalRecoveryRequired) {
			return e
		}
	}
	return nil
}

// A signature can be committed between a worker's last two authorization reads.
// Once the matching committed result verifies, that completed job must not leave
// a permanent current-health failure. Its durable failed session is NOT erased
// or retried, and a failure belonging to a different ceremony is not cleared.
func (r *Runtime) reconcileSigningResult(ctx context.Context) error {
	if r.lastSigning == nil || r.signing == nil || r.service == nil || r.service.Busy() {
		return nil
	}
	if !r.service.Failed() {
		r.lastSigning = nil
		return nil
	}
	q := *r.lastSigning
	v, e := r.signing.committed(ctx, authorization.Query{RequestID: q.RequestID})
	if e != nil {
		return e
	}
	if v.Signed == nil {
		return nil
	}
	signed := v.Signed
	if v.Contract.Request.State != redemption.Signed || v.Contract.Request.ID != q.RequestID || v.Permit.ID != q.PermitID || v.Permit.RequestID != q.RequestID || v.Permit.PlanID != v.Contract.Plan.ID || signed.PermitID != q.PermitID || signed.PlanID != v.Contract.Plan.ID || signed.AcceptedHeight == 0 || signed.AcceptedHeight > uint64(v.Height) {
		return core.ErrAuth
	}
	checked, e := redemption.VerifySignedTransaction(v.Contract, signed.SignedTx)
	if e != nil {
		return e
	}
	if checked.TxID != signed.TxID || checked.WTxID != signed.WTxID {
		return core.ErrAuth
	}
	r.service.AcknowledgeRecovery(signingJobID(q))
	r.lastSigning = nil
	return nil
}

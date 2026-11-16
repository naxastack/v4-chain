package redemption

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

const (
	AuthorizedState   = "Authorized"
	Signed            = "Signed"
	MaxSignAttempts   = 3
	SignAttemptBlocks = 100
)

type SignPermit struct {
	Version                                                    uint16
	ID, RequestID, PlanID, ContractHash, RootID, CommitteeHash [32]byte
	ChainID                                                    string
	BitcoinGenesis                                             [32]byte
	Epoch, Revision, AuthorizedHeight                          uint64
	RequiredSigners                                            uint16
}
type SignAttempt struct {
	PermitID                         [32]byte
	Number                           uint32
	Signers                          []uint16
	AuthorizedHeight, NotAfterHeight uint64
	SessionIDs                       [][32]byte
}
type SignedWithdrawal struct {
	PermitID, PlanID [32]byte
	SignedTx         []byte
	TxID, WTxID      [32]byte
	AcceptedHeight   uint64
}

func permitIDKey(id [32]byte) []byte { return []byte(fmt.Sprintf("%spermit-id/%x", Prefix, id)) }
func GetPermitByID(g Getter, id [32]byte) (SignPermit, bool, error) {
	var req [32]byte
	ok, e := load(g, permitIDKey(id), &req)
	if e != nil || !ok {
		return SignPermit{}, ok, e
	}
	p, found, e := LoadPermit(g, req)
	if e == nil && (!found || p.ID != id) {
		e = ErrState
	}
	return p, found, e
}
func PermitKey(id [32]byte) []byte  { return []byte(fmt.Sprintf("%spermit/%x", Prefix, id)) }
func pendingKey(id [32]byte) []byte { return []byte(fmt.Sprintf("%spending-sign/%x", Prefix, id)) }
func PendingSignPrefix() []byte     { return []byte(Prefix + "pending-sign/") }
func attemptKey(id [32]byte, n uint32) []byte {
	return []byte(fmt.Sprintf("%sattempt/%x/%02d", Prefix, id, n))
}
func SignedKey(id [32]byte) []byte { return []byte(fmt.Sprintf("%ssigned/%x", Prefix, id)) }
func rootUnsignedKey(root [32]byte) []byte {
	return []byte(fmt.Sprintf("%sroot-unsigned/%x", Prefix, root))
}
func RootUnsigned(g Getter, root [32]byte) (uint64, error) {
	var n uint64
	_, e := load(g, rootUnsignedKey(root), &n)
	if e == nil && n > 1024 {
		e = ErrState
	}
	return n, e
}
func permitID(p SignPermit) [32]byte {
	var e encoder
	e.b([]byte("naxa/btc/withdrawal/permit/v1"))
	e.b([]byte(p.ChainID))
	e.b(p.BitcoinGenesis[:])
	e.b(p.RequestID[:])
	e.b(p.PlanID[:])
	e.b(p.RootID[:])
	e.b(p.CommitteeHash[:])
	e.n(p.Epoch)
	e.n(p.Revision)
	e.n(p.AuthorizedHeight)
	e.n(uint64(p.RequiredSigners))
	return sha256.Sum256(e.Bytes())
}
func LoadPermit(g Getter, id [32]byte) (SignPermit, bool, error) {
	var p SignPermit
	ok, e := load(g, PermitKey(id), &p)
	if ok && e == nil && (p.Version != 1 || p.RequestID != id || p.PlanID != p.ContractHash || p.ID != permitID(p) || p.RootID == ([32]byte{}) || p.CommitteeHash == ([32]byte{}) || p.AuthorizedHeight == 0 || p.Epoch == 0 || p.RequiredSigners < 2 || p.RequiredSigners > 4) {
		e = ErrState
	}
	return p, ok, e
}

// Authorize must run inside the host's atomic write transaction, after chain
// authority/source/fence verification. This package does not authenticate hosts.
func Authorize(w kv.Writer, id, planID [32]byte, required uint16, height uint64) (SignPermit, error) {
	var empty SignPermit
	if old, ok, e := LoadPermit(w, id); e != nil {
		return empty, e
	} else if ok {
		if old.PlanID != planID || old.RequiredSigners != required {
			return empty, ErrConflict
		}
		return old, nil
	}
	r, ok, e := GetRequest(w, id)
	if e != nil {
		return empty, e
	}
	if !ok || r.State != Planned {
		return empty, ErrInvalid
	}
	p, ok, e := GetPlan(w, id, r.Revision)
	if e != nil {
		return empty, e
	}
	if !ok || p.ID != planID || ValidateUnsignedPlan(r, p) != nil || required < 2 || required > 4 || height < p.Height || height >= p.Expiry {
		return empty, ErrInvalid
	}
	yes, e := Authorized(w, id)
	if e != nil {
		return empty, e
	}
	if yes {
		return empty, ErrState
	}
	for _, u := range p.Inputs {
		v, ok, e := GetReservation(w, u.Outpoint)
		if e != nil {
			return empty, e
		}
		if !ok || v != (Reservation{id, p.ID, p.Revision}) {
			return empty, ErrState
		}
	}
	u := p.Inputs[0]
	permit := SignPermit{Version: 1, RequestID: id, PlanID: p.ID, ContractHash: p.ID, RootID: u.RootID, CommitteeHash: u.CommitteeHash, ChainID: r.ChainID, BitcoinGenesis: r.Genesis, Epoch: u.Epoch, Revision: p.Revision, AuthorizedHeight: height, RequiredSigners: required}
	permit.ID = permitID(permit)
	n, e := RootUnsigned(w, u.RootID)
	if e != nil {
		return empty, e
	}
	if n >= 1024 {
		return empty, ErrLimit
	}
	r.State = AuthorizedState
	p.State = AuthorizedState
	for _, v := range []struct {
		k []byte
		v any
	}{{PermitKey(id), permit}, {permitIDKey(permit.ID), id}, {AuthorizationKey(id), permit.ID}, {RequestKey(id), r}, {planKey(id, p.Revision), p}, {rootUnsignedKey(u.RootID), n + 1}, {pendingKey(id), id}} {
		if e = save(w, v.k, v.v); e != nil {
			return empty, e
		}
	}
	return permit, nil
}
func ValidateAuthorizedContract(g Getter, id [32]byte) (SigningContract, SignPermit, error) {
	var c SigningContract
	permit, ok, e := LoadPermit(g, id)
	if e != nil {
		return c, permit, e
	}
	if !ok {
		return c, permit, ErrInvalid
	}
	r, ok, e := GetRequest(g, id)
	if e != nil {
		return c, permit, e
	}
	if !ok || (r.State != AuthorizedState && r.State != Signed) {
		return c, permit, ErrState
	}
	p, ok, e := GetPlan(g, id, permit.Revision)
	if e != nil {
		return c, permit, e
	}
	if !ok || p.State != r.State {
		return c, permit, ErrState
	}
	c = SigningContract{Version: 2, Request: r, Plan: p}
	if ValidateSigningContract(c) != nil || p.ID != permit.PlanID || r.ChainID != permit.ChainID || r.Genesis != permit.BitcoinGenesis || r.Revision != permit.Revision {
		return c, permit, ErrState
	}
	u := p.Inputs[0]
	if u.RootID != permit.RootID || u.Epoch != permit.Epoch || u.CommitteeHash != permit.CommitteeHash {
		return c, permit, ErrState
	}
	var marker [32]byte
	found, e := load(g, AuthorizationKey(id), &marker)
	if e != nil {
		return c, permit, e
	}
	if !found || marker != permit.ID {
		return c, permit, ErrState
	}
	return c, permit, nil
}
func attemptSessions(p SignPermit, a SignAttempt, inputs int) [][32]byte {
	sessions := make([][32]byte, inputs)
	for i := range sessions {
		var e encoder
		e.b([]byte("naxa/btc/withdrawal/sign/v1"))
		e.b(p.ID[:])
		e.n(uint64(a.Number))
		e.n(uint64(i))
		e.b(p.CommitteeHash[:])
		e.n(p.Epoch)
		for _, s := range a.Signers {
			e.n(uint64(s))
		}
		sessions[i] = sha256.Sum256(e.Bytes())
	}
	return sessions
}
func GetSignAttempt(g Getter, id [32]byte, n uint32) (SignAttempt, bool, error) {
	var a SignAttempt
	if n < 1 || n > MaxSignAttempts {
		return a, false, ErrInvalid
	}
	ok, e := load(g, attemptKey(id, n), &a)
	if e != nil || !ok {
		return a, ok, e
	}
	c, p, e := ValidateAuthorizedContract(g, id)
	if e != nil {
		return a, ok, e
	}
	if a.PermitID != p.ID || a.Number != n || a.AuthorizedHeight < p.AuthorizedHeight || a.AuthorizedHeight > ^uint64(0)-SignAttemptBlocks || a.NotAfterHeight != a.AuthorizedHeight+SignAttemptBlocks || len(a.Signers) != int(p.RequiredSigners) || len(a.SessionIDs) != len(c.Plan.Inputs) {
		return a, ok, ErrState
	}
	for i, s := range a.Signers {
		if s == 0 || (i > 0 && s <= a.Signers[i-1]) {
			return a, ok, ErrState
		}
	}
	want := attemptSessions(p, a, len(c.Plan.Inputs))
	for i, s := range want {
		if a.SessionIDs[i] != s {
			return a, ok, ErrState
		}
	}
	return a, ok, nil
}
func LatestSignAttempt(g Getter, id [32]byte) (SignAttempt, bool, error) {
	var result SignAttempt
	found := false
	for n := uint32(1); n <= MaxSignAttempts; n++ {
		a, ok, e := GetSignAttempt(g, id, n)
		if e != nil {
			return result, found, e
		}
		if !ok {
			return result, found, nil
		}
		if found && a.AuthorizedHeight < result.NotAfterHeight {
			return result, found, ErrState
		}
		result = a
		found = true
	}
	return result, found, nil
}
func StartSignAttempt(w kv.Writer, id [32]byte, signers []uint16, height uint64, member func(uint16) bool) (SignAttempt, error) {
	var empty SignAttempt
	c, p, e := ValidateAuthorizedContract(w, id)
	if e != nil {
		return empty, e
	}
	if c.Request.State != AuthorizedState || height < p.AuthorizedHeight || height > ^uint64(0)-SignAttemptBlocks || member == nil || len(signers) != int(p.RequiredSigners) {
		return empty, ErrInvalid
	}
	for i, s := range signers {
		if s == 0 || (i > 0 && s <= signers[i-1]) || !member(s) {
			return empty, ErrInvalid
		}
	}
	old, ok, e := LatestSignAttempt(w, id)
	if e != nil {
		return empty, e
	}
	if ok && (old.Number >= MaxSignAttempts || height < old.NotAfterHeight) {
		return empty, ErrConflict
	}
	number := uint32(1)
	if ok {
		number = old.Number + 1
	}
	a := SignAttempt{PermitID: p.ID, Number: number, Signers: append([]uint16(nil), signers...), AuthorizedHeight: height, NotAfterHeight: height + SignAttemptBlocks}
	a.SessionIDs = attemptSessions(p, a, len(c.Plan.Inputs))
	return a, save(w, attemptKey(id, number), a)
}
func LoadSigned(g Getter, id [32]byte) (SignedWithdrawal, bool, error) {
	var s SignedWithdrawal
	ok, e := load(g, SignedKey(id), &s)
	if e != nil || !ok {
		return s, ok, e
	}
	c, p, e := ValidateAuthorizedContract(g, id)
	if e != nil {
		return s, ok, e
	}
	result, e := VerifySignedTransaction(c, s.SignedTx)
	if e != nil {
		return s, ok, e
	}
	if c.Request.State != Signed || s.PermitID != p.ID || s.PlanID != p.PlanID || s.AcceptedHeight < p.AuthorizedHeight || s.TxID != result.TxID || s.WTxID != result.WTxID {
		return s, ok, ErrState
	}
	return s, ok, nil
}
func SubmitSigned(w kv.Writer, id [32]byte, raw []byte, height uint64) (SignedWithdrawal, error) {
	var empty SignedWithdrawal
	c, p, e := ValidateAuthorizedContract(w, id)
	if e != nil {
		return empty, e
	}
	result, e := VerifySignedTransaction(c, raw)
	if e != nil {
		return empty, e
	}
	if old, ok, e := LoadSigned(w, id); e != nil {
		return empty, e
	} else if ok {
		return old, nil
	}
	if c.Request.State != AuthorizedState || height < p.AuthorizedHeight {
		return empty, ErrState
	}
	n, e := RootUnsigned(w, p.RootID)
	if e != nil {
		return empty, e
	}
	if n == 0 {
		return empty, ErrState
	}
	s := SignedWithdrawal{PermitID: p.ID, PlanID: p.PlanID, SignedTx: bytes.Clone(raw), TxID: result.TxID, WTxID: result.WTxID, AcceptedHeight: height}
	c.Request.State = Signed
	c.Plan.State = Signed
	for _, v := range []struct {
		k []byte
		v any
	}{{SignedKey(id), s}, {RequestKey(id), c.Request}, {planKey(id, p.Revision), c.Plan}, {rootUnsignedKey(p.RootID), n - 1}} {
		if e = save(w, v.k, v.v); e != nil {
			return empty, e
		}
	}
	if e = w.Delete(pendingKey(id)); e != nil {
		return empty, e
	}
	if e = SyncPaymentPending(w, id); e != nil {
		return empty, e
	}
	return s, nil
}

// ValidatePermitContract checks public consistency, not consensus provenance.
func ValidatePermitContract(c SigningContract, p SignPermit) error {
	if ValidateSigningContract(c) != nil || p.Version != 1 || p.ID != permitID(p) || p.RequestID != c.Request.ID || p.PlanID != c.Plan.ID || p.ContractHash != c.Plan.ID || p.ChainID != c.Request.ChainID || p.BitcoinGenesis != c.Request.Genesis || p.Revision != c.Plan.Revision || p.RequiredSigners < 2 || p.RequiredSigners > 4 || p.AuthorizedHeight < c.Plan.Height || p.AuthorizedHeight >= c.Plan.Expiry {
		return ErrInvalid
	}
	u := c.Plan.Inputs[0]
	if p.RootID != u.RootID || p.CommitteeHash != u.CommitteeHash || p.Epoch != u.Epoch {
		return ErrInvalid
	}
	return nil
}

// ValidateAttempt checks canonical sessions and public bounds, never membership
// authority. The host must authenticate the approved committed committee.
func ValidateAttempt(c SigningContract, p SignPermit, a SignAttempt) error {
	if ValidatePermitContract(c, p) != nil || a.PermitID != p.ID || a.Number < 1 || a.Number > MaxSignAttempts || a.AuthorizedHeight < p.AuthorizedHeight || a.AuthorizedHeight > ^uint64(0)-SignAttemptBlocks || a.NotAfterHeight != a.AuthorizedHeight+SignAttemptBlocks || len(a.Signers) != int(p.RequiredSigners) || len(a.SessionIDs) != len(c.Plan.Inputs) {
		return ErrInvalid
	}
	for i, s := range a.Signers {
		if s == 0 || (i > 0 && s <= a.Signers[i-1]) {
			return ErrInvalid
		}
	}
	want := attemptSessions(p, a, len(c.Plan.Inputs))
	for i, s := range want {
		if a.SessionIDs[i] != s {
			return ErrInvalid
		}
	}
	return nil
}

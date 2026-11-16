package bitcoin

import (
	"bytes"
	"encoding/json"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"io"
)

const MaxPaymentV2Bytes = 32768

// PaymentV2 is public consistency data. Only the embedded host's authenticated
// committed-state gate may grant authority to execute it.
type PaymentV2 struct {
	Version    uint16
	Contract   redemption.SigningContract
	Permit     redemption.SignPermit
	Attempt    redemption.SignAttempt
	InputIndex uint32
}

func EncodePaymentV2(p PaymentV2) ([]byte, error) {
	if p.Version != 2 || redemption.ValidateAttempt(p.Contract, p.Permit, p.Attempt) != nil || int(p.InputIndex) >= len(p.Contract.Plan.Inputs) {
		return nil, redemption.ErrInvalid
	}
	b, e := json.Marshal(p)
	if e != nil {
		return nil, e
	}
	if len(b) > MaxPaymentV2Bytes {
		return nil, redemption.ErrLimit
	}
	return b, nil
}
func ValidatePaymentV2(raw []byte, out OutputPlan) (PaymentV2, [32]byte, error) {
	var p PaymentV2
	var zero [32]byte
	if len(raw) == 0 || len(raw) > MaxPaymentV2Bytes {
		return p, zero, redemption.ErrLimit
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&p) != nil || decoder.Decode(new(any)) != io.EOF {
		return p, zero, redemption.ErrInvalid
	}
	canonical, e := EncodePaymentV2(p)
	if e != nil {
		return p, zero, e
	}
	if !bytes.Equal(canonical, raw) {
		return p, zero, redemption.ErrInvalid
	}
	u := p.Contract.Plan.Inputs[p.InputIndex]
	if !bytes.Equal(u.Script, out.Script) {
		return p, zero, redemption.ErrConflict
	}
	digest, e := redemption.InputDigest(p.Contract, p.InputIndex)
	return p, digest, e
}

// ValidateSigningPayment preserves legacy independent validation, but does not
// fallback to it when a v2 envelope is invalid. Nodes explicitly require v2.
func ValidateSigningPayment(raw []byte, out OutputPlan) ([32]byte, error) {
	var version struct{ Version uint16 }
	if json.Unmarshal(raw, &version) != nil {
		return [32]byte{}, redemption.ErrInvalid
	}
	if version.Version == 2 {
		_, h, e := ValidatePaymentV2(raw, out)
		return h, e
	}
	_, h, e := ValidatePaymentRequest(raw, out)
	return h, e
}
func ValidatePaymentBinding(raw []byte, out OutputPlan, session, root [32]byte, epoch uint64, required uint16, signers []uint16, path []uint32) error {
	var v struct{ Version uint16 }
	if json.Unmarshal(raw, &v) != nil {
		return redemption.ErrInvalid
	}
	if v.Version == 1 {
		return nil
	}
	p, _, e := ValidatePaymentV2(raw, out)
	if e != nil {
		return e
	}
	if p.Permit.RootID != root || p.Permit.Epoch != epoch || p.Permit.RequiredSigners != required || p.Attempt.SessionIDs[p.InputIndex] != session || len(p.Attempt.Signers) != len(signers) || len(p.Contract.Plan.Inputs[p.InputIndex].Path) != len(path) {
		return redemption.ErrConflict
	}
	for i, s := range signers {
		if s != p.Attempt.Signers[i] {
			return redemption.ErrConflict
		}
	}
	for i, n := range path {
		if n != p.Contract.Plan.Inputs[p.InputIndex].Path[i] {
			return redemption.ErrConflict
		}
	}
	return nil
}

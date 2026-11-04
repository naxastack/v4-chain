package keygen

import (
	"bytes"
	"errors"
	"github.com/fxamacker/cbor/v2"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/math/polynomial"
	sch "github.com/taurusgroup/multi-party-sig/pkg/zk/sch"
	"io"
)

var naxaMode = func() cbor.DecMode {
	m, e := (cbor.DecOptions{DupMapKey: cbor.DupMapKeyEnforcedAPF, MaxNestedLevels: 8, MaxArrayElements: 100, MaxMapPairs: 16, IndefLength: cbor.IndefLengthForbidden, TagsMd: cbor.TagsForbidden, ExtraReturnErrors: cbor.ExtraDecErrorUnknownField}).DecMode()
	if e != nil {
		panic(e)
	}
	return m
}()
var errNaxaBody = errors.New("invalid bounded DKG body")

func naxaDecode(raw []byte, v interface{}) error {
	d := naxaMode.NewDecoder(bytes.NewReader(raw))
	if e := d.Decode(v); e != nil {
		return e
	}
	var extra interface{}
	if e := d.Decode(&extra); e != io.EOF {
		return errNaxaBody
	}
	return nil
}
func naxaMap(raw []byte, keys ...string) (map[string]cbor.RawMessage, error) {
	var m map[string]cbor.RawMessage
	if len(raw) == 0 || naxaDecode(raw, &m) != nil || len(m) != len(keys) {
		return nil, errNaxaBody
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return nil, errNaxaBody
		}
	}
	return m, nil
}
func naxaBytes(raw []byte, n int) ([]byte, error) {
	var b []byte
	if len(raw) == 0 || raw[0]>>5 != 2 || naxaDecode(raw, &b) != nil || len(b) != n {
		return nil, errNaxaBody
	}
	return b, nil
}

// ValidateDKGData uses existing SDK types and group decoders, preserving the
// original bytes for transcript hashes. It does not replace VSS/proof checks.
// Only public round-2 commitments are returned; private shares never escape.
func ValidateDKGData(number uint16, broadcast bool, data []byte, degree int) (*polynomial.Exponent, error) {
	return validateKeygenData(number, broadcast, data, degree, false)
}

// ValidateRefreshData admits the native zero-constant polynomial encoding and
// absent constant-term proof, without weakening initial DKG preflight.
func ValidateRefreshData(number uint16, broadcast bool, data []byte, degree int) (*polynomial.Exponent, error) {
	return validateKeygenData(number, broadcast, data, degree, true)
}
func validateKeygenData(number uint16, broadcast bool, data []byte, degree int, refresh bool) (*polynomial.Exponent, error) {
	if len(data) == 0 || len(data) > 4096 || degree < 1 || degree > 3 {
		return nil, errNaxaBody
	}
	group := curve.Secp256k1{}
	if number == 2 && broadcast {
		m, e := naxaMap(data, "Phi_i", "Sigma_i", "Commitment")
		if e != nil {
			return nil, e
		}
		var encoded []byte
		if len(m["Phi_i"]) == 0 || m["Phi_i"][0]>>5 != 2 || naxaDecode(m["Phi_i"], &encoded) != nil {
			return nil, errNaxaBody
		}
		phi := polynomial.EmptyExponent(group)
		if phi.UnmarshalBinary(encoded) != nil || phi.IsConstant != refresh || phi.Degree() != degree {
			return nil, errNaxaBody
		}
		if refresh {
			if !bytes.Equal(m["Sigma_i"], []byte{0xf6}) {
				return nil, errNaxaBody
			}
			if _, e = naxaBytes(m["Commitment"], 64); e != nil {
				return nil, e
			}
			body := broadcast2{Phi_i: polynomial.EmptyExponent(group)}
			if naxaDecode(data, &body) != nil || body.Sigma_i != nil || body.Commitment.Validate() != nil || !body.Phi_i.Constant().IsIdentity() {
				return nil, errNaxaBody
			}
			return phi, nil
		}
		sigma, e := naxaMap(m["Sigma_i"], "C", "Z")
		if e != nil {
			return nil, e
		}
		c, e := naxaMap(sigma["C"], "C")
		if e != nil {
			return nil, e
		}
		z, e := naxaMap(sigma["Z"], "Z")
		if e != nil {
			return nil, e
		}
		if _, e = naxaBytes(c["C"], 33); e != nil {
			return nil, e
		}
		if _, e = naxaBytes(z["Z"], 32); e != nil {
			return nil, e
		}
		if _, e = naxaBytes(m["Commitment"], 64); e != nil {
			return nil, e
		}
		body := broadcast2{Phi_i: polynomial.EmptyExponent(group), Sigma_i: sch.EmptyProof(group)}
		if naxaDecode(data, &body) != nil || !body.Sigma_i.IsValid() || body.Commitment.Validate() != nil {
			return nil, errNaxaBody
		}
		return phi, nil
	}
	if number == 3 && broadcast {
		m, e := naxaMap(data, "C_l", "Decommitment")
		if e != nil {
			return nil, e
		}
		if _, e = naxaBytes(m["C_l"], 32); e != nil {
			return nil, e
		}
		if _, e = naxaBytes(m["Decommitment"], 32); e != nil {
			return nil, e
		}
		var body broadcast3
		if naxaDecode(data, &body) != nil || body.C_l.Validate() != nil || body.Decommitment.Validate() != nil {
			return nil, errNaxaBody
		}
		return nil, nil
	}
	if number == 3 && !broadcast {
		m, e := naxaMap(data, "F_li")
		if e != nil {
			return nil, e
		}
		b, e := naxaBytes(m["F_li"], 32)
		if e != nil {
			return nil, e
		}
		if group.NewScalar().UnmarshalBinary(b) != nil {
			return nil, errNaxaBody
		}
		return nil, nil
	}
	return nil, errNaxaBody
}

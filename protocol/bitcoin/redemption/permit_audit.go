package redemption

import (
	"bytes"
	"encoding/hex"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"strings"
)

func signingID(key []byte, prefix string) ([32]byte, error) {
	var id [32]byte
	raw := strings.TrimPrefix(string(key), Prefix+prefix+"/")
	b, e := hex.DecodeString(raw)
	if e != nil || len(b) != 32 || hex.EncodeToString(b) != raw {
		return id, ErrState
	}
	copy(id[:], b)
	return id, nil
}
func validateSigningKey(r kv.Reader, key []byte) error {
	if bytes.HasPrefix(key, []byte(Prefix+"permit-id/")) {
		id, e := signingID(key, "permit-id")
		if e != nil {
			return e
		}
		_, ok, e := GetPermitByID(r, id)
		if e != nil {
			return e
		}
		if !ok {
			return ErrState
		}
		return nil
	}
	for _, kind := range []string{"permit", "authorized", "pending-sign", "signed"} {
		if !bytes.HasPrefix(key, []byte(Prefix+kind+"/")) {
			continue
		}
		id, e := signingID(key, kind)
		if e != nil {
			return e
		}
		c, _, e := ValidateAuthorizedContract(r, id)
		if e != nil {
			return e
		}
		switch kind {
		case "signed":
			_, ok, e := LoadSigned(r, id)
			if e != nil {
				return e
			}
			if !ok {
				return ErrState
			}
		case "pending-sign":
			var value [32]byte
			ok, e := load(r, key, &value)
			if e != nil {
				return e
			}
			if !ok || value != id || c.Request.State != AuthorizedState {
				return ErrState
			}
		}
		return nil
	}
	if bytes.HasPrefix(key, []byte(Prefix+"attempt/")) {
		parts := strings.Split(strings.TrimPrefix(string(key), Prefix+"attempt/"), "/")
		if len(parts) != 2 {
			return ErrState
		}
		id, e := signingID([]byte(Prefix+"permit/"+parts[0]), "permit")
		if e != nil {
			return e
		}
		for n := uint32(1); n <= MaxSignAttempts; n++ {
			if bytes.Equal(key, attemptKey(id, n)) {
				_, ok, e := GetSignAttempt(r, id, n)
				if e != nil {
					return e
				}
				if !ok {
					return ErrState
				}
				for i := uint32(1); i < n; i++ {
					_, found, e := GetSignAttempt(r, id, i)
					if e != nil {
						return e
					}
					if !found {
						return ErrState
					}
				}
				_, _, e = LatestSignAttempt(r, id)
				return e
			}
		}
		return ErrState
	}
	if bytes.HasPrefix(key, []byte(Prefix+"root-unsigned/")) {
		root, e := signingID(key, "root-unsigned")
		if e != nil {
			return e
		}
		n, e := RootUnsigned(r, root)
		if e != nil {
			return e
		}
		var actual uint64
		found := false
		e = r.ForEach([]byte(Prefix+"permit/"), func(k, v []byte) error {
			id, e := signingID(k, "permit")
			if e != nil {
				return e
			}
			c, p, e := ValidateAuthorizedContract(r, id)
			if e != nil {
				return e
			}
			if p.RootID == root {
				found = true
				if c.Request.State == AuthorizedState {
					actual++
				}
			}
			return nil
		})
		if e != nil {
			return e
		}
		if !found || n != actual {
			return ErrState
		}
		return nil
	}
	return ErrState
}
func validateSigningState(r kv.Reader) error {
	return r.ForEach([]byte(Prefix+"request/"), func(k, v []byte) error {
		id, e := signingID(k, "request")
		if e != nil {
			return e
		}
		req, _, e := GetRequest(r, id)
		if e != nil {
			return e
		}
		if req.State != AuthorizedState && req.State != Signed {
			yes, e := Authorized(r, id)
			if e != nil {
				return e
			}
			if yes {
				return ErrState
			}
			return nil
		}
		c, p, e := ValidateAuthorizedContract(r, id)
		if e != nil {
			return e
		}
		indexed, found, err := GetPermitByID(r, p.ID)
		if err != nil {
			return err
		}
		if !found || indexed != p {
			return ErrState
		}
		raw, e := r.Get(rootUnsignedKey(p.RootID))
		if e != nil {
			return e
		}
		if raw == nil {
			return ErrState
		}
		if c.Request.State == Signed {
			_, ok, e := LoadSigned(r, id)
			if e != nil {
				return e
			}
			if !ok {
				return ErrState
			}
			pending, e := r.Get(pendingKey(id))
			if e != nil {
				return e
			}
			if pending != nil {
				return ErrState
			}
		} else {
			var pending [32]byte
			ok, e := load(r, pendingKey(id), &pending)
			if e != nil {
				return e
			}
			if !ok || pending != id {
				return ErrState
			}
			v, e := r.Get(SignedKey(id))
			if e != nil {
				return e
			}
			if v != nil {
				return ErrState
			}
		}
		return nil
	})
}

package observation

import (
	"crypto/sha256"
	"github.com/cosmos/gogoproto/proto"
	w "github.com/dydxprotocol/v4-chain/protocol/bitcoin/observation/wire"
)

func payloadDigest(domain string, raw []byte, message proto.Message) ([32]byte, error) {
	if err := CheckCanonical(raw, message); err != nil {
		return [32]byte{}, err
	}
	h := sha256.New()
	_, _ = h.Write([]byte(domain))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write(raw)
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result, nil
}

// ScopeID validates canonical bytes before applying the frozen D10 domain.
func ScopeID(raw []byte) ([32]byte, error) {
	return payloadDigest("naxa/btc/phase1/scope/v1", raw, new(w.ScopePayload))
}

// ManifestDigest identifies content only, never qualification or completeness.
func ManifestDigest(raw []byte) ([32]byte, error) {
	return payloadDigest("naxa/btc/phase1/manifest/v1", raw, new(w.ManifestPayload))
}
func ScriptSetDigest(raw []byte) ([32]byte, error) {
	return payloadDigest("naxa/btc/phase1/scripts/v1", raw, new(w.ScriptSetPayload))
}

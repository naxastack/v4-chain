package types

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"sort"
)

// ControlScriptDigest reuses D10's ScriptSetPayload schema and scripts/v1 domain.
// It uses generated protobuf encoding, not a hand-written wire codec.
func ControlScriptDigest(genesis []byte, scripts [][]byte) ([]byte, error) {
	if len(genesis) != 32 || len(scripts) < 1 || len(scripts) > 128 {
		return nil, fmt.Errorf("invalid control scope")
	}
	p := ScriptSetPayload{BitcoinGenesis: bytes.Clone(genesis), Version: 1}
	for _, s := range scripts {
		if len(s) != 22 || s[0] != 0 || s[1] != 20 {
			return nil, fmt.Errorf("unsupported script")
		}
		p.Scripts = append(p.Scripts, bytes.Clone(s))
	}
	sort.Slice(p.Scripts, func(i, j int) bool { return bytes.Compare(p.Scripts[i], p.Scripts[j]) < 0 })
	for i := 1; i < len(p.Scripts); i++ {
		if bytes.Equal(p.Scripts[i-1], p.Scripts[i]) {
			return nil, fmt.Errorf("duplicate script")
		}
	}
	body, e := p.Marshal()
	if e != nil {
		return nil, e
	}
	h := sha256.New()
	h.Write([]byte("naxa/btc/phase1/scripts/v1\x00"))
	h.Write(body)
	return h.Sum(nil), nil
}

package observation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/cosmos/gogoproto/proto"
	w "github.com/dydxprotocol/v4-chain/protocol/bitcoin/observation/wire"
	"os"
	"testing"
)

func TestD10GoldenRoundTripAndDigests(t *testing.T) {
	raw, e := os.ReadFile("testdata/golden.json")
	if e != nil {
		t.Fatal(e)
	}
	var vectors []struct {
		Name, Body, Digest string
		Length             int
	}
	if e = json.Unmarshal(raw, &vectors); e != nil {
		t.Fatal(e)
	}
	if len(vectors) != 6 {
		t.Fatal(len(vectors))
	}
	for _, v := range vectors {
		t.Run(v.Name, func(t *testing.T) {
			body, e := hex.DecodeString(v.Body)
			if e != nil {
				t.Fatal(e)
			}
			var message proto.Message = &w.ManifestPayload{}
			domain := "naxa/btc/phase1/manifest/v1"
			if v.Name == "G-SCRIPT" {
				message = &w.ScriptSetPayload{}
				domain = "naxa/btc/phase1/scripts/v1"
			}
			if v.Name == "G-SCOPE" {
				message = &w.ScopePayload{}
				domain = "naxa/btc/phase1/scope/v1"
			}
			if e = CheckCanonical(body, message); e != nil {
				t.Fatal(e)
			}
			got, e := Canonical(message)
			if e != nil || hex.EncodeToString(got) != v.Body || len(got) != v.Length {
				t.Fatal(e)
			}
			h := sha256.Sum256(append(append([]byte(domain), 0), got...))
			if hex.EncodeToString(h[:]) != v.Digest {
				t.Fatal("D10 digest drift")
			}
			if e = CheckCanonical(append(body, 0x78, 0x01), message); e == nil {
				t.Fatal("unknown wire fields accepted")
			}
		})
	}
}

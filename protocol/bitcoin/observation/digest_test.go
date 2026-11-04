package observation

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func TestSharedDigestMatchesFrozenD10(t *testing.T) {
	raw, err := os.ReadFile("testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []struct{ Name, Body, Digest string }
	if err = json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	if len(fixtures) != 6 {
		t.Fatal("missing frozen vectors")
	}
	for _, v := range fixtures {
		body, err := hex.DecodeString(v.Body)
		if err != nil {
			t.Fatal(err)
		}
		var got [32]byte
		switch v.Name {
		case "G-SCRIPT":
			got, err = ScriptSetDigest(body)
		case "G-SCOPE":
			got, err = ScopeID(body)
		default:
			got, err = ManifestDigest(body)
		}
		if err != nil || hex.EncodeToString(got[:]) != v.Digest {
			t.Fatalf("%s: %x %v", v.Name, got, err)
		}
		if v.Name == "G-SCOPE" {
			if _, err = ScopeID(append(body, 0x78, 0x01)); err == nil {
				t.Fatal("unknown field accepted")
			}
		}
	}
}

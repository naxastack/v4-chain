package tssvalidation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/taurusgroup/multi-party-sig/pkg/party"
)

// OfflineReport contains public outcomes only. It never accepts SDK configs.
type OfflineReport struct {
	Mode        string          `json:"mode"`
	Results     []OfflineResult `json:"results"`
	Limitations []string        `json:"limitations"`
}
type OfflineResult struct {
	Case               string              `json:"case"`
	Members            []party.ID          `json:"members"`
	Addresses          []string            `json:"addresses"`
	Signatures         int                 `json:"verified_signatures"`
	Epoch              uint64              `json:"epoch"`
	PublicRoot         string              `json:"public_root"`
	ChainCode          string              `json:"public_chain_code"`
	Proofs             []PublicSignature   `json:"public_signatures"`
	VerificationShares map[party.ID]string `json:"public_verification_shares"`
}
type PublicSignature struct {
	Path      []uint32   `json:"path"`
	Signers   []party.ID `json:"signers"`
	Message   string     `json:"message"`
	OutputKey string     `json:"output_key"`
	Signature string     `json:"signature"`
}

func RunOffline(ctx context.Context) (OfflineReport, error) {
	report := OfflineReport{Mode: "offline", Limitations: []string{"Not a production wallet; all simulated shares are in one process.", "Old threshold shares can still sign after maintenance.", "Single-node side-channel risk is deferred, not resolved.", "No real DKG network, persistence, NAXA integration, or Bitcoin broadcast."}}
	f, e := RunFixture([]party.ID{"A", "B", "C"}, 2)
	if e != nil {
		return report, e
	}
	root := f.Root()
	expected := []string{}
	check := func(name string, current *Fixture) error {
		if current.Root() != root {
			return errInvalid
		}
		r := OfflineResult{Case: name, Members: current.IDs(), Epoch: current.epoch, PublicRoot: hex.EncodeToString(root.Point[:]), ChainCode: hex.EncodeToString(root.ChainCode[:])}
		r.VerificationShares = map[party.ID]string{}
		for _, id := range current.IDs() {
			encoded, err := pointCopy(current.configs[id].VerificationShares.Points[id]).MarshalBinary()
			if err != nil {
				return errInvalid
			}
			r.VerificationShares[id] = hex.EncodeToString(encoded)
		}
		for i, path := range demoPaths() {
			p, e := DerivePath(current.Root(), path)
			if e != nil {
				return e
			}
			out, e := BuildOutput(p)
			if e != nil {
				return e
			}
			if len(expected) > i && expected[i] != out.Address {
				return errInvalid
			}
			r.Addresses = append(r.Addresses, out.Address)
			s, e := PrepareSigners(current, p, out)
			if e != nil {
				return e
			}
			msg := sha256.Sum256([]byte("naxa TSS public offline validation"))
			ids := current.IDs()
			for a := 0; a < len(ids); a++ {
				for b := a + 1; b < len(ids); b++ {
					selected := []party.ID{ids[a], ids[b]}
					sig, e := RunThresholdSign(ctx, s, selected, msg)
					if e != nil {
						return e
					}
					r.Signatures++
					r.Proofs = append(r.Proofs, PublicSignature{Path: append([]uint32(nil), path...), Signers: selected, Message: hex.EncodeToString(msg[:]), OutputKey: hex.EncodeToString(out.Key[:]), Signature: hex.EncodeToString(sig[:])})
				}
			}
		}
		if len(expected) == 0 {
			expected = append([]string(nil), r.Addresses...)
		}
		report.Results = append(report.Results, r)
		return nil
	}
	if e = check("initial", f); e != nil {
		return report, e
	}
	current := f
	for i := 0; i < 2; i++ {
		current, e = RefreshFixture(ctx, current)
		if e != nil {
			return report, e
		}
		if e = check("refresh", current); e != nil {
			return report, e
		}
	}
	for i, target := range [][]party.ID{{"A", "B", "D"}, {"D", "E", "F"}} {
		next, e := ReshareSameThreshold(ctx, f, target)
		if e != nil {
			return report, e
		}
		name := []string{"replace-overlap", "replace-all"}[i]
		if e = check(name, next); e != nil {
			return report, e
		}
	}
	if e = check("legacy-quorum-still-capable", f); e != nil {
		return report, e
	}
	grown, e := ReshareSameThreshold(ctx, f, []party.ID{"A", "B", "C", "D"})
	if e != nil {
		return report, e
	}
	if e = check("add-member", grown); e != nil {
		return report, e
	}
	shrunk, e := ReshareSameThreshold(ctx, grown, []party.ID{"A", "B", "C"})
	if e != nil {
		return report, e
	}
	if e = check("remove-member", shrunk); e != nil {
		return report, e
	}
	return report, nil
}

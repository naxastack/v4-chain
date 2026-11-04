package tssvalidation

import (
	"bytes"
	"encoding/binary"
	bitcoin "github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
)

type ChildStep = bitcoin.ChildStep
type DerivationPlan = bitcoin.DerivationPlan
type OutputPlan = bitcoin.OutputPlan

func DerivePath(root PublicRoot, path []uint32) (DerivationPlan, error) {
	return bitcoin.DerivePath(root, path)
}
func BuildOutput(plan DerivationPlan) (OutputPlan, error) { return bitcoin.BuildOutput(plan) }

// PrepareSigners retains the D17 in-memory fixture API. Every actual derivation
// uses the shared single-local-config core, never a core dependency on this tool.
func PrepareSigners(f *Fixture, plan DerivationPlan, out OutputPlan) (*SignerSet, error) {
	if f == nil || validateFixture(f) != nil || f.root != plan.Root {
		return nil, errInvalid
	}
	set := &SignerSet{configs: map[party.ID]*frost.TaprootConfig{}, output: out, epoch: f.epoch}
	set.metadata = append(bytes.Clone(f.root.Point[:]), f.root.ChainCode[:]...)
	set.metadata = append(set.metadata, byte(len(plan.Path)))
	for _, index := range plan.Path {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], index)
		set.metadata = append(set.metadata, b[:]...)
	}
	set.metadata = append(set.metadata, out.Key[:]...)
	for _, id := range f.IDs() {
		c, e := bitcoin.PrepareLocalSigner(f.configs[id], plan, out)
		if e != nil {
			return nil, e
		}
		set.configs[id] = c
	}
	set.output.Script = bytes.Clone(out.Script)
	return set, nil
}

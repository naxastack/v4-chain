// Package observation reuses protocol/tools/btcinputvalidation/canonical.go's
// D10 canonical encoding rules. Only the package and generated-type import
// change; six unchanged golden fixtures guard byte-for-byte compatibility.
package observation

import (
	"bytes"
	"fmt"
	"reflect"
	"sort"

	"github.com/cosmos/gogoproto/proto"
	w "github.com/dydxprotocol/v4-chain/protocol/bitcoin/observation/wire"
)

const maxPayloadBytes = 1 << 20

// Canonical validates and sorts a clone, then uses the existing generated codec.
// It checks encoding structure only, not actual Bitcoin facts or coverage validity.
func Canonical(message proto.Message) ([]byte, error) {
	if message == nil || reflect.ValueOf(message).IsNil() {
		return nil, fmt.Errorf("nil payload")
	}
	if p, ok := message.(*w.ManifestPayload); ok {
		if len(p.Events) > 4096 {
			return nil, fmt.Errorf("event budget exceeded")
		}
		for _, event := range p.Events {
			if event == nil || event.Evidence == nil {
				return nil, fmt.Errorf("missing event evidence")
			}
		}
	}
	// Bound the clone as well as the eventual serialized result.
	if proto.Size(message) > maxPayloadBytes {
		return nil, fmt.Errorf("payload budget exceeded")
	}
	copy := proto.Clone(message)
	proto.DiscardUnknown(copy)
	validHash := func(value []byte) bool { return len(value) == 32 }
	switch p := copy.(type) {
	case *w.ScriptSetPayload:
		if !validHash(p.BitcoinGenesis) || p.Version != 1 || len(p.Scripts) == 0 {
			return nil, fmt.Errorf("invalid script set")
		}
		sort.Slice(p.Scripts, func(i, j int) bool { return bytes.Compare(p.Scripts[i], p.Scripts[j]) < 0 })
		for i, s := range p.Scripts {
			if len(s) == 0 || (i > 0 && bytes.Equal(s, p.Scripts[i-1])) {
				return nil, fmt.Errorf("empty or duplicate script")
			}
		}
	case *w.ScopePayload:
		if p.NaxaChainId == "" || !validHash(p.BitcoinGenesis) || !validHash(p.ControlScriptDigest) || !validHash(p.ParentHash) || p.RegistryVersion == 0 || p.RuleVersion != 1 {
			return nil, fmt.Errorf("invalid scope fields")
		}
		for _, position := range []*w.Position{p.HeaderBase, p.ScanAnchor, p.Block} {
			if position == nil || !validHash(position.Hash) {
				return nil, fmt.Errorf("invalid position")
			}
		}
		if len(p.PreviousScopeId) != 0 && !validHash(p.PreviousScopeId) {
			return nil, fmt.Errorf("invalid parent scope")
		}
	case *w.ManifestPayload:
		if !validHash(p.ScopeId) || len(p.Events) > 4096 {
			return nil, fmt.Errorf("invalid manifest limits")
		}
		for _, e := range p.Events {
			if e == nil || e.Evidence == nil || e.Kind > 1 || !validHash(e.Evidence.BlockHash) || !validHash(e.Evidence.Txid) {
				return nil, fmt.Errorf("invalid event")
			}
		}
		sort.Slice(p.Events, func(i, j int) bool {
			a, b := p.Events[i], p.Events[j]
			if a.Evidence.TxIndex != b.Evidence.TxIndex {
				return a.Evidence.TxIndex < b.Evidence.TxIndex
			}
			if a.Kind != b.Kind {
				return a.Kind < b.Kind
			}
			return a.IoIndex < b.IoIndex
		})
		for i, e := range p.Events {
			if i == 0 {
				continue
			}
			previous := p.Events[i-1]
			if !bytes.Equal(e.Evidence.BlockHash, previous.Evidence.BlockHash) {
				return nil, fmt.Errorf("mixed block positions")
			}
			if e.Evidence.TxIndex == previous.Evidence.TxIndex {
				if !bytes.Equal(e.Evidence.Txid, previous.Evidence.Txid) {
					return nil, fmt.Errorf("conflicting transaction position")
				}
				if e.Kind == previous.Kind && e.IoIndex == previous.IoIndex {
					return nil, fmt.Errorf("duplicate event")
				}
			}
		}
	default:
		return nil, fmt.Errorf("unsupported payload type")
	}
	body, err := proto.Marshal(copy)
	if err != nil {
		return nil, err
	}
	if len(body) > maxPayloadBytes {
		return nil, fmt.Errorf("payload budget exceeded")
	}
	return body, nil
}

// CheckCanonical rejects alternate wire representations, including unknown fields.
// This is scoped to the new payloads, not the acceptance rules of SDK transactions.
func CheckCanonical(raw []byte, message proto.Message) error {
	if len(raw) > maxPayloadBytes {
		return fmt.Errorf("payload budget exceeded")
	}
	if message == nil || reflect.ValueOf(message).IsNil() {
		return fmt.Errorf("nil payload")
	}
	message.Reset()
	if err := proto.Unmarshal(raw, message); err != nil {
		return err
	}
	canonical, err := Canonical(message)
	if err != nil {
		return err
	}
	if !bytes.Equal(raw, canonical) {
		return fmt.Errorf("noncanonical protobuf bytes")
	}
	return nil
}

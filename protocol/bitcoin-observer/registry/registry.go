// Package registry consumes complete, fixed D11 query snapshots. The caller
// must use an authenticated, synchronized naxa node; digests are not RPC proofs.
package registry

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"sort"

	"github.com/btcsuite/btcd/chaincfg"
	wire "github.com/dydxprotocol/v4-chain/protocol/bitcoin/observation/wire"
)

var ErrSnapshot = errors.New("invalid or incomplete fixed registry snapshot")

type Point struct {
	Height uint32 `json:"height"`
	Hash   []byte `json:"hash"`
}
type Ref struct {
	ChainID       string `json:"naxa_chain_id"`
	Network       string `json:"network"`
	Genesis       []byte `json:"bitcoin_genesis"`
	Height        uint64 `json:"naxa_height,string"`
	BlockID       []byte `json:"naxa_block_id"`
	Version       uint64 `json:"registry_version,string"`
	Digest        []byte `json:"snapshot_digest"`
	ControlDigest []byte `json:"control_script_digest"`
}
type Address struct {
	// Original approved account spelling, only for local legacy migration checks.
	LegacyRecipient string `json:"legacy_recipient,omitempty"`
	ID              uint64 `json:"registration_id,string"`
	Recipient       string `json:"recipient"`
	Script          []byte `json:"script"`
	Status          string `json:"status"`
	ScanStartBlock  Point  `json:"scan_start_block"`
}
type Page struct {
	V2        *SnapshotRefV2 `json:"v2,omitempty"`
	Snapshot  Ref
	Controls  [][]byte
	Addresses []Address
	Anchor    Point
	Tip       Point
	Total     uint64
	Next      []byte
}
type Source interface {
	Page(context.Context, *Ref, []byte) (Page, error)
}
type Index struct {
	Ref      Ref
	Anchor   Point
	controls map[string]bool
	owners   map[string]Address
	snapshot Page
}

// SnapshotPage returns the complete validated fixed-S snapshot as owned data.
// It avoids a second query that could accidentally mix different chain states.
func (i *Index) SnapshotPage() (Page, error) {
	if i == nil {
		return Page{}, ErrSnapshot
	}
	b, e := json.Marshal(i.snapshot)
	if e != nil {
		return Page{}, e
	}
	var p Page
	e = json.Unmarshal(b, &p)
	return p, e
}

// Digest uses an unchanged copy of D10's generated ScriptSetPayload codec.
// It is byte-identical to the D11 SDK ControlScriptDigest, not a new protocol.
func Digest(genesis []byte, scripts [][]byte) []byte {
	p := wire.ScriptSetPayload{BitcoinGenesis: bytes.Clone(genesis), Version: 1}
	for _, s := range scripts {
		p.Scripts = append(p.Scripts, bytes.Clone(s))
	}
	sort.Slice(p.Scripts, func(i, j int) bool { return bytes.Compare(p.Scripts[i], p.Scripts[j]) < 0 })
	body, _ := p.Marshal()
	h := sha256.New()
	h.Write([]byte("naxa/btc/phase1/scripts/v1\x00"))
	h.Write(body)
	return h.Sum(nil)
}
func same(a, b any) bool { x, _ := json.Marshal(a); y, _ := json.Marshal(b); return bytes.Equal(x, y) }
func NewIndex(chain string, p Page) (*Index, error) {
	if p.V2 != nil {
		return nil, ErrSnapshot
	}
	g := chaincfg.RegressionNetParams.GenesisHash
	if chain == "" || p.Snapshot.ChainID != chain || p.Snapshot.Network != "regtest" || !bytes.Equal(p.Snapshot.Genesis, g[:]) || p.Snapshot.Height == 0 || len(p.Snapshot.BlockID) != 32 || len(p.Snapshot.Digest) != 32 || len(p.Snapshot.ControlDigest) != 32 || p.Snapshot.Version > 100 || p.Total != p.Snapshot.Version || uint64(len(p.Addresses)) != p.Total || len(p.Next) != 0 || len(p.Controls) == 0 || len(p.Controls) > 128 || p.Anchor.Height != 0 || !bytes.Equal(p.Anchor.Hash, g[:]) {
		return nil, ErrSnapshot
	}
	if !bytes.Equal(Digest(p.Snapshot.Genesis, p.Controls), p.Snapshot.ControlDigest) {
		return nil, ErrSnapshot
	}
	owned, _ := json.Marshal(p)
	_ = json.Unmarshal(owned, &p)
	index := &Index{Ref: p.Snapshot, Anchor: p.Anchor, controls: map[string]bool{}, owners: map[string]Address{}, snapshot: p}
	recipients := map[string]bool{}
	for _, s := range p.Controls {
		if len(s) != 22 || s[0] != 0 || s[1] != 20 || index.controls[string(s)] {
			return nil, ErrSnapshot
		}
		index.controls[string(s)] = true
	}
	for n, a := range p.Addresses {
		if a.ID != uint64(n+1) || a.Recipient == "" || recipients[a.Recipient] || !index.controls[string(a.Script)] || index.owners[string(a.Script)].ID != 0 || a.Status != "Registered" || len(a.ScanStartBlock.Hash) != 32 {
			return nil, ErrSnapshot
		}
		recipients[a.Recipient] = true
		index.owners[string(a.Script)] = a
	}
	return index, nil
}
func (i *Index) Controlled(script []byte) bool { return i != nil && i.controls[string(script)] }
func (i *Index) Lookup(script []byte) (Address, bool) {
	if i == nil {
		return Address{}, false
	}
	a, ok := i.owners[string(script)]
	a.Script = bytes.Clone(a.Script)
	a.ScanStartBlock.Hash = bytes.Clone(a.ScanStartBlock.Hash)
	return a, ok
}
func Load(ctx context.Context, source Source, chain string) (*Index, error) {
	var all Page
	var ref *Ref
	var key []byte
	seen := map[string]bool{}
	for pages := 0; pages < 5; pages++ {
		p, e := source.Page(ctx, ref, key)
		if e != nil {
			return nil, e
		}
		if pages == 0 {
			all = p
			all.Addresses = nil
			r := p.Snapshot
			ref = &r
		} else if !same(*ref, p.Snapshot) || !same(all.Controls, p.Controls) || !same(all.Anchor, p.Anchor) || !same(all.Tip, p.Tip) || all.Total != p.Total {
			return nil, ErrSnapshot
		}
		if len(p.Addresses) > 50 || len(all.Addresses)+len(p.Addresses) > 100 {
			return nil, ErrSnapshot
		}
		all.Addresses = append(all.Addresses, p.Addresses...)
		if len(p.Next) == 0 {
			all.Next = nil
			return NewIndex(chain, all)
		}
		if len(p.Addresses) == 0 || len(p.Next) > 1024 || seen[string(p.Next)] {
			return nil, ErrSnapshot
		}
		seen[string(p.Next)] = true
		key = bytes.Clone(p.Next)
	}
	return nil, ErrSnapshot
}

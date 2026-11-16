package scan

import (
	"bytes"
	"context"
	"errors"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"testing"
)

type injectedReader struct {
	legacy  *registry.Index
	failure error
}

func (r injectedReader) Ref() registry.SnapshotRefV2 {
	v := registry.SnapshotRefV2{}
	v.Manifest.Genesis = r.legacy.Ref.Genesis
	v.Manifest.Revision = 7
	return v
}
func (r injectedReader) Lookup(_ context.Context, s []byte) (registry.Address, bool, error) {
	a, ok := r.legacy.Lookup(s)
	return a, ok, r.failure
}
func (r injectedReader) Controlled(_ context.Context, s []byte) (bool, error) {
	return r.legacy.Controlled(s), r.failure
}
func (r injectedReader) Close() error { return nil }
func TestV2ReaderRetainsProvenanceAndPropagatesDBFailures(t *testing.T) {
	source, index, c, g := fixture(t)
	tx := coinbase(1)
	tx.AddTxOut(wire.NewTxOut(10, script(1)))
	h, raw := block(g, tx)
	source.heights[1] = h
	source.blocks[h] = raw
	result, e := ReadV2(context.Background(), source, injectedReader{legacy: index}, c, 1, &g)
	if e != nil {
		t.Fatal(e)
	}
	if result.RegistryV2 == nil || result.RegistryV2.Manifest.Revision != 7 || result.Registry.ChainID != "" || len(result.Events) == 0 || !bytes.Equal(result.Events[0].Script, script(3)) {
		t.Fatal("lost typed provenance", result)
	}
	failure := errors.New("DB unavailable")
	result, e = ReadV2(context.Background(), source, injectedReader{legacy: index, failure: failure}, c, 1, &g)
	if result != nil || !errors.Is(e, failure) {
		t.Fatal("DB failure treated as missing address", result, e)
	}
}

type taprootReader struct {
	ref                 registry.SnapshotRefV2
	registered, pending []byte
}

func (r taprootReader) Ref() registry.SnapshotRefV2 { return r.ref }
func (r taprootReader) Close() error                { return nil }
func (r taprootReader) Lookup(_ context.Context, s []byte) (registry.Address, bool, error) {
	if bytes.Equal(s, r.registered) {
		return registry.Address{ID: 101, Recipient: "alice", Script: bytes.Clone(s)}, true, nil
	}
	return registry.Address{}, false, nil
}
func (r taprootReader) Controlled(_ context.Context, s []byte) (bool, error) {
	return bytes.Equal(s, r.registered) || bytes.Equal(s, r.pending), nil
}
func TestV2TaprootPendingInputIsStillInCompleteControlDomain(t *testing.T) {
	source, index, c, g := fixture(t)
	r := taprootReader{ref: injectedReader{legacy: index}.Ref(), registered: append([]byte{0x51, 32}, bytes.Repeat([]byte{1}, 32)...), pending: append([]byte{0x51, 32}, bytes.Repeat([]byte{2}, 32)...)}
	fund := coinbase(1)
	fund.TxOut[0].PkScript = r.pending
	ph, pr := block(g, fund)
	source.heights[1] = ph
	source.blocks[ph] = pr
	source.previous[fund.TxHash()] = Located{BlockHash: ph, Height: 1}
	spend := wire.NewMsgTx(2)
	spend.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: fund.TxHash(), Index: 0}, nil, nil))
	spend.AddTxOut(wire.NewTxOut(100, r.registered))
	h, raw := block(ph, coinbase(2), spend)
	source.heights[2] = h
	source.blocks[h] = raw
	result, e := ReadV2(context.Background(), source, r, c, 2, &ph)
	if e != nil {
		t.Fatal(e)
	}
	if len(result.Events) != 2 || result.Events[0].Kind != Input || result.Events[0].RegistrationID != 0 || result.Events[1].Kind != Output || result.Events[1].RegistrationID != 101 || result.Events[1].Recipient != "alice" {
		t.Fatal(result.Events)
	}
}

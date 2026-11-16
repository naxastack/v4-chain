package classification

import (
	"errors"
	"github.com/btcsuite/btcd/wire"
	"reflect"
	"testing"
)

type failingRegistryReader struct {
	SliceReader
	err   error
	stage string
}

func (r failingRegistryReader) Complete() (bool, error) {
	if r.stage == "complete" {
		return false, r.err
	}
	return r.SliceReader.Complete()
}
func (r failingRegistryReader) Lookup(s []byte) (Binding, bool, error) {
	if r.stage == "lookup" {
		return Binding{}, false, r.err
	}
	return r.SliceReader.Lookup(s)
}
func (r failingRegistryReader) Controlled(s []byte) (bool, error) {
	if r.stage == "controlled" {
		return false, r.err
	}
	return r.SliceReader.Controlled(s)
}
func TestRegistryReaderPreservesClassification(t *testing.T) {
	for _, kind := range []string{"external", "controlled", "mixed", "incomplete", "spent", "pending", "missing-input"} {
		t.Run(kind, func(t *testing.T) {
			tx, c := fixture()
			switch kind {
			case "controlled":
				c.Registry.ControlScripts = [][]byte{c.Inputs[0].Script}
			case "mixed":
				c.Registry.ControlScripts = [][]byte{c.Inputs[0].Script}
				p := wire.OutPoint{Hash: hash(5)}
				tx.AddTxIn(wire.NewTxIn(&p, nil, nil))
				in := c.Inputs[0]
				in.Prev = Outpoint{c.Genesis, p.Hash, 0}
				in.Script = []byte{0x52}
				c.Inputs = append(c.Inputs, in)
			case "incomplete":
				c.Registry.Complete = false
			case "spent":
				c.KnownSpent = []Outpoint{{c.Genesis, tx.TxHash(), 0}}
			case "pending":
				c.TipHeight = c.Position.Height
			case "missing-input":
				c.Inputs = nil
			}
			want, e := ClassifyTransaction(tx, c)
			if e != nil {
				t.Fatal(e)
			}
			got, e := ClassifyWithRegistry(tx, c, SliceReader{Snapshot: c.Registry})
			if e != nil || !reflect.DeepEqual(got, want) {
				t.Fatal(got, want, e)
			}
		})
	}
}
func TestRegistryReaderErrorsAreNotMisses(t *testing.T) {
	for _, stage := range []string{"complete", "lookup", "controlled"} {
		tx, c := fixture()
		failure := errors.New("registry DB unavailable")
		_, e := ClassifyWithRegistry(tx, c, failingRegistryReader{SliceReader{c.Registry}, failure, stage})
		if !errors.Is(e, failure) {
			t.Fatal(stage, e)
		}
	}
}

func TestRegistrySliceReaderRejectsInvalidSnapshot(t *testing.T) {
	tx, c := fixture()
	c.Registry.Bindings = append(c.Registry.Bindings, c.Registry.Bindings[0])
	if _, e := ClassifyWithRegistry(tx, c, SliceReader{Snapshot: c.Registry}); !errors.Is(e, ErrMaterial) {
		t.Fatal("duplicate binding accepted", e)
	}
}

package registry

import (
	"bytes"
	"context"
	"testing"
)

func TestCompletePagesAndMissingControls(t *testing.T) {
	p := testPage()
	p.Snapshot.Version = 2
	p.Total = 2
	s := append([]byte{0, 20}, bytes.Repeat([]byte{2}, 20)...)
	p.Controls = append(p.Controls, s)
	p.Snapshot.ControlDigest = Digest(p.Snapshot.Genesis, p.Controls)
	p.Next = []byte{1}
	q := p
	q.Next = nil
	q.Addresses = []Address{{ID: 2, Recipient: "bob", Script: s, Status: "ActivationDisputed", Checkpoint: p.Anchor}}
	index, e := Load(context.Background(), &pageSource{pages: []Page{p, q}}, "naxa-test")
	if e != nil {
		t.Fatal(e)
	}
	if a, ok := index.Lookup(s); !ok || a.Recipient != "bob" {
		t.Fatal("disputed owner was dropped")
	}
	for _, kind := range []string{"repeat-cursor", "total", "controls", "empty-page"} {
		t.Run(kind, func(t *testing.T) {
			bad := q
			switch kind {
			case "repeat-cursor":
				bad.Next = []byte{1}
			case "total":
				bad.Total = 1
			case "controls":
				bad.Controls = [][]byte{s}
			case "empty-page":
				bad.Addresses = nil
				bad.Next = []byte{2}
			}
			if _, e := Load(context.Background(), &pageSource{pages: []Page{p, bad}}, "naxa-test"); e == nil {
				t.Fatal("accepted incomplete/mixed stream")
			}
		})
	}
}

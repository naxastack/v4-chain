package ledgeraudit

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
)

func fixture(t *testing.T, mutate func(*Writer)) []byte {
	t.Helper()
	var b bytes.Buffer
	w, err := NewWriter(&b, Header{Version: 1, ChainID: "audit-test", Height: 9, AppHash: strings.Repeat("ab", 32), Network: "regtest", Genesis: chaincfg.RegressionNetParams.GenesisHash.String(), TipHash: strings.Repeat("cd", 32), TipHeight: 105, Depth: 2, Denom: "naxabtc", Escrow: "escrow", Pool: "pool", Assets: map[uint32]string{0: "uusdc", 2: "naxabtc"}})
	if err != nil {
		t.Fatal(err)
	}
	if err = w.Add("bridge", []byte("btc/issuance/v1/summary"), json.RawMessage(`{"ReserveSat":0,"SupplySat":0,"UnissuedSat":0}`)); err != nil {
		t.Fatal(err)
	}
	if err = w.Add("supply", []byte("naxabtc"), "0"); err != nil {
		t.Fatal(err)
	}
	if err = w.Add("supply", []byte("uusdc"), "0"); err != nil {
		t.Fatal(err)
	}
	if mutate != nil {
		mutate(w)
	}
	if err = w.Finish(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestIndependentEmptyLedger(t *testing.T) {
	b := fixture(t, nil)
	r, err := ReadAndAudit(bytes.NewReader(b))
	if err != nil || r.SupplySat != 0 || r.Height != 9 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestAuditRejectsEnvelopeAndUnbackedBank(t *testing.T) {
	good := fixture(t, nil)
	for name, raw := range map[string][]byte{
		"truncated": good[:len(good)-20],
		"trailing":  append(append([]byte(nil), good...), []byte("{}\n")...),
		"changed":   bytes.Replace(good, []byte("audit-test"), []byte("audit-evil"), 1),
		"unbacked bank": fixture(t, func(w *Writer) {
			if err := w.Add("bank", []byte("alice/naxabtc"), Balance{Address: "alice", Denom: "naxabtc", Amount: "1"}); err != nil {
				t.Fatal(err)
			}
		}),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ReadAndAudit(bytes.NewReader(raw)); err == nil {
				t.Fatal("accepted invalid audit")
			}
		})
	}
}

func TestAuditRejectsDuplicateAndUnsupportedDomain(t *testing.T) {
	var b bytes.Buffer
	if _, err := NewWriter(&b, Header{Version: 1, Network: "mainnet"}); err == nil {
		t.Fatal("accepted unsupported domain")
	}
	_ = fixture(t, func(w *Writer) {
		if err := w.Add("supply", []byte("naxabtc"), "0"); err == nil {
			t.Fatal("accepted duplicate")
		}
	})
}

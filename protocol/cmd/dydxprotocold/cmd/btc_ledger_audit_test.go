package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/ledgeraudit"
)

func TestLedgerAuditVerifierNeedsNoNode(t *testing.T) {
	var raw bytes.Buffer
	w, e := ledgeraudit.NewWriter(&raw, ledgeraudit.Header{Version: 1, ChainID: "offline-audit", Height: 1, AppHash: strings.Repeat("aa", 32), Network: "regtest", Genesis: chaincfg.RegressionNetParams.GenesisHash.String(), TipHash: strings.Repeat("bb", 32), Depth: 2, Denom: "naxabtc", Escrow: "escrow", Pool: "pool", Assets: map[uint32]string{2: "naxabtc"}})
	if e != nil {
		t.Fatal(e)
	}
	if e = w.Add("bridge", []byte("btc/issuance/v1/summary"), json.RawMessage(`{"ReserveSat":0,"SupplySat":0,"UnissuedSat":0}`)); e != nil {
		t.Fatal(e)
	}
	if e = w.Add("supply", []byte("naxabtc"), "0"); e != nil {
		t.Fatal(e)
	}
	if e = w.Finish(); e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(t.TempDir(), "public.jsonl")
	if e = os.WriteFile(file, raw.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	var out bytes.Buffer
	c := VerifyBTCLedgerAuditCmd()
	c.SetOut(&out)
	c.SetArgs([]string{file})
	if e = c.Execute(); e != nil {
		t.Fatal(e)
	}
	var report ledgeraudit.Report
	if e = json.Unmarshal(out.Bytes(), &report); e != nil || report.Height != 1 {
		t.Fatalf("%+v %v", report, e)
	}
	if e = os.WriteFile(file, raw.Bytes()[:10], 0600); e != nil {
		t.Fatal(e)
	}
	c = VerifyBTCLedgerAuditCmd()
	c.SetArgs([]string{file})
	if e = c.Execute(); e == nil {
		t.Fatal("truncated input accepted")
	}
}
func TestLedgerAuditExportRequiresCommittedHeight(t *testing.T) {
	c := ExportBTCLedgerAuditCmd()
	c.SetArgs([]string{"--height", "0", "--output", filepath.Join(t.TempDir(), "audit.jsonl")})
	if e := c.Execute(); e == nil {
		t.Fatal("zero uncommitted height accepted")
	}
}

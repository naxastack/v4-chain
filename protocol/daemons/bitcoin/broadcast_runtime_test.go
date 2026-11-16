package bitcoin

import (
	"crypto/sha256"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/broadcast"
	"os"
	"path/filepath"
	"testing"
)

type broadcastOptions map[string]interface{}

func (o broadcastOptions) Get(k string) interface{} { return o[k] }
func TestBroadcastConfigurationIndependentAndDefaultOff(t *testing.T) {
	if c, e := BroadcastConfigFromOptions(broadcastOptions{WithdrawalBroadcastStateDir: "/does/not/exist"}, ""); e != nil || c.Enabled {
		t.Fatal(c, e)
	}
	home := t.TempDir()
	if e := os.Mkdir(filepath.Join(home, "config"), 0700); e != nil {
		t.Fatal(e)
	}
	raw := append([]byte(`{"chain_id":"test"}`), 10)
	if e := os.WriteFile(filepath.Join(home, "config", "genesis.json"), raw, 0600); e != nil {
		t.Fatal(e)
	}
	o := broadcastOptions{WithdrawalBroadcastEnabled: true, WithdrawalBroadcastPeers: []string{"127.0.0.1:18444"}, "home": home, "tss-enabled": false, "api.enable": false}
	c, e := BroadcastConfigFromOptions(o, "test")
	if e != nil || !c.Enabled || c.Domain.NaxaGenesis != sha256.Sum256(raw) {
		t.Fatal(c, e)
	}
	if _, e = os.Stat(c.StateDir); !os.IsNotExist(e) {
		t.Fatal("configuration created runtime files", e)
	}
	o[WithdrawalBroadcastPeers] = []string{"example.com:18444"}
	if _, e = BroadcastConfigFromOptions(o, "test"); e == nil {
		t.Fatal("hostname accepted")
	}
}
func TestBroadcastRuntimeDisabledNoFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unused")
	r, e := StartPaymentBroadcast(BroadcastConfig{StateDir: path}, nil)
	if e != nil || r != nil {
		t.Fatal(r, e)
	}
	if _, e = os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("disabled runtime wrote files")
	}
	if r.Snapshot().LastClass != "disabled" {
		t.Fatal("bad disabled status")
	}
	if e = r.Close(); e != nil {
		t.Fatal(e)
	}
}
func TestBroadcastRuntimeCancelWithoutCommittedState(t *testing.T) {
	dir := t.TempDir()
	_ = os.Chmod(dir, 0700)
	c := BroadcastConfig{Enabled: true, StateDir: filepath.Join(dir, "journal"), Peers: []string{"127.0.0.1:18444"}}
	c.Domain = broadcast.Domain{ChainID: "test", NaxaGenesis: [32]byte{1}, BitcoinGenesis: [32]byte{2}}
	b := broadcast.NewBroker(c.Domain.ChainID, c.Domain.NaxaGenesis, c.Domain.BitcoinGenesis)
	r, e := StartPaymentBroadcast(c, b)
	if e != nil {
		t.Fatal(e)
	}
	b.Close()
	if e = r.Close(); e != nil {
		t.Fatal(e)
	}
	if r.Snapshot().Running {
		t.Fatal("runner still active")
	}
}

package tss

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg"
	testconstants "github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type liveNode struct {
	home, tssHome, rpc, api, grpc, p2p, id, account, logPath string
	member                                                   types.TSSMember
	process                                                  *exec.Cmd
	done                                                     chan error
	log                                                      *os.File
}
type liveNetwork struct {
	t                *testing.T
	bin, chain, work string
	nodes            []*liveNode
	wallet           []byte
}

func livePort(t *testing.T) string {
	t.Helper()
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	return fmt.Sprint(l.Addr().(*net.TCPAddr).Port)
}
func (n *liveNetwork) cli(args ...string) []byte {
	n.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	out, e := exec.CommandContext(ctx, n.bin, args...).CombinedOutput()
	if e != nil {
		n.t.Fatalf("node command %s failed: %v; output %s", args[0], e, out)
	}
	return bytes.TrimSpace(out)
}
func liveJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, b, 0600); e != nil {
		t.Fatal(e)
	}
}
func liveReadJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(b, v); e != nil {
		t.Fatal(e)
	}
}
func (n *liveNetwork) stop(v *liveNode) {
	if v.process == nil {
		return
	}
	_ = v.process.Process.Signal(os.Interrupt)
	select {
	case <-v.done:
	case <-time.After(20 * time.Second):
		_ = v.process.Process.Kill()
		<-v.done
		n.t.Errorf("forced node termination")
	}
	_ = v.log.Close()
	v.process = nil
}
func (n *liveNetwork) height(v *liveNode) int64 {
	client := http.Client{Timeout: time.Second}
	r, e := client.Get("http://127.0.0.1:" + v.rpc + "/status")
	if e != nil {
		return 0
	}
	defer r.Body.Close()
	var status struct {
		Result struct {
			Sync struct {
				Height string `json:"latest_block_height"`
			} `json:"sync_info"`
		} `json:"result"`
	}
	if json.NewDecoder(r.Body).Decode(&status) != nil {
		return 0
	}
	var h int64
	fmt.Sscan(status.Result.Sync.Height, &h)
	return h
}
func newLiveNetwork(t *testing.T) *liveNetwork {
	t.Helper()
	return newLiveNetworkSized(t, 3, 3)
}
func newLiveNetworkSized(t *testing.T, validators, tssMembers int) *liveNetwork {
	return newLiveNetworkWithDeposit(t, validators, tssMembers, "1")
}
func newLiveNetworkWithDeposit(t *testing.T, validators, tssMembers int, minimumDeposit string) *liveNetwork {
	t.Helper()
	if validators < 3 || tssMembers < 3 || tssMembers > validators {
		t.Fatal("invalid live network size")
	}
	if os.Getenv("NAXA_D19_LIVE") != "1" {
		t.Skip("explicit NAXA_D19_LIVE=1 required")
	}
	bin := os.Getenv("NAXA_D19_NODE_BIN")
	if !filepath.IsAbs(bin) {
		t.Fatal("explicit absolute test node binary required")
	}
	parent := "/home/peter/naxa-tss-validation-tools/d19-live"
	work, e := os.MkdirTemp(parent, "network-")
	if e != nil {
		t.Fatal(e)
	}
	n := &liveNetwork{t: t, bin: bin, chain: fmt.Sprintf("naxa-d19-%d", time.Now().UnixNano()), work: work, wallet: bytes.Repeat([]byte{17}, 32)}
	t.Logf("ISOLATED_PRIVATE_WORK=%s", work)
	for i := 0; i < validators; i++ {
		v := &liveNode{home: filepath.Join(work, fmt.Sprintf("node%d", i)), tssHome: filepath.Join(work, fmt.Sprintf("tss%d", i)), rpc: livePort(t), api: livePort(t), grpc: livePort(t), p2p: livePort(t), logPath: filepath.Join(work, fmt.Sprintf("node%d.log", i))}
		n.cli("init", fmt.Sprintf("tss-v%d", i), "--chain-id", n.chain, "--home", v.home)
		n.cli("keys", "add", "validator", "--keyring-backend", "test", "--home", v.home, "--output", "json")
		v.account = string(n.cli("keys", "show", "validator", "-a", "--keyring-backend", "test", "--home", v.home))
		v.id = string(n.cli("comet", "show-node-id", "--home", v.home))
		if i < tssMembers {
			v.member, e = InitNode(v.tssHome, n.chain, n.wallet, fmt.Sprintf("N%d", i+1), uint32(i+1), "/ip4/127.0.0.1/tcp/"+livePort(t))
			if e != nil {
				t.Fatal(e)
			}
		}
		n.nodes = append(n.nodes, v)
	}
	// Build one public account genesis, then use the same input for each gentx.
	// Repeated whole-node CLI startup is expensive and adds no distinct check.
	for _, a := range n.nodes {
		n.cli("add-genesis-account", a.account, "1000000000000000000000000stake,1000000000000000000000000adv4tnt", "--home", n.nodes[0].home)
	}
	accountGenesis, e := os.ReadFile(filepath.Join(n.nodes[0].home, "config", "genesis.json"))
	if e != nil {
		t.Fatal(e)
	}
	for i, v := range n.nodes {
		if i > 0 {
			if e := os.WriteFile(filepath.Join(v.home, "config", "genesis.json"), accountGenesis, 0600); e != nil {
				t.Fatal(e)
			}
		}
		n.cli("gentx", "validator", "1000000000000000000stake", "--chain-id", n.chain, "--keyring-backend", "test", "--home", v.home)
		if i > 0 {
			files, e := filepath.Glob(filepath.Join(v.home, "config", "gentx", "*.json"))
			if e != nil || len(files) != 1 {
				t.Fatal("missing gentx", e)
			}
			b, e := os.ReadFile(files[0])
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(n.nodes[0].home, "config", "gentx", filepath.Base(files[0])), b, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	n.cli("collect-gentxs", "--home", n.nodes[0].home)
	var genesis map[string]json.RawMessage
	liveReadJSON(t, filepath.Join(n.nodes[0].home, "config", "genesis.json"), &genesis)
	var state map[string]json.RawMessage
	_ = json.Unmarshal(genesis["app_state"], &state)
	var template struct {
		State map[string]json.RawMessage `json:"app_state"`
	}
	if e = json.Unmarshal([]byte(testconstants.GenesisState), &template); e != nil {
		t.Fatal(e)
	}
	state["marketmap"] = template.State["marketmap"]
	var gov map[string]json.RawMessage
	_ = json.Unmarshal(state["gov"], &gov)
	var params map[string]json.RawMessage
	_ = json.Unmarshal(gov["params"], &params)
	params["voting_period"] = json.RawMessage(`"30s"`)
	params["max_deposit_period"] = json.RawMessage(`"60s"`)
	params["min_deposit"], _ = json.Marshal([]map[string]string{{"denom": "adv4tnt", "amount": minimumDeposit}})
	gov["params"], _ = json.Marshal(params)
	state["gov"], _ = json.Marshal(gov)
	// TSS governance is tested separately from Bitcoin source/issuance startup.
	_ = chaincfg.RegressionNetParams
	genesis["app_state"], _ = json.Marshal(state)
	for _, v := range n.nodes {
		liveJSON(t, filepath.Join(v.home, "config", "genesis.json"), genesis)
		path := filepath.Join(v.home, "config", "config.toml")
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		text := strings.ReplaceAll(string(b), "allow_duplicate_ip = false", "allow_duplicate_ip = true")
		text = strings.ReplaceAll(text, "addr_book_strict = true", "addr_book_strict = false")
		if e = os.WriteFile(path, []byte(text), 0600); e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { n.stop(v) })
		n.launch(v)
	}
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		ready := true
		for _, v := range n.nodes {
			select {
			case err := <-v.done:
				v.process = nil
				_ = v.log.Close()
				t.Fatalf("node exited before readiness: %v; inspect %s", err, work)
			default:
			}
			if n.height(v) < 2 {
				ready = false
			}
		}
		if ready {
			return n
		}
		time.Sleep(time.Second)
	}
	t.Fatal("live nodes did not commit; inspect private logs", work)
	return nil
}
func (n *liveNetwork) launch(v *liveNode) {
	t := n.t
	if v.process != nil {
		t.Fatal("node already running")
	}
	var peers []string
	for _, p := range n.nodes {
		if p.id != v.id {
			peers = append(peers, p.id+"@127.0.0.1:"+p.p2p)
		}
	}
	var e error
	if v.log != nil {
		_ = v.log.Close()
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	v.log, e = os.OpenFile(v.logPath, flags, 0600)
	if e != nil {
		t.Fatal(e)
	}
	args := []string{"start", "--home", v.home, "--grpc.address=127.0.0.1:" + v.grpc, "--rpc.laddr=tcp://127.0.0.1:" + v.rpc, "--p2p.laddr=tcp://127.0.0.1:" + v.p2p, "--p2p.seeds=", "--p2p.persistent_peers=" + strings.Join(peers, ","), "--p2p.pex=false", "--oracle.enabled=false", "--slinky-vote-extension-oracle-enabled=false", "--price-daemon-enabled=false", "--liquidation-daemon-enabled=false", "--bridge-daemon-enabled=false", "--panic-on-daemon-failure-enabled=false", "--unix-socket-address=" + filepath.Join(v.home, "daemon.sock"), "--api.enable=true", "--api.address=tcp://127.0.0.1:" + v.api}
	if v.member.NodeId != "" {
		args = append(args, "--tss-enabled=true", "--tss-state-dir="+v.tssHome, "--tss-node-id="+v.member.NodeId)
	}
	v.process = exec.Command(n.bin, args...)
	v.process.Stdout = v.log
	v.process.Stderr = v.log
	if e = v.process.Start(); e != nil {
		t.Fatal(e)
	}
	v.done = make(chan error, 1)
	go func(v *liveNode) { v.done <- v.process.Wait() }(v)
}
func (n *liveNetwork) crash(v *liveNode) {
	if v.process == nil {
		n.t.Fatal("node is not running")
	}
	if e := v.process.Process.Kill(); e != nil {
		n.t.Fatal(e)
	}
	select {
	case <-v.done:
	case <-time.After(15 * time.Second):
		n.t.Fatal("killed node did not exit")
	}
	v.process = nil
	if v.log != nil {
		_ = v.log.Close()
		v.log = nil
	}
}
func (n *liveNetwork) committee() []*liveNode {
	var members []*liveNode
	for _, v := range n.nodes {
		if v.member.NodeId != "" {
			members = append(members, v)
		}
	}
	return members
}
func TestLiveTSSNodeBootstrap(t *testing.T) {
	n := newLiveNetwork(t)
	for _, v := range n.nodes {
		if n.height(v) < 2 {
			t.Fatal("node not committed")
		}
	}
}

package bitcoin_test

// Opt-in, loopback-only executable fixtures. No production dependency, signer,
// admission bypass, reference checkout, or additional deployed binary is added.
import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	cmtjson "github.com/cometbft/cometbft/libs/json"
	cmtclient "github.com/cometbft/cometbft/rpc/client/http"
	cmttypes "github.com/cometbft/cometbft/types"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	testconstants "github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
	assettypes "github.com/dydxprotocol/v4-chain/protocol/x/assets/types"
	btypes "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

type voteNode struct {
	home, owner, rpc, grpc, p2p, id, logPath string
	metrics                                  string
	args                                     []string
	process                                  *exec.Cmd
	done                                     chan error
	log                                      *os.File
	gate                                     *bitcoinLinkGate
	stopped                                  bool
	sourceStateDir, observerStateDir         string
	tssMember                                btypes.TSSMember
}
type validatorNetwork struct {
	t                      *testing.T
	work, bin, core, chain string
	nodes                  []*voteNode
	coreCall               func(...string) []byte
	coreCallResult         func(...string) ([]byte, error)
	capture                *voteCapture
	credits                []expectedCredit
	stateAudit             uint32
	d8Indexer              *d8IndexerFixture
}
type expectedCredit struct {
	ID   string
	Vout uint32
}
type voteCapture struct {
	mu        sync.Mutex
	votes     []*cmttypes.Vote
	proposals []cmttypes.EventDataCompleteProposal
	blocks    map[string]*cmttypes.Block
}

func fixtureJSON(t *testing.T, path string, value any) {
	t.Helper()
	raw, e := json.MarshalIndent(value, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
}
func readFixtureJSON(t *testing.T, path string, value any) {
	t.Helper()
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(raw, value); e != nil {
		t.Fatal(e)
	}
}

func (n *validatorNetwork) start(v *voteNode, bitcoin bool) {
	n.t.Helper()
	args := append([]string(nil), v.args...)
	args = append(args, fmt.Sprintf("--btc-observer-enabled=%t", bitcoin))
	if os.Getenv("NAXA_D8_INDEXER_LIVE") == "1" {
		offchain := os.Getenv("NAXA_D8_T05_MARKET_LIVE") == "1" && v == n.nodes[0]
		args = append(args, "--indexer-kafka-conn-str=127.0.0.1:9092", fmt.Sprintf("--indexer-send-offchain-data=%t", offchain))
	}
	v.process = exec.Command(n.bin, args...)
	if os.Getenv("NAXA_D8_T05_MARKET_LIVE") == "1" {
		enabled := "0"
		if v == n.nodes[0] {
			enabled = "1"
		}
		v.process.Env = append(os.Environ(), "NAXA_SPOT_ORDERBOOK_ENABLED="+enabled)
	}
	v.process.Stdout = v.log
	v.process.Stderr = v.log
	if e := v.process.Start(); e != nil {
		n.t.Fatal(e)
	}
	v.done = make(chan error, 1)
	v.stopped = false
	go func(p *exec.Cmd, ch chan error) { ch <- p.Wait() }(v.process, v.done)
}
func (n *validatorNetwork) stop(v *voteNode) {
	n.t.Helper()
	if v.stopped {
		return
	}
	_ = v.process.Process.Signal(os.Interrupt)
	select {
	case e := <-v.done:
		v.stopped = true
		if e != nil {
			n.t.Errorf("node stop: %v", e)
		}
	case <-time.After(25 * time.Second):
		_ = v.process.Process.Kill()
		<-v.done
		v.stopped = true
		n.t.Error("node required forced cleanup")
	}
}
func rpcJSON(port, path string, out any) error {
	c := http.Client{Timeout: 3 * time.Second}
	r, e := c.Get("http://127.0.0.1:" + port + path)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(out)
}
func (n *validatorNetwork) height(v *voteNode) int64 {
	var r struct {
		Result struct {
			Sync struct {
				Height string `json:"latest_block_height"`
			} `json:"sync_info"`
		} `json:"result"`
	}
	if rpcJSON(v.rpc, "/status", &r) != nil {
		return 0
	}
	h, _ := strconv.ParseInt(r.Result.Sync.Height, 10, 64)
	return h
}

func startValidatorNetwork(t *testing.T, powers []int64) *validatorNetwork {
	t.Helper()
	if os.Getenv("NAXA_D13_LIVE_VOTING") != "1" {
		t.Skip("requires explicit NAXA_D13_LIVE_VOTING=1")
	}
	return startValidatorNetworkWithSpec(t, validatorNetworkSpec{ChainID: "naxa-d13-votes", Powers: powers, SeedRegistration: true})
}

// The caller owns opt-in selection. Legacy D13 defaults remain unchanged.
type validatorNetworkSpec struct {
	ChainID             string
	Powers              []int64
	SeedRegistration    bool
	ShortGovernance     bool
	DerivedRegistryOnly bool
	RegistryEntries     func(*validatorNetwork) []registry.Entry
	Issuance            *btypes.IssuanceParams
}

// Keep planned ports bound while other fixture listeners are being created.
// Merely remembering an ephemeral port after closing it lets a later P2P gate
// steal a node's gRPC port before that node starts.
func reserveVotePort(t *testing.T) (string, func()) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	release := func() { once.Do(func() { _ = l.Close() }) }
	t.Cleanup(release)
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port), release
}

func TestD15ReservedVotePort(t *testing.T) {
	port, release := reserveVotePort(t)
	if l, err := net.Listen("tcp", "127.0.0.1:"+port); err == nil {
		l.Close()
		t.Fatal("reserved node port can be stolen")
	}
	release()
	l, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatal("released port unavailable", err)
	}
	l.Close()
	release()
}

func startValidatorNetworkWithSpec(t *testing.T, spec validatorNetworkSpec) *validatorNetwork {
	t.Helper()
	powers := spec.Powers
	if spec.ChainID == "" || len(powers) < 3 {
		t.Fatal("isolated chain ID and at least three validators required")
	}
	bin, core, quota := os.Getenv("NAXA_NODE_BIN"), os.Getenv("NAXA_CORE_BIN"), os.Getenv("NAXA_P2P_QUOTA_ROOT")
	if bin == "" || core == "" || quota == "" {
		t.Fatal("explicit isolated node, Core and bounded filesystem required")
	}
	requireNodeDiskSpace(t, nodeStartupMinimumFree)
	n := &validatorNetwork{t: t, work: t.TempDir(), bin: bin, core: core, chain: spec.ChainID}
	keepPrivate := os.Getenv("NAXA_D19_KEEP_TEST_STATE") == "1"
	if keepPrivate {
		if os.Getenv("NAXA_D19_WITHDRAWAL_SETTLEMENT_LIVE") != "1" {
			t.Fatal("private state retention is restricted to isolated T05 admission")
		}
		root := "/home/peter/naxa-tss-validation-tools/d19-t05-debug"
		if err := os.Mkdir(root, 0700); err != nil && !os.IsExist(err) {
			t.Fatal(err)
		}
		info, err := os.Lstat(root)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm() != 0700 {
			t.Fatal("private test root must be a real 0700 directory", err)
		}
		n.work, err = os.MkdirTemp(root, "network-")
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("D19_PRIVATE_TEST_STATE retained outside documents: %s", n.work)
	}
	btc := filepath.Join(n.work, "core")
	if e := os.Mkdir(btc, 0700); e != nil {
		t.Fatal(e)
	}
	rpc, releaseCoreRPC := reserveVotePort(t)
	p2p, releaseCoreP2P := reserveVotePort(t)
	f, e := os.Create(filepath.Join(n.work, "core.log"))
	if e != nil {
		t.Fatal(e)
	}
	p := exec.Command(filepath.Join(core, "bitcoind"), "-regtest", "-datadir="+btc, "-server=1", "-listen=1", "-bind=127.0.0.1:"+p2p, "-port="+p2p, "-rpcport="+rpc, "-rpcbind=127.0.0.1", "-connect=0", "-discover=0", "-dnsseed=0", "-upnp=0", "-natpmp=0", "-blockfilterindex=basic", "-peerblockfilters=1", "-dbcache=32")
	p.Stdout, p.Stderr = f, f
	releaseCoreRPC()
	releaseCoreP2P()
	if e = p.Start(); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { done <- p.Wait() }()
	call := func(args ...string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return exec.CommandContext(ctx, filepath.Join(core, "bitcoin-cli"), append([]string{"-regtest", "-datadir=" + btc, "-rpcport=" + rpc, "-rpcconnect=127.0.0.1"}, args...)...).CombinedOutput()
	}
	n.coreCallResult = call
	n.coreCall = func(args ...string) []byte {
		t.Helper()
		out, e := call(args...)
		if e != nil {
			t.Fatalf("Core %s: %v %s", args[0], e, out)
		}
		return bytes.TrimSpace(out)
	}
	t.Cleanup(func() {
		_, _ = call("stop")
		select {
		case <-done:
		case <-time.After(15 * time.Second):
			_ = p.Process.Kill()
			<-done
			t.Error("Core forced cleanup")
		}
		_ = f.Close()
	})
	eventually(t, 20*time.Second, func() bool { _, e := call("getblockcount"); return e == nil })
	corePeer := "127.0.0.1:" + p2p
	var releaseNodes []func()
	for i := range powers {
		rpc, releaseRPC := reserveVotePort(t)
		grpc, releaseGRPC := reserveVotePort(t)
		p2p, releaseP2P := reserveVotePort(t)
		releaseNodes = append(releaseNodes, func() { releaseRPC(); releaseGRPC(); releaseP2P() })
		v := &voteNode{home: filepath.Join(n.work, fmt.Sprintf("node%d", i)), rpc: rpc, grpc: grpc, p2p: p2p}
		cli(t, bin, "init", fmt.Sprintf("btc-v%d", i), "--chain-id", n.chain, "--home", v.home)
		cli(t, bin, "keys", "add", "validator", "--keyring-backend", "test", "--home", v.home, "--output", "json")
		v.owner = string(cli(t, bin, "keys", "show", "validator", "-a", "--keyring-backend", "test", "--home", v.home))
		v.id = string(cli(t, bin, "comet", "show-node-id", "--home", v.home))
		v.gate = newBitcoinLinkGate(t, corePeer)
		if v.gate.target == "127.0.0.1:"+v.p2p {
			t.Fatal("Bitcoin gate targets a Comet port")
		}
		n.nodes = append(n.nodes, v)
	}
	for i, v := range n.nodes {
		for _, account := range n.nodes {
			cli(t, bin, "add-genesis-account", account.owner, "1000000000000000000000000stake,1000000000000000000000000adv4tnt", "--home", v.home)
		}
		cli(t, bin, "gentx", "validator", fmt.Sprintf("%dstake", powers[i]*1000000000000000000), "--chain-id", n.chain, "--keyring-backend", "test", "--home", v.home)
		if i != 0 {
			files, _ := filepath.Glob(filepath.Join(v.home, "config", "gentx", "*.json"))
			if len(files) != 1 {
				t.Fatal("one gentx required")
			}
			raw, e := os.ReadFile(files[0])
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(n.nodes[0].home, "config", "gentx", filepath.Base(files[0])), raw, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	cli(t, bin, "collect-gentxs", "--home", n.nodes[0].home)
	var genesis map[string]json.RawMessage
	readFixtureJSON(t, filepath.Join(n.nodes[0].home, "config", "genesis.json"), &genesis)
	var state map[string]json.RawMessage
	_ = json.Unmarshal(genesis["app_state"], &state)
	var template struct {
		State map[string]json.RawMessage `json:"app_state"`
	}
	_ = json.Unmarshal([]byte(testconstants.GenesisState), &template)
	state["marketmap"] = template.State["marketmap"]
	if spec.ShortGovernance {
		var gov map[string]json.RawMessage
		if e = json.Unmarshal(state["gov"], &gov); e != nil {
			t.Fatal(e)
		}
		var params map[string]json.RawMessage
		if e = json.Unmarshal(gov["params"], &params); e != nil {
			t.Fatal(e)
		}
		params["voting_period"] = json.RawMessage(`"30s"`)
		if os.Getenv("NAXA_D19_WITHDRAWAL_SIGNING_LIVE") == "1" {
			params["voting_period"] = json.RawMessage(`"90s"`)
		}
		if os.Getenv("NAXA_D8_INDEXER_LIVE") == "1" {
			params["voting_period"] = json.RawMessage(`"300s"`)
 if os.Getenv("NAXA_D8_T05_MARKET_LIVE")=="1"{params["voting_period"]=json.RawMessage(`"90s"`)}
		}
		params["max_deposit_period"] = json.RawMessage(`"60s"`)
		params["min_deposit"] = json.RawMessage(`[{"denom":"adv4tnt","amount":"1"}]`)
		gov["params"], _ = json.Marshal(params)
		state["gov"], _ = json.Marshal(gov)
	}
	var assets assettypes.GenesisState
	protoCodec := codec.NewProtoCodec(codectypes.NewInterfaceRegistry())
	if e := protoCodec.UnmarshalJSON(state["assets"], &assets); e != nil {
		t.Fatal(e)
	}
	asset, policy, metadata := btypes.IsolatedTestBTCAsset()
	if len(assets.Assets) == 1 {
		assets.Assets = append(assets.Assets, assettypes.Asset{Id: 1, Symbol: "ADV", Denom: "adv-test", DenomExponent: -6, AtomicResolution: -6})
		assets.AssetPolicies = append(assets.AssetPolicies, assettypes.AssetPolicy{AssetId: 1, Status: assettypes.AssetPolicyStatus_ASSET_POLICY_STATUS_ACTIVE, WithdrawalsEnabled: true})
		assets.AssetPolicyStates = append(assets.AssetPolicyStates, assettypes.AssetPolicyState{AssetId: 1, PolicyVersion: 1, LifecycleVersion: 1})
	}
	if len(assets.Assets) != 2 {
		t.Fatal("isolated BTC ID2 must be unused")
	}
	assets.Assets = append(assets.Assets, asset)
	assets.AssetPolicies = append(assets.AssetPolicies, policy)
	assets.AssetPolicyStates = append(assets.AssetPolicyStates, assettypes.AssetPolicyState{AssetId: 2, PolicyVersion: 1, LifecycleVersion: 1})
	state["assets"], e = protoCodec.MarshalJSON(&assets)
	if e != nil {
		t.Fatal(e)
	}
	var bank map[string]json.RawMessage
	_ = json.Unmarshal(state["bank"], &bank)
	var metas []json.RawMessage
	_ = json.Unmarshal(bank["denom_metadata"], &metas)
	m, _ := json.Marshal(metadata)
	metas = append(metas, m)
	bank["denom_metadata"], _ = json.Marshal(metas)
	state["bank"], _ = json.Marshal(bank)
	gen := chaincfg.RegressionNetParams.GenesisHash
	script := append([]byte{0, 20}, bytes.Repeat([]byte{1}, 20)...)
	owner := n.nodes[0].owner
	entry := registry.Entry{Recipient: owner, Script: script, CustodyKeyID: "test-root", DerivationReference: "test-path", GenerationReference: "test-proof", KeyEpoch: 1, RuleVersion: 1}
	cfg := registry.Config{Enabled: true, ChainID: n.chain, Network: "regtest", Genesis: gen[:], ScanAnchor: registry.Point{Hash: gen[:]}, Generators: []string{owner}, MaxAddresses: 100, Entries: []registry.Entry{entry}, ControlScripts: [][]byte{script}}
	if spec.RegistryEntries != nil {
		cfg.Entries = spec.RegistryEntries(n)
		cfg.ControlScripts = nil
		for _, approved := range cfg.Entries {
			cfg.ControlScripts = append(cfg.ControlScripts, bytes.Clone(approved.Script))
		}
	}
	if spec.DerivedRegistryOnly {
		if spec.SeedRegistration || spec.RegistryEntries != nil {
			t.Fatal("derived-only fixture cannot seed legacy addresses")
		}
		cfg.Enabled = false
		cfg.Entries = nil
		cfg.ControlScripts = nil
	}
	db, e := leveldb.Open(filepath.Join(n.work, "seed"))
	if e != nil {
		t.Fatal(e)
	}
	if e = registry.Init(db, cfg, nil); e != nil {
		t.Fatal(e)
	}
	if spec.SeedRegistration {
		block := registry.Block{Height: 1, Hash: bytes.Repeat([]byte{7}, 32)}
		if _, e = registry.Request(db, cfg.ChainID, owner, block); e != nil {
			t.Fatal(e)
		}
		if _, e = registry.Finalize(db, cfg.ChainID, owner, 1, entry, block, &cfg.ScanAnchor, 0, true); e != nil {
			t.Fatal(e)
		}
	}
	seed, e := registry.Export(db)
	if e != nil {
		t.Fatal(e)
	}
	_ = db.Close()
	bg := btypes.DefaultGenesis()
	bg.Params.Enabled = true
	bg.Params.Evidence.Enabled = true
	bg.Params.Issuance = btypes.DefaultIssuanceParams()
	bg.Params.Issuance.Enabled = true
	if spec.Issuance != nil {
		params := *spec.Issuance
		if err := params.Validate(); err != nil {
			t.Fatal("invalid explicit fixture issuance parameters", err)
		}
		bg.Params.Issuance = &params
	}
	bg.Registry = &btypes.RegistryGenesis{Config: btypes.RegistryConfigFromCore(cfg), Snapshot: seed}
	state["btcbridge"], _ = json.Marshal(bg)
	if os.Getenv(t06Live) == "1" {
		configureT06Genesis(t, n, state)
	}
	genesis["app_state"], _ = json.Marshal(state)
	for i, v := range n.nodes {
		fixtureJSON(t, filepath.Join(v.home, "config", "genesis.json"), genesis)
		configPath := filepath.Join(v.home, "config", "config.toml")
		config := string(mustRead(t, configPath))
		for old, value := range map[string]string{"allow_duplicate_ip = false": "allow_duplicate_ip = true", "addr_book_strict = true": "addr_book_strict = false"} {
			if !strings.Contains(config, old) {
				t.Fatalf("fixture config missing %s", old)
			}
			config = strings.ReplaceAll(config, old, value)
		}
		config = t07EnableMetrics(t, v, config)
		if e := os.WriteFile(configPath, []byte(config), 0600); e != nil {
			t.Fatal(e)
		}
		stateDir, e := os.MkdirTemp(quota, "d13-vote-")
		if e != nil {
			t.Fatal(e)
		}
		v.sourceStateDir, v.observerStateDir = stateDir, stateDir+"-observer"
		t.Cleanup(func() { _ = os.RemoveAll(stateDir); _ = os.RemoveAll(stateDir + "-observer") })
		var peers []string
		for j, w := range n.nodes {
			if i != j {
				peers = append(peers, w.id+"@127.0.0.1:"+w.p2p)
			}
		}
		v.logPath = filepath.Join(n.work, fmt.Sprintf("validator-%d.log", i))
		v.log, e = os.Create(v.logPath)
		if e != nil {
			t.Fatal(e)
		}
		v.args = []string{"start", "--home", v.home, "--grpc.address=127.0.0.1:" + v.grpc, "--rpc.laddr=tcp://127.0.0.1:" + v.rpc, "--p2p.laddr=tcp://127.0.0.1:" + v.p2p, "--p2p.seeds=", "--p2p.persistent_peers=" + strings.Join(peers, ","), "--p2p.pex=false", "--oracle.enabled=false", "--slinky-vote-extension-oracle-enabled=false", "--price-daemon-enabled=false", "--liquidation-daemon-enabled=false", "--bridge-daemon-enabled=false", "--panic-on-daemon-failure-enabled=false", "--unix-socket-address=" + filepath.Join(v.home, "daemon.sock"), "--btc-observer-height=-1", "--btc-observer-peers=" + v.gate.listener.Addr().String(), "--btc-observer-quota-root=" + quota, "--btc-observer-state-dir=" + stateDir, "--btc-observer-account=" + owner, "--log_format=json"}
		if os.Getenv(t06Live) == "1" {
			v.args = append(v.args, "--btc-withdrawal-broadcast-enabled=false", "--btc-withdrawal-broadcast-peers=127.0.0.1:"+p2p, "--btc-withdrawal-broadcast-state-dir="+filepath.Join(v.home, "payment-broadcast"))
		}
		api, releaseAPI := reserveVotePort(t)
		v.args = append(v.args, "--api.enable=true", "--api.address=tcp://127.0.0.1:"+api)
		// Explicit D19 shared-process admission; legacy D13/D15 fixtures keep
		// their original defaults. This initializes identity only, not a root.
		if os.Getenv("NAXA_D19_EMBED_TSS") == "1" {
			tssHome := filepath.Join(v.home, "tss")
			tssID := fmt.Sprintf("shared-%d", i)
			port, releaseTSS := reserveVotePort(t)
			registration := cli(t, bin, "init-tss-node", tssHome, n.chain, strings.Repeat("42", 32), tssID, fmt.Sprint(i+1), "/ip4/127.0.0.1/tcp/"+port)
			if e := json.Unmarshal(registration, &v.tssMember); e != nil {
				t.Fatal(e)
			}
			releaseTSS()
			v.args = append(v.args, "--tss-enabled=true", "--tss-state-dir="+tssHome, "--tss-node-id="+tssID)
			if os.Getenv("NAXA_D19_WITHDRAWAL_SIGNING_LIVE") == "1" {
				v.args = append(v.args, "--tss-withdrawal-signing-enabled=true")
			}
		}
		releaseNodes[i]()
		releaseAPI()
		n.start(v, true)
		t.Cleanup(func() {
			n.stop(v)
			_ = v.log.Close()
			n.retain(fmt.Sprintf("validator-%d.log.txt", i), mustRead(t, v.logPath))
		})
	}
	for _, v := range n.nodes {
		eventually(t, 120*time.Second, func() bool {
			select {
			case err := <-v.done:
				v.stopped = true
				t.Fatalf("validator exited during startup: %v; see retained log", err)
			default:
			}
			return n.height(v) >= 2
		})
	}
	if keepPrivate {
		type nodeState struct {
			Home, Owner, RPC, GRPC, P2P, LogPath string
			Args                                 []string
		}
		state := struct {
			Work, Bin, Core, Chain string
			CoreArgs               []string
			Nodes                  []nodeState
		}{Work: n.work, Bin: n.bin, Core: n.core, Chain: n.chain, CoreArgs: p.Args}
		for _, node := range n.nodes {
			state.Nodes = append(state.Nodes, nodeState{Home: node.home, Owner: node.owner, RPC: node.rpc, GRPC: node.grpc, P2P: node.p2p, LogPath: node.logPath, Args: node.args})
		}
		fixtureJSON(t, filepath.Join(n.work, "network-public.json"), state)
	}
	if os.Getenv("NAXA_D8_INDEXER_LIVE") == "1" {
		n.d8Indexer = startD8Indexer(t, n)
	}
	return n
}
func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func (n *validatorNetwork) retain(name string, raw []byte) {
	dir := os.Getenv("NAXA_NODE_ARTIFACT_DIR")
	if dir == "" {
		return
	}
	if !filepath.IsAbs(dir) {
		n.t.Error("absolute artifact directory required")
		return
	}
	dir = filepath.Join(dir, n.t.Name())
	if e := os.MkdirAll(dir, 0700); e != nil {
		n.t.Error(e)
		return
	}
	f, e := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		n.t.Error(e)
		return
	}
	_, e = f.Write(raw)
	ce := f.Close()
	if e != nil || ce != nil {
		n.t.Error(e, ce)
	}
}

func (n *validatorNetwork) captureVotes(powers []int64) {
	t := n.t
	v := n.nodes[0]
	c, e := cmtclient.New("http://127.0.0.1:"+v.rpc, "/websocket")
	if e != nil {
		t.Fatal(e)
	}
	if e = c.Start(); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	capture := &voteCapture{blocks: make(map[string]*cmttypes.Block)}
	n.capture = capture
	var wg sync.WaitGroup
	clients := []*cmtclient.HTTP{c}
	for _, query := range []string{"tm.event='Vote'", "tm.event='CompleteProposal'"} {
		ch, e := c.Subscribe(ctx, "d13-fixture", query, 4096)
		if e != nil {
			t.Fatal(e)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case event, ok := <-ch:
					if !ok {
						return
					}
					capture.mu.Lock()
					switch data := event.Data.(type) {
					case cmttypes.EventDataVote:
						copy := *data.Vote
						capture.votes = append(capture.votes, &copy)
					case cmttypes.EventDataCompleteProposal:
						capture.proposals = append(capture.proposals, data)
					}
					capture.mu.Unlock()
					if _, ok := event.Data.(cmttypes.EventDataCompleteProposal); ok {
						queryCtx, stop := context.WithTimeout(ctx, 2*time.Second)
						state, err := c.DumpConsensusState(queryCtx)
						stop()
						if err == nil {
							var round struct {
								Block *cmttypes.Block `json:"proposal_block"`
							}
							if cmtjson.Unmarshal(state.RoundState, &round) == nil && round.Block != nil {
								capture.mu.Lock()
								capture.blocks[fmt.Sprintf("%X", round.Block.Hash())] = round.Block
								capture.mu.Unlock()
							}
						}
					}
				}
			}
		}()
	}
	// A minority node's local nil vote can become stale before it reaches
	// node zero. Observe each real event bus; weight tallies still deduplicate
	// signer identities and verify signatures, never count observer copies.
	for _, node := range n.nodes[1:] {
		peer, e := cmtclient.New("http://127.0.0.1:"+node.rpc, "/websocket")
		if e != nil {
			t.Fatal(e)
		}
		if e = peer.Start(); e != nil {
			t.Fatal(e)
		}
		clients = append(clients, peer)
		ch, e := peer.Subscribe(ctx, "d13-local-fixture", "tm.event='Vote'", 4096)
		if e != nil {
			t.Fatal(e)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case event, ok := <-ch:
					if !ok {
						return
					}
					if data, ok := event.Data.(cmttypes.EventDataVote); ok {
						copy := *data.Vote
						capture.mu.Lock()
						capture.votes = append(capture.votes, &copy)
						capture.mu.Unlock()
					}
				}
			}
		}()
	}
	t.Cleanup(func() {
		cancel()
		for _, client := range clients {
			_ = client.Stop()
		}
		wg.Wait()
		capture.mu.Lock()
		defer capture.mu.Unlock()
		raw, _ := json.MarshalIndent(capture.votes, "", "  ")
		n.retain("signed-votes.json.txt", raw)
		raw, _ = json.MarshalIndent(capture.proposals, "", "  ")
		n.retain("complete-proposals.json.txt", raw)
		raw, _ = cmtjson.Marshal(capture.blocks)
		n.retain("actual-proposal-blocks.json.txt", raw)
	})
	ctx2, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	vs, e := c.Validators(ctx2, nil, nil, nil)
	if e != nil {
		t.Fatal(e)
	}
	var got []int64
	validatorRaw, marshalErr := cmtjson.Marshal(vs)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	n.retain("actual-validator-set.json.txt", validatorRaw)
	for _, val := range vs.Validators {
		got = append(got, val.VotingPower)
	}
	counts := map[int64]int{}
	for _, p := range powers {
		counts[p]++
	}
	for _, p := range got {
		counts[p]--
	}
	for _, v := range counts {
		if v != 0 {
			t.Fatalf("actual validator powers %v != %v", got, powers)
		}
	}
	t.Logf("actual validator set: chain=%s powers=%v", n.chain, got)
}

// send returns the actual signed transaction hash; inclusion is checked separately.
func (n *validatorNetwork) send(v *voteNode, args ...string) string {
	return n.sendFrom(v, n.nodes[0], args...)
}
func (n *validatorNetwork) sendFrom(v, signer *voteNode, args ...string) string {
	a := append([]string{"tx", "btcbridge"}, args...)
	return n.broadcast(v, signer, a)
}
func (n *validatorNetwork) broadcast(v, signer *voteNode, a []string) string {

	if os.Getenv("NAXA_D19_WITHDRAWAL_SIGNING_LIVE") == "1" {
		raw := cli(n.t, n.bin, "query", "auth", "account", signer.owner, "--node", "tcp://127.0.0.1:"+v.rpc, "--output", "json")
		number, sequence, e := d15SigningAccount(raw, signer.owner)
		if e != nil {
			n.t.Fatal(e)
		}
		n.retain(fmt.Sprintf("governance-signing-account-%d.json.txt", time.Now().UnixNano()), raw)
		a = append(a, "--account-number", number, "--sequence", sequence)
	}
	a = append(a, "--from", "validator", "--keyring-backend", "test", "--home", signer.home, "--chain-id", n.chain, "--node", "tcp://127.0.0.1:"+v.rpc, "--gas", "10000000", "--fees", "250000000000000000adv4tnt", "--broadcast-mode", "sync", "--yes", "--output", "json")
	var r struct {
		Code uint32 `json:"code"`
		Hash string `json:"txhash"`
		Log  string `json:"raw_log"`
	}
	out := cli(n.t, n.bin, a...)
	if e := json.Unmarshal(out, &r); e != nil || r.Code != 0 || r.Hash == "" {
		n.t.Fatalf("CheckTx: %s %v", out, e)
	}
	return r.Hash
}
func (n *validatorNetwork) committed(v *voteNode, hash string) (int64, bool) {
	var r struct {
		Result struct {
			Hash     string `json:"hash"`
			Height   string `json:"height"`
			TxResult struct {
				Code uint32 `json:"code"`
				Log  string `json:"log"`
			} `json:"tx_result"`
		} `json:"result"`
	}
	if rpcJSON(v.rpc, "/tx?hash=0x"+hash, &r) != nil || !strings.EqualFold(hash, r.Result.Hash) {
		return 0, false
	}
	if r.Result.TxResult.Code != 0 {
		n.t.Fatalf("DeliverTx %d: %s", r.Result.TxResult.Code, r.Result.TxResult.Log)
	}
	h, _ := strconv.ParseInt(r.Result.Height, 10, 64)
	return h, h > 0
}

func (n *validatorNetwork) depositBundle() string {
	t := n.t
	startHeight, e := strconv.ParseInt(string(n.coreCall("getblockcount")), 10, 64)
	if e != nil {
		t.Fatal(e)
	}
	if startHeight == 0 {
		n.coreCall("createwallet", "d13-fixture")
		n.coreCall("settxfee", "0.00001")
	}
	// bitcoin-cli prints string results without JSON quotation.
	walletAddress := string(n.coreCall("getnewaddress"))
	if startHeight == 0 {
		n.coreCall("generatetoaddress", "101", walletAddress)
	}
	address, _ := btcutil.NewAddressWitnessPubKeyHash(bytes.Repeat([]byte{1}, 20), &chaincfg.RegressionNetParams)
	id := string(n.coreCall("sendtoaddress", address.EncodeAddress(), "0.00002"))
	n.coreCall("generatetoaddress", "2", walletAddress)
	endHeight, e := strconv.ParseInt(string(n.coreCall("getblockcount")), 10, 64)
	if e != nil {
		t.Fatal(e)
	}
	var blocks []*wire.MsgBlock
	var headers []string
	for h := int64(1); h <= endHeight; h++ {
		hash := string(n.coreCall("getblockhash", strconv.FormatInt(h, 10)))
		raw, e := hex.DecodeString(string(n.coreCall("getblock", hash, "0")))
		if e != nil {
			t.Fatal(e)
		}
		b := new(wire.MsgBlock)
		if e = b.Deserialize(bytes.NewReader(raw)); e != nil {
			t.Fatal(e)
		}
		blocks = append(blocks, b)
		var header bytes.Buffer
		_ = b.Header.Serialize(&header)
		if h > startHeight {
			headers = append(headers, hex.EncodeToString(header.Bytes()))
		}
	}
	var deposit, previous *wire.MsgTx
	var depositBlock, previousBlock *wire.MsgBlock
	var index, previousIndex uint32
	for _, b := range blocks {
		for i, tx := range b.Transactions {
			if tx.TxHash().String() == id {
				deposit, depositBlock, index = tx, b, uint32(i)
			}
		}
	}
	if deposit == nil {
		t.Fatal("real wallet deposit missing")
	}
	if len(deposit.TxIn) != 1 {
		t.Fatal("fixture requires one mature external prevout")
	}
	for _, b := range blocks {
		for i, tx := range b.Transactions {
			if tx.TxHash() == deposit.TxIn[0].PreviousOutPoint.Hash {
				previous, previousBlock = tx, b
				previousIndex = uint32(i)
			}
		}
	}
	if previous == nil {
		t.Fatal("mature input transaction missing")
	}
	makeProof := func(tx *wire.MsgTx, b *wire.MsgBlock, i uint32) btypes.MsgSubmitTxEvidence {
		var raw bytes.Buffer
		_ = tx.Serialize(&raw)
		bh := b.BlockHash()
		gen := chaincfg.RegressionNetParams.GenesisHash
		var nodes []chainhash.Hash
		for _, tx := range b.Transactions {
			nodes = append(nodes, tx.TxHash())
		}
		var siblings [][]byte
		position := int(i)
		for len(nodes) > 1 {
			if len(nodes)%2 != 0 {
				nodes = append(nodes, nodes[len(nodes)-1])
			}
			sibling := nodes[position^1]
			siblings = append(siblings, append([]byte(nil), sibling[:]...))
			var next []chainhash.Hash
			for j := 0; j < len(nodes); j += 2 {
				pair := append(append([]byte(nil), nodes[j][:]...), nodes[j+1][:]...)
				next = append(next, chainhash.DoubleHashH(pair))
			}
			nodes = next
			position /= 2
		}
		return btypes.MsgSubmitTxEvidence{Network: "regtest", RuleVersion: 1, BitcoinGenesis: gen[:], BlockHash: bh[:], TxIndex: i, RawTx: raw.Bytes(), MerkleSiblings: siblings}
	}
	pp := makeProof(previous, previousBlock, previousIndex)
	dp := makeProof(deposit, depositBlock, index)
	pid, did := previous.TxHash(), deposit.TxHash()
	gen := chaincfg.RegressionNetParams.GenesisHash
	var output uint32
	found := false
	for i, o := range deposit.TxOut {
		if bytes.Equal(o.PkScript, append([]byte{0, 20}, bytes.Repeat([]byte{1}, 20)...)) {
			output = uint32(i)
			found = true
			if o.Value != 2000 {
				t.Fatal("wrong deposit amount")
			}
		}
	}
	if !found {
		t.Fatal("deposit output missing")
	}
	credit := btypes.MsgCreditDeposit{RuleVersion: 1, Vout: output, TxRef: &btypes.TxEvidenceRef{BitcoinGenesis: gen[:], BlockHash: dp.BlockHash, TxIndex: index, Txid: did[:]}, PrevoutRefs: []btypes.TxEvidenceRef{{BitcoinGenesis: gen[:], BlockHash: pp.BlockHash, TxIndex: previousIndex, Txid: pid[:]}}}
	path := filepath.Join(n.work, "deposit-"+did.String()+".json")
	n.credits = append(n.credits, expectedCredit{did.String(), output})
	fixtureJSON(t, path, map[string]any{"version": 1, "network": "regtest", "proofs": []btypes.MsgSubmitTxEvidence{pp, dp}, "credits": []btypes.MsgCreditDeposit{credit}})
	hash := n.send(n.nodes[0], append([]string{"submit-headers"}, headers...)...)
	eventually(t, 90*time.Second, func() bool { _, ok := n.committed(n.nodes[0], hash); return ok })
	return path
}

func TestLiveD13VotingAndLaggingReplay(t *testing.T) {
	for _, powers := range [][]int64{{1, 1, 1, 1}, {4, 3, 2}} {
		name := "equal-four"
		if len(powers) == 3 {
			name = "weighted-nine"
		}
		t.Run(name, func(t *testing.T) {
			n := startValidatorNetwork(t, powers)
			n.captureVotes(powers)
			if os.Getenv("NAXA_D13_DYNAMIC") == "1" {
				if len(powers) != 3 {
					t.Fatal("dynamic power scenario requires the weighted network")
				}
				n.delegateAndWaitPower()
				powers = append([]int64(nil), powers...)
				powers[1] = 4
			}
			// Initially only nodes 0 and the last node have Bitcoin. For 4/3/2
			// this is exactly 6/9, not a strict two-thirds majority.
			for i := 1; i < len(n.nodes)-1; i++ {
				n.nodes[i].gate.setEnabled(false)
			}
			bundle := n.depositBundle()
			hash := n.send(n.nodes[0], "deposit-btc", bundle)
			t.Logf("deposit CheckTx hash=%s; waiting for real rejected proposals", hash)
			n.assertRejectedRounds(hash)
			ordinary := n.broadcast(n.nodes[0], n.nodes[len(n.nodes)-1], []string{"tx", "bank", "send", n.nodes[len(n.nodes)-1].owner, n.nodes[0].owner, "1adv4tnt"})
			eventually(t, 60*time.Second, func() bool { _, ok := n.committed(n.nodes[0], ordinary); return ok })
			var supply struct {
				Amount struct {
					Amount string `json:"amount"`
				} `json:"amount"`
			}
			out := cli(t, n.bin, "query", "bank", "total-supply-of", "naxabtc", "--node", "tcp://127.0.0.1:"+n.nodes[0].rpc, "--output", "json")
			if e := json.Unmarshal(out, &supply); e != nil || supply.Amount.Amount != "0" {
				t.Fatalf("premature credit: %s %v", out, e)
			}
			t.Log("ordinary signed SDK transfer committed while BTC deposit remained uncredited")
			// 3/4 or 7/9 becomes ready; retain one genuinely Bitcoin-lagging
			// validator. In the weighted case disable power 2 before enabling 3.
			lagging := n.nodes[len(n.nodes)-1]
			if len(powers) == 4 {
				lagging = n.nodes[2]
			} else {
				lagging.gate.setEnabled(false)
				address, _ := btcutil.NewAddressWitnessPubKeyHash(bytes.Repeat([]byte{3}, 20), &chaincfg.RegressionNetParams)
				n.coreCall("generatetoaddress", "1", address.EncodeAddress())
				bh := string(n.coreCall("getblockhash", "104"))
				raw := string(n.coreCall("getblockheader", bh, "false"))
				h := n.sendFrom(n.nodes[0], n.nodes[2], "submit-headers", raw)
				eventually(t, 60*time.Second, func() bool { _, ok := n.committed(n.nodes[0], h); return ok })
			}
			n.nodes[1].gate.setEnabled(true)
			var height int64
			eventually(t, 180*time.Second, func() bool { var ok bool; height, ok = n.committed(n.nodes[0], hash); return ok })
			n.verifyCommittedVotes(height, powers)
			n.assertLaggingNilVote(height, lagging)
			eventually(t, 60*time.Second, func() bool { return n.height(lagging) > height })
			n.assertSameState(height)
			n.stop(lagging)
			secondBundle := n.depositBundle()
			secondHash := n.send(n.nodes[0], "deposit-btc", secondBundle)
			var secondHeight int64
			eventually(t, 180*time.Second, func() bool { var ok bool; secondHeight, ok = n.committed(n.nodes[0], secondHash); return ok })
			n.verifyCommittedVotes(secondHeight, powers)
			n.start(lagging, false)
			eventually(t, 120*time.Second, func() bool { return n.height(lagging) > secondHeight+1 })
			n.assertSameState(secondHeight)
			n.startReplayFullNode()
			eventually(t, 120*time.Second, func() bool { return n.height(n.nodes[len(n.nodes)-1]) > secondHeight+1 })
			n.assertSameState(secondHeight)
			full := n.nodes[len(n.nodes)-1]
			var fullStatus struct {
				Result struct {
					Validator struct {
						Power string `json:"voting_power"`
					} `json:"validator_info"`
				} `json:"result"`
			}
			if e := rpcJSON(full.rpc, "/status", &fullStatus); e != nil || fullStatus.Result.Validator.Power != "0" {
				t.Fatalf("fresh replay node must not be a validator: %v %+v", e, fullStatus)
			}
			if _, e := os.Stat(filepath.Join(full.home, "unused-btc-state")); !os.IsNotExist(e) {
				t.Fatal("BTC-disabled replay opened a source state directory", e)
			}
			for _, v := range n.nodes {
				children := bytes.TrimSpace(mustRead(t, fmt.Sprintf("/proc/%d/task/%d/children", v.process.Process.Pid, v.process.Process.Pid)))
				if len(children) != 0 {
					t.Fatalf("node launched a child process: %s", children)
				}
			}
			t.Logf("real credits at heights=%d,%d; lagging validator replayed missed credit with BTC disabled; fresh non-validator replay matched", height, secondHeight)
		})
	}
}

// A new, non-validator home has no Bitcoin state, no validator-set membership,
// and no prior application database. It must reconstruct the committed credit.
func (n *validatorNetwork) startReplayFullNode() {
	t := n.t
	first := n.nodes[0]
	v := &voteNode{home: filepath.Join(n.work, "replay-fullnode"), rpc: freePort(t), grpc: freePort(t), p2p: freePort(t), owner: first.owner}
	cli(t, n.bin, "init", "btc-replay-fullnode", "--chain-id", n.chain, "--home", v.home)
	for _, name := range []string{"genesis.json", "config.toml"} {
		if e := os.WriteFile(filepath.Join(v.home, "config", name), mustRead(t, filepath.Join(first.home, "config", name)), 0600); e != nil {
			t.Fatal(e)
		}
	}
	v.args = append([]string(nil), first.args...)
	for i, a := range v.args {
		switch {
		case i > 0 && v.args[i-1] == "--home":
			v.args[i] = v.home
		case strings.HasPrefix(a, "--grpc.address="):
			v.args[i] = "--grpc.address=127.0.0.1:" + v.grpc
		case strings.HasPrefix(a, "--api.address="):
			v.args[i] = "--api.address=tcp://127.0.0.1:" + freePort(t)
		case strings.HasPrefix(a, "--rpc.laddr="):
			v.args[i] = "--rpc.laddr=tcp://127.0.0.1:" + v.rpc
		case strings.HasPrefix(a, "--p2p.laddr="):
			v.args[i] = "--p2p.laddr=tcp://127.0.0.1:" + v.p2p
		case strings.HasPrefix(a, "--p2p.persistent_peers="):
			v.args[i] = "--p2p.persistent_peers=" + first.id + "@127.0.0.1:" + first.p2p
		case strings.HasPrefix(a, "--unix-socket-address="):
			v.args[i] = "--unix-socket-address=" + filepath.Join(v.home, "daemon.sock")
		case strings.HasPrefix(a, "--btc-observer-state-dir="):
			v.args[i] = "--btc-observer-state-dir=" + filepath.Join(v.home, "unused-btc-state")
		}
	}
	v.logPath = filepath.Join(n.work, "replay-fullnode.log")
	var e error
	v.log, e = os.Create(v.logPath)
	if e != nil {
		t.Fatal(e)
	}
	n.start(v, false)
	n.nodes = append(n.nodes, v)
	t.Cleanup(func() { n.stop(v); _ = v.log.Close(); n.retain("replay-fullnode.log.txt", mustRead(t, v.logPath)) })
}

func (n *validatorNetwork) validators() map[string]*cmttypes.Validator {
	t := n.t
	c, e := cmtclient.New("http://127.0.0.1:"+n.nodes[0].rpc, "/websocket")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r, e := c.Validators(ctx, nil, nil, nil)
	if e != nil {
		t.Fatal(e)
	}
	out := map[string]*cmttypes.Validator{}
	for _, v := range r.Validators {
		out[fmt.Sprintf("%X", v.Address)] = v
	}
	return out
}
func (n *validatorNetwork) verifiedVote(v *cmttypes.Vote, validators map[string]*cmttypes.Validator) *cmttypes.Validator {
	n.t.Helper()
	validator := validators[fmt.Sprintf("%X", v.ValidatorAddress)]
	if validator == nil || !validator.PubKey.VerifySignature(cmttypes.VoteSignBytes(n.chain, v.ToProto()), v.Signature) {
		n.t.Fatal("invalid real consensus vote signature")
	}
	return validator
}
func (n *validatorNetwork) assertRejectedRounds(txHash string) {
	t := n.t
	validators := n.validators()
	total := int64(0)
	for _, v := range validators {
		total += v.VotingPower
	}
	eventually(t, 150*time.Second, func() bool {
		n.capture.mu.Lock()
		defer n.capture.mu.Unlock()
		for blockHash, block := range n.capture.blocks {
			contains := false
			for _, tx := range block.Txs {
				if strings.EqualFold(fmt.Sprintf("%X", tx.Hash()), txHash) {
					contains = true
				}
			}
			if !contains {
				continue
			}
			for _, proposal := range n.capture.proposals {
				if proposal.Height != block.Height || fmt.Sprintf("%X", proposal.BlockID.Hash) != blockHash {
					continue
				}
				nilPower, blockPower := int64(0), int64(0)
				seen := map[string]bool{}
				for _, v := range n.capture.votes {
					if v.Height != proposal.Height || v.Round != proposal.Round || v.Type != 1 {
						continue
					}
					val := n.verifiedVote(v, validators)
					key := fmt.Sprintf("%X", v.ValidatorAddress)
					if seen[key] {
						continue
					}
					seen[key] = true
					if len(v.BlockID.Hash) == 0 {
						nilPower += val.VotingPower
					} else if fmt.Sprintf("%X", v.BlockID.Hash) == blockHash {
						blockPower += val.VotingPower
					}
				}
				want := int64(2)
				if len(n.nodes) == 3 {
					want = 6
				}
				if nilPower*3 >= total && blockPower == want && blockPower*3 <= 2*total {
					if _, ok := n.committed(n.nodes[0], txHash); ok {
						t.Fatal("deposit committed without strict supermajority")
					}
					t.Logf("signed rejected deposit proposal: height=%d round=%d hash=%s block-prevote=%d/%d nil-prevote=%d/%d", proposal.Height, proposal.Round, blockHash, blockPower, total, nilPower, total)
					return true
				}
			}
		}
		return false
	})
}
func (n *validatorNetwork) verifyCommittedVotes(height int64, powers []int64, exactPower ...int64) {
	t := n.t
	c, e := cmtclient.New("http://127.0.0.1:"+n.nodes[0].rpc, "/websocket")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, e := c.Commit(ctx, &height)
	if e != nil {
		t.Fatal(e)
	}
	vs, e := c.Validators(ctx, &height, nil, nil)
	if e != nil {
		t.Fatal(e)
	}
	set := cmttypes.NewValidatorSet(vs.Validators)
	if e = set.VerifyCommitLight(n.chain, r.Commit.BlockID, height, r.Commit); e != nil {
		t.Fatal(e)
	}
	var signed, total int64
	for _, v := range vs.Validators {
		total += v.VotingPower
	}
	for i, sig := range r.Commit.Signatures {
		if sig.BlockIDFlag == cmttypes.BlockIDFlagCommit {
			vote := r.Commit.GetVote(int32(i))
			n.verifiedVote(vote, n.validators())
			signed += vs.Validators[i].VotingPower
		}
	}
	if signed*3 <= total*2 {
		t.Fatalf("commit lacks strict >2/3: %d/%d", signed, total)
	}
	want := int64(3)
	if len(powers) == 3 {
		want = powers[0] + powers[1]
	}
	if len(exactPower) == 1 {
		want = exactPower[0]
	}
	if want > 0 && signed != want {
		t.Fatalf("expected isolated successful voting power %d/%d, got %d/%d", want, total, signed, total)
	}
	raw, _ := cmtjson.MarshalIndent(r, "", "  ")
	n.retain(fmt.Sprintf("verified-commit-height-%d.json.txt", height), raw)
	t.Logf("verified real signed commit: height=%d round=%d power=%d/%d block=%X", height, r.Commit.Round, signed, total, r.Commit.BlockID.Hash)
}

// Exercise an actual staking update, then wait for the Comet validator set to
// reflect it. Never patch a running node's consensus state or validator files.
func (n *validatorNetwork) delegateAndWaitPower() {
	t := n.t
	target := n.nodes[1]
	operator := string(cli(t, n.bin, "keys", "show", "validator", "-a", "--bech", "val", "--keyring-backend", "test", "--home", target.home))
	var status struct {
		Result struct {
			Validator struct {
				Address string `json:"address"`
			} `json:"validator_info"`
		} `json:"result"`
	}
	if e := rpcJSON(target.rpc, "/status", &status); e != nil || status.Result.Validator.Address == "" {
		t.Fatal("validator identity missing", e)
	}
	before := n.validators()
	raw, e := cmtjson.Marshal(before)
	if e != nil {
		t.Fatal(e)
	}
	n.retain("dynamic-validators-before.json.txt", raw)
	hash := n.broadcast(n.nodes[0], n.nodes[0], []string{"tx", "staking", "delegate", operator, "1000000000000000000stake"})
	var committed int64
	eventually(t, 60*time.Second, func() bool { var ok bool; committed, ok = n.committed(n.nodes[0], hash); return ok })
	var effective int64
	eventually(t, 60*time.Second, func() bool {
		vs := n.validators()
		total := int64(0)
		for _, v := range vs {
			total += v.VotingPower
		}
		v := vs[strings.ToUpper(status.Result.Validator.Address)]
		if v != nil && v.VotingPower == 4 && total == 10 {
			effective = n.height(n.nodes[0])
			return effective >= committed+2
		}
		return false
	})
	after := n.validators()
	raw, e = cmtjson.Marshal(after)
	if e != nil {
		t.Fatal(e)
	}
	n.retain("dynamic-validators-after.json.txt", raw)
	metadata := map[string]any{"staking_tx": hash, "committed_height": committed, "observed_effective_height": effective, "operator": operator, "consensus_address": status.Result.Validator.Address, "old_power": 3, "new_power": 4, "old_total": 9, "new_total": 10}
	raw, e = json.Marshal(metadata)
	if e != nil {
		t.Fatal(e)
	}
	n.retain("dynamic-update.json.txt", raw)
	t.Logf("real staking update: tx=%s committed=%d observed_effective=%d target=3->4 total=9->10", hash, committed, effective)
}
func (n *validatorNetwork) assertLaggingNilVote(height int64, v *voteNode) {
	t := n.t
	var status struct {
		Result struct {
			Validator struct {
				Address string `json:"address"`
			} `json:"validator_info"`
		} `json:"result"`
	}
	if e := rpcJSON(v.rpc, "/status", &status); e != nil || status.Result.Validator.Address == "" {
		t.Fatal("lagging validator identity unavailable", e)
	}
	validators := n.validators()
	eventually(t, 30*time.Second, func() bool {
		n.capture.mu.Lock()
		defer n.capture.mu.Unlock()
		for _, vote := range n.capture.votes {
			if vote.Height == height && vote.Type == 1 && len(vote.BlockID.Hash) == 0 && strings.EqualFold(fmt.Sprintf("%X", vote.ValidatorAddress), status.Result.Validator.Address) {
				n.verifiedVote(vote, validators)
				return true
			}
		}
		return false
	})
	if !bytes.Contains(mustRead(t, v.logPath), []byte("BTC_LOCAL_ADMISSION_REJECT")) {
		t.Fatal("missing real local BTC admission rejection")
	}
	t.Logf("Bitcoin-lagging validator %s signed nil prevote at committed height %d", status.Result.Validator.Address, height)
}
func (n *validatorNetwork) assertSameState(height int64) {
	t := n.t
	n.stateAudit++
	var baseline []byte
	for i, v := range n.nodes {
		// Header H+1 commits the application state after executing H.
		var block struct {
			Result struct {
				Block struct {
					Header struct {
						AppHash string `json:"app_hash"`
					} `json:"header"`
				} `json:"block"`
			} `json:"result"`
		}
		if e := rpcJSON(v.rpc, fmt.Sprintf("/block?height=%d", height+1), &block); e != nil || block.Result.Block.Header.AppHash == "" {
			t.Fatal("historical AppHash missing", e)
		}
		var state []json.RawMessage
		queries := [][]string{{"bank", "balances", n.nodes[0].owner}, {"bank", "total-supply-of", "naxabtc"}, {"btcbridge", "reserve-summary"}}
		for _, credit := range n.credits {
			for _, kind := range []string{"credit", "source"} {
				queries = append(queries, []string{"btcbridge", kind, credit.ID, strconv.FormatUint(uint64(credit.Vout), 10)})
			}
		}
		for _, args := range queries {
			a := append([]string{"query"}, args...)
			a = append(a, "--node", "tcp://127.0.0.1:"+v.rpc, "--height", strconv.FormatInt(height, 10), "--output", "json")
			out := cli(t, n.bin, a...)
			var compact bytes.Buffer
			if e := json.Compact(&compact, out); e != nil {
				t.Fatal(e)
			}
			state = append(state, append([]byte(nil), compact.Bytes()...))
		}
		if e := validateCreditState(state, height, n.nodes[0].owner, n.credits); e != nil {
			t.Fatal(e)
		}
		raw, _ := json.Marshal(struct {
			AppHash string
			State   []json.RawMessage
		}{block.Result.Block.Header.AppHash, state})
		if i == 0 {
			baseline = raw
		} else if !bytes.Equal(raw, baseline) {
			t.Fatalf("node %d differs at height %d: %s != %s", i, height, raw, baseline)
		}
		n.retain(fmt.Sprintf("state-%d-height-%d-node-%d-%d.json.txt", n.stateAudit, height, i, v.process.Process.Pid), raw)
	}
}

// Explicit assertions prevent equality between equally wrong replicas, and do
// not mistake a matching number inside some other field for the bank supply.
func validateCreditState(state []json.RawMessage, height int64, recipient string, credits []expectedCredit) error {
	if len(credits) == 0 || len(state) != 3+2*len(credits) {
		return fmt.Errorf("missing queried ledger state")
	}
	want := strconv.Itoa(2000 * len(credits))
	var balance struct {
		Balances []struct{ Denom, Amount string }
	}
	if e := json.Unmarshal(state[0], &balance); e != nil {
		return e
	}
	amount := ""
	for _, coin := range balance.Balances {
		if coin.Denom == "naxabtc" {
			if amount != "" {
				return fmt.Errorf("duplicate bank balance")
			}
			amount = coin.Amount
		}
	}
	if amount != want {
		return fmt.Errorf("bank balance %s != %s", amount, want)
	}
	var supply struct {
		Amount struct{ Denom, Amount string }
	}
	if e := json.Unmarshal(state[1], &supply); e != nil {
		return e
	}
	if supply.Amount.Denom != "naxabtc" || supply.Amount.Amount != want {
		return fmt.Errorf("wrong bank supply %+v", supply)
	}
	pc := codec.NewProtoCodec(codectypes.NewInterfaceRegistry())
	var reserve btypes.QueryReserveSummaryResponse
	if e := pc.UnmarshalJSON(state[2], &reserve); e != nil {
		return e
	}
	expected := uint64(2000 * len(credits))
	if reserve.ReserveSat != expected || reserve.SupplySat != expected || reserve.DeficitSat != 0 || reserve.Paused || reserve.Reconciling || reserve.ObservedReserveStatus != "NOT_INDEPENDENTLY_OBSERVED" {
		return fmt.Errorf("wrong book reserve state: %+v", reserve)
	}
	journals := map[uint64]bool{}
	for i, expected := range credits {
		var credit btypes.QueryCreditResponse
		var source btypes.QuerySourceResponse
		if e := pc.UnmarshalJSON(state[3+2*i], &credit); e != nil {
			return e
		}
		if e := pc.UnmarshalJSON(state[4+2*i], &source); e != nil {
			return e
		}
		id, e := chainhash.NewHashFromStr(expected.ID)
		if e != nil {
			return e
		}
		c := credit.Credit
		gen := chaincfg.RegressionNetParams.GenesisHash
		if c == nil || !bytes.Equal(c.BitcoinGenesis, gen[:]) || !bytes.Equal(c.Txid, id[:]) || c.Vout != expected.Vout || c.Recipient != recipient || c.AmountSat != 2000 || c.Height == 0 || c.Height > uint64(height) || c.JournalId == 0 || journals[c.JournalId] {
			return fmt.Errorf("wrong permanent credit %s", expected.ID)
		}
		journals[c.JournalId] = true
		if source.AmountSat != 2000 || !source.Active || !source.Credited || source.Restricted {
			return fmt.Errorf("wrong credited source %s", expected.ID)
		}
	}
	return nil
}

// Re-check archived real-process query responses with the same strict validator.
// This is an evidence audit, never a replacement for running the live network.
func TestD13RecordedStateAudit(t *testing.T) {
	root := os.Getenv("NAXA_D13_AUDIT_ROOT")
	if root == "" {
		t.Skip("requires explicit real-process evidence root")
	}
	count := 0
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasPrefix(d.Name(), "state-") || !strings.HasSuffix(d.Name(), ".json.txt") {
			return nil
		}
		var audit, node, pid uint32
		var height int64
		if _, e := fmt.Sscanf(d.Name(), "state-%d-height-%d-node-%d-%d.json.txt", &audit, &height, &node, &pid); e != nil {
			return e
		}
		var saved struct {
			AppHash string
			State   []json.RawMessage
		}
		readFixtureJSON(t, path, &saved)
		if saved.AppHash == "" || len(saved.State) < 5 || (len(saved.State)-3)%2 != 0 {
			return fmt.Errorf("incomplete historical state %s", path)
		}
		pc := codec.NewProtoCodec(codectypes.NewInterfaceRegistry())
		var expected []expectedCredit
		recipient := ""
		for i := 3; i < len(saved.State); i += 2 {
			var credit btypes.QueryCreditResponse
			if e := pc.UnmarshalJSON(saved.State[i], &credit); e != nil {
				return e
			}
			if credit.Credit == nil {
				return fmt.Errorf("missing credit")
			}
			id, e := chainhash.NewHash(credit.Credit.Txid)
			if e != nil {
				return e
			}
			expected = append(expected, expectedCredit{id.String(), credit.Credit.Vout})
			if recipient == "" {
				recipient = credit.Credit.Recipient
			}
		}
		if e := validateCreditState(saved.State, height, recipient, expected); e != nil {
			return fmt.Errorf("%s: %w", path, e)
		}
		count++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		t.Fatal("no historical state evidence found")
	}
	t.Logf("strictly audited %d real-process state records", count)
}

func TestD13StateAuditRejectsEquallyWrongReplicas(t *testing.T) {
	pc := codec.NewProtoCodec(codectypes.NewInterfaceRegistry())
	gen := chaincfg.RegressionNetParams.GenesisHash
	id := chainhash.Hash{1}
	recipient := "fixture-recipient"
	credit := &btypes.QueryCreditResponse{Credit: &btypes.CreditView{BitcoinGenesis: gen[:], Txid: id[:], Recipient: recipient, AmountSat: 2000, Height: 3, JournalId: 1}}
	rawCredit, e := pc.MarshalJSON(credit)
	if e != nil {
		t.Fatal(e)
	}
	state := []json.RawMessage{json.RawMessage(`{"balances":[{"denom":"naxabtc","amount":"2000"}]}`), json.RawMessage(`{"amount":{"denom":"naxabtc","amount":"2000"}}`), json.RawMessage(`{"reserve_sat":"2000","supply_sat":"2000","observed_reserve_status":"NOT_INDEPENDENTLY_OBSERVED"}`), rawCredit, json.RawMessage(`{"amount_sat":"2000","active":true,"credited":true}`)}
	expected := []expectedCredit{{id.String(), 0}}
	if e := validateCreditState(state, 3, recipient, expected); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []struct {
		name  string
		index int
		raw   json.RawMessage
	}{
		{"balance", 0, json.RawMessage(`{"balances":[{"denom":"naxabtc","amount":"0"}]}`)},
		{"supply", 1, json.RawMessage(`{"amount":{"denom":"naxabtc","amount":"0"}}`)},
		{"reserve", 2, json.RawMessage(`{"reserve_sat":"0","supply_sat":"2000"}`)},
		{"marker", 3, json.RawMessage(`{}`)},
		{"source", 4, json.RawMessage(`{"amount_sat":"2000","active":true,"credited":false}`)},
	} {
		t.Run(bad.name, func(t *testing.T) {
			copy := append([]json.RawMessage(nil), state...)
			copy[bad.index] = bad.raw
			if validateCreditState(copy, 3, recipient, expected) == nil {
				t.Fatal("equally wrong state accepted")
			}
		})
	}
}

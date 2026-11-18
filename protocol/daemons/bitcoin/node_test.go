package bitcoin_test

// Real executables are used only as isolated test fixtures. The deployed node
// itself never launches a helper, Core, or another executable.
import (
	"bytes"
	"context"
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
	"testing"
	"time"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	testconstants "github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
	btypes "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func freePort(t *testing.T) string {
	t.Helper()
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}
func cli(t *testing.T, bin string, args ...string) []byte {
	t.Helper()
	timeout := 30 * time.Second
	if os.Getenv("NAXA_D8_INDEXER_LIVE") == "1" {
		timeout = 90 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, e := exec.CommandContext(ctx, bin, args...).CombinedOutput()
	if e != nil {
		if args[0] == "keys" {
			t.Fatalf("fixture key CLI failed: %v", e)
		}
		command := args[0]
		if command == "query" && len(args) >= 3 {
			command = strings.Join(args[:3], " ")
		}
		t.Fatalf("fixture CLI failed (%s): %v (context=%v): %s", command, e, ctx.Err(), out)
	}
	return bytes.TrimSpace(out)
}
func eventually(t *testing.T, d time.Duration, f func() bool) {
	t.Helper()
	until := time.Now().Add(d)
	lastDiskCheck := time.Time{}
	for time.Now().Before(until) {
		if time.Since(lastDiskCheck) >= time.Second {
			requireNodeDiskSpace(t, nodeRuntimeMinimumFree)
			lastDiskCheck = time.Now()
		}
		if f() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("bounded fixture wait expired")
}

// This is a real dydxprotocold process, not an app+library link probe. The
// registered binding is seeded in trusted, isolated genesis; no funds are real.
func TestLiveNodeSinglePIDObservationAndShutdown(t *testing.T) {
	runLiveNodeFixture(t, false)
}

func TestLiveNodeContinuousHeadersAndRestart(t *testing.T) {
	runLiveNodeFixture(t, true)
}

func runLiveNodeFixture(t *testing.T, continuous bool) {
	t.Helper()
	node, core, quota := os.Getenv("NAXA_NODE_BIN"), os.Getenv("NAXA_CORE_BIN"), os.Getenv("NAXA_P2P_QUOTA_ROOT")
	if node == "" || core == "" || quota == "" {
		t.Skip("requires explicit isolated node, Core and bounded filesystem")
	}
	requireNodeDiskSpace(t, nodeStartupMinimumFree)
	work := t.TempDir()
	home := filepath.Join(work, "node")
	btc := filepath.Join(work, "core")
	if e := os.Mkdir(btc, 0700); e != nil {
		t.Fatal(e)
	}
	rpc, p2p := freePort(t), freePort(t)
	coreLog, e := os.Create(filepath.Join(work, "core.log"))
	if e != nil {
		t.Fatal(e)
	}
	defer coreLog.Close()
	c := exec.Command(filepath.Join(core, "bitcoind"), "-regtest", "-datadir="+btc, "-server=1", "-listen=1", "-bind=127.0.0.1:"+p2p, "-port="+p2p, "-rpcport="+rpc, "-rpcbind=127.0.0.1", "-connect=0", "-discover=0", "-dnsseed=0", "-upnp=0", "-natpmp=0", "-blockfilterindex=basic", "-peerblockfilters=1", "-dbcache=32")
	c.Stdout, c.Stderr = coreLog, coreLog
	if e = c.Start(); e != nil {
		t.Fatal(e)
	}
	cdone := make(chan error, 1)
	go func() { cdone <- c.Wait() }()
	call := func(args ...string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return exec.CommandContext(ctx, filepath.Join(core, "bitcoin-cli"), append([]string{"-regtest", "-datadir=" + btc, "-rpcconnect=127.0.0.1", "-rpcport=" + rpc}, args...)...).CombinedOutput()
	}
	defer func() {
		_, _ = call("stop")
		select {
		case <-cdone:
		case <-time.After(10 * time.Second):
			_ = c.Process.Kill()
			<-cdone
			t.Error("Core fixture required forced cleanup")
		}
	}()
	eventually(t, 15*time.Second, func() bool { _, e := call("getblockcount"); return e == nil })
	pkh := bytes.Repeat([]byte{1}, 20)
	address, _ := btcutil.NewAddressWitnessPubKeyHash(pkh, &chaincfg.RegressionNetParams)
	mined, e := call("generatetoaddress", "1", address.EncodeAddress())
	if e != nil {
		t.Fatal(e)
	}
	var hashes []string
	if e = json.Unmarshal(mined, &hashes); e != nil || len(hashes) != 1 {
		t.Fatal(string(mined), e)
	}
	wantHash := hashes[0]
	cli(t, node, "init", "btc-c", "--chain-id", "naxa-d12-c", "--home", home)
	// Never print the keys-add response (it may include a test mnemonic).
	cli(t, node, "keys", "add", "validator", "--keyring-backend", "test", "--home", home, "--output", "json")
	owner := string(cli(t, node, "keys", "show", "validator", "-a", "--keyring-backend", "test", "--home", home))
	lateOwner := ""
	if continuous {
		cli(t, node, "keys", "add", "late", "--keyring-backend", "test", "--home", home, "--output", "json")
		lateOwner = string(cli(t, node, "keys", "show", "late", "-a", "--keyring-backend", "test", "--home", home))
	}
	genPath := filepath.Join(home, "config", "genesis.json")
	readGenesis := func() map[string]json.RawMessage {
		b, e := os.ReadFile(genPath)
		if e != nil {
			t.Fatal(e)
		}
		var g map[string]json.RawMessage
		if e = json.Unmarshal(b, &g); e != nil {
			t.Fatal(e)
		}
		return g
	}
	g := readGenesis()
	var state map[string]json.RawMessage
	_ = json.Unmarshal(g["app_state"], &state)
	var stake struct {
		Params struct {
			Denom string `json:"bond_denom"`
		} `json:"params"`
	}
	_ = json.Unmarshal(state["staking"], &stake)
	if stake.Params.Denom == "" {
		t.Fatal("missing stake denomination")
	}
	funding := "1000000000000000000000000" + stake.Params.Denom
	if continuous && stake.Params.Denom != "adv4tnt" {
		// Staking's generic init denomination is not the node's configured
		// transaction fee denomination. Fund fees without changing fee rules.
		funding += ",1000000000000000000000000adv4tnt"
	}
	cli(t, node, "add-genesis-account", owner, funding, "--home", home)
	if continuous {
		cli(t, node, "add-genesis-account", lateOwner, "1000000000000000000000000adv4tnt", "--home", home)
	}
	cli(t, node, "gentx", "validator", "1000000000000000000000"+stake.Params.Denom, "--chain-id", "naxa-d12-c", "--keyring-backend", "test", "--home", home)
	cli(t, node, "collect-gentxs", "--home", home)
	g = readGenesis()
	_ = json.Unmarshal(g["app_state"], &state)
	// Reuse the project's complete price/market-map fixture. The generic init
	// defaults contain price tickers without their corresponding market map.
	var template struct {
		State map[string]json.RawMessage `json:"app_state"`
	}
	if e = json.Unmarshal([]byte(testconstants.GenesisState), &template); e != nil {
		t.Fatal(e)
	}
	state["marketmap"] = template.State["marketmap"]
	script := append([]byte{0, 20}, pkh...)
	gen := chaincfg.RegressionNetParams.GenesisHash
	entry := registry.Entry{Recipient: owner, Script: script, CustodyKeyID: "test-root", DerivationReference: "test-path", GenerationReference: "test-proof", KeyEpoch: 1, RuleVersion: 1}
	cfg := registry.Config{Enabled: true, ChainID: "naxa-d12-c", Network: "regtest", Genesis: gen[:], ScanAnchor: registry.Point{Hash: gen[:]}, Generators: []string{owner}, MaxAddresses: 100, Entries: []registry.Entry{entry}, ControlScripts: [][]byte{script}}
	if continuous {
		lateScript := append([]byte{0, 20}, bytes.Repeat([]byte{2}, 20)...)
		cfg.Entries = append(cfg.Entries, registry.Entry{Recipient: lateOwner, Script: lateScript, CustodyKeyID: "test-root", DerivationReference: "test-late", GenerationReference: "test-proof-late", KeyEpoch: 1, RuleVersion: 1})
		cfg.ControlScripts = append(cfg.ControlScripts, lateScript)
	}
	db, e := leveldb.Open(filepath.Join(work, "seed"))
	if e != nil {
		t.Fatal(e)
	}
	if e = registry.Init(db, cfg, nil); e != nil {
		t.Fatal(e)
	}
	block := registry.Block{Height: 1, Hash: bytes.Repeat([]byte{7}, 32)}
	if _, e = registry.Request(db, cfg.ChainID, owner, block); e != nil {
		t.Fatal(e)
	}
	if _, e = registry.Finalize(db, cfg.ChainID, owner, 1, entry, block, &cfg.ScanAnchor, 0, true); e != nil {
		t.Fatal(e)
	}
	seed, e := registry.Export(db)
	if e != nil {
		t.Fatal(e)
	}
	_ = db.Close()
	bg := btypes.DefaultGenesis()
	bg.Params.Enabled = true
	bg.Registry = &btypes.RegistryGenesis{Config: btypes.RegistryConfigFromCore(cfg), Snapshot: seed}
	state["btcbridge"], _ = json.Marshal(bg)
	g["app_state"], _ = json.Marshal(state)
	data, _ := json.Marshal(g)
	if e = os.WriteFile(genPath, data, 0600); e != nil {
		t.Fatal(e)
	}
	stateDir, e := os.MkdirTemp(quota, "d12-c-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(stateDir)
	defer os.RemoveAll(stateDir + "-observer")
	apiPort, grpcPort, nodeRPC, nodeP2P := freePort(t), freePort(t), freePort(t), freePort(t)
	logPath := filepath.Join(work, "node.log")
	logFile, e := os.Create(logPath)
	if e != nil {
		t.Fatal(e)
	}
	defer logFile.Close()
	args := []string{"start", "--home", home, "--api.enable=true", "--api.address=tcp://127.0.0.1:" + apiPort, "--grpc.address=127.0.0.1:" + grpcPort, "--rpc.laddr=tcp://127.0.0.1:" + nodeRPC, "--p2p.laddr=tcp://127.0.0.1:" + nodeP2P, "--p2p.seeds=", "--p2p.persistent_peers=", "--p2p.pex=false", "--oracle.enabled=false", "--slinky-vote-extension-oracle-enabled=false", "--price-daemon-enabled=false", "--liquidation-daemon-enabled=false", "--bridge-daemon-enabled=false", "--panic-on-daemon-failure-enabled=false", "--unix-socket-address=" + filepath.Join(work, "daemons.sock"), "--btc-observer-enabled=true", "--btc-observer-height=1", "--btc-observer-peers=127.0.0.1:" + p2p, "--btc-observer-quota-root=" + quota, "--btc-observer-state-dir=" + stateDir, "--log_format=json"}
	if continuous {
		for i, arg := range args {
			if arg == "--btc-observer-height=1" {
				args[i] = "--btc-observer-height=-1"
			}
		}
		args = append(args, "--btc-observer-account="+owner)
	}
	n := exec.Command(node, args...)
	n.Stdout, n.Stderr = logFile, logFile
	if e = n.Start(); e != nil {
		t.Fatal(e)
	}
	ndone := make(chan error, 1)
	go func() { ndone <- n.Wait() }()
	stopped := false
	defer func() {
		if !stopped {
			_ = n.Process.Signal(os.Interrupt)
			select {
			case <-ndone:
			case <-time.After(15 * time.Second):
				_ = n.Process.Kill()
				<-ndone
				t.Error("node required forced cleanup")
			}
		}
		b, _ := os.ReadFile(logPath)
		if continuous {
			if dir := os.Getenv("NAXA_NODE_ARTIFACT_DIR"); dir != "" {
				if !filepath.IsAbs(dir) {
					t.Error("artifact directory must be absolute")
					return
				}
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Error(err)
					return
				}
				path := filepath.Join(dir, filepath.Base(filepath.Dir(filepath.Dir(logPath)))+"-node.log.txt")
				f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
				if err != nil {
					t.Error(err)
					return
				}
				_, writeErr := f.Write(b)
				closeErr := f.Close()
				if writeErr != nil || closeErr != nil {
					t.Error(writeErr, closeErr)
				}
				t.Logf("full continuous node log retained: %s", path)
			}
			var summary [][]byte
			for _, line := range bytes.Split(b, []byte("\n")) {
				if bytes.Contains(line, []byte("BTC_OBSERVER")) {
					summary = append(summary, line)
				}
			}
			if len(summary) > 64 {
				summary = summary[len(summary)-64:]
			}
			t.Logf("continuous node state tail:\n%s", bytes.Join(summary, []byte("\n")))
			return
		}
		t.Logf("node log:\n%s", b)
	}()
	if continuous {
		start := func() int {
			n = exec.Command(node, args...)
			n.Stdout, n.Stderr = logFile, logFile
			if e := n.Start(); e != nil {
				t.Fatal(e)
			}
			ndone = make(chan error, 1)
			go func(proc *exec.Cmd, done chan error) { done <- proc.Wait() }(n, ndone)
			stopped = false
			return n.Process.Pid
		}
		stop := func(kill bool) {
			recordNodeResources(t, n.Process.Pid, fmt.Sprintf("continuous-kill-%t", kill))
			if kill {
				_ = n.Process.Kill()
			} else {
				_ = n.Process.Signal(os.Interrupt)
			}
			select {
			case err := <-ndone:
				stopped = true
				if !kill && err != nil {
					t.Fatal(err)
				}
			case <-time.After(20 * time.Second):
				t.Fatal("continuous node failed to stop")
			}
		}
		setEnabled := func(enabled bool) {
			for i, arg := range args {
				if strings.HasPrefix(arg, "--btc-observer-enabled=") {
					args[i] = fmt.Sprintf("--btc-observer-enabled=%t", enabled)
				}
			}
		}
		exerciseContinuousNode(t, node, home, nodeRPC, grpcPort, "adv4tnt", owner, lateOwner, stateDir, logPath, n.Process.Pid, call, start, stop, setEnabled)
		return
	}
	eventually(t, 150*time.Second, func() bool {
		select {
		case e := <-ndone:
			stopped = true
			t.Fatalf("node exited before observation: %v", e)
		default:
		}
		b, _ := os.ReadFile(logPath)
		return bytes.Contains(b, []byte(`"phase":"observed"`))
	})
	b, _ := os.ReadFile(logPath)
	var observed bool
	for _, line := range bytes.Split(b, []byte("\n")) {
		var v map[string]interface{}
		if json.Unmarshal(line, &v) != nil || v["phase"] != "observed" {
			continue
		}
		if v["hash"] != wantHash || v["pid"] != float64(n.Process.Pid) || v["matched"] != float64(1) || v["events"] != float64(1) {
			t.Fatalf("wrong real node observation: %s", line)
		}
		observed = true
		t.Logf("single PID observation: %s", line)
	}
	if !observed {
		t.Fatal("no structured observation")
	}
	children, e := os.ReadFile(fmt.Sprintf("/proc/%d/task/%d/children", n.Process.Pid, n.Process.Pid))
	if e != nil || len(bytes.TrimSpace(children)) != 0 {
		t.Fatal("node launched children", string(children), e)
	}
	fds, _ := os.ReadDir(fmt.Sprintf("/proc/%d/fd", n.Process.Pid))
	for _, fd := range fds {
		target, _ := os.Readlink(fmt.Sprintf("/proc/%d/fd/%s", n.Process.Pid, fd.Name()))
		if strings.HasPrefix(target, stateDir+"/") {
			t.Fatal("BTC descriptor remained after observation", target)
		}
	}
	recordNodeResources(t, n.Process.Pid, "single-source-joined")
	_ = n.Process.Signal(os.Interrupt)
	select {
	case e = <-ndone:
		stopped = true
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("node stop timeout")
	}
	b, _ = os.ReadFile(logPath)
	if !bytes.Contains(b, []byte("BTC_OBSERVER_JOINED")) {
		t.Fatal("node did not join BTC runtime")
	}
	for _, mode := range []string{"disabled", "cancel_zero_peer"} {
		t.Run(mode, func(t *testing.T) {
			// Reopen only this test's chain, with the first node fully stopped.
			modeDir, e := os.MkdirTemp(quota, "d12-c-mode-")
			if e != nil {
				t.Fatal(e)
			}
			defer os.RemoveAll(modeDir)
			if mode == "disabled" {
				if e = os.Remove(modeDir); e != nil {
					t.Fatal(e)
				}
			}
			modeArgs := append([]string(nil), args...)
			for i, a := range modeArgs {
				switch {
				case strings.HasPrefix(a, "--btc-observer-state-dir="):
					modeArgs[i] = "--btc-observer-state-dir=" + modeDir
				case strings.HasPrefix(a, "--btc-observer-peers="):
					modeArgs[i] = "--btc-observer-peers=127.0.0.1:" + freePort(t)
				case strings.HasPrefix(a, "--btc-observer-enabled=") && mode == "disabled":
					modeArgs[i] = "--btc-observer-enabled=false"
				case strings.HasPrefix(a, "--unix-socket-address="):
					modeArgs[i] = "--unix-socket-address=" + filepath.Join(work, mode+".sock")
				}
			}
			path := filepath.Join(work, mode+".log")
			f, e := os.Create(path)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			proc := exec.Command(node, modeArgs...)
			proc.Stdout, proc.Stderr = f, f
			if e = proc.Start(); e != nil {
				t.Fatal(e)
			}
			done := make(chan error, 1)
			go func() { done <- proc.Wait() }()
			joined := false
			defer func() {
				if !joined {
					_ = proc.Process.Signal(os.Interrupt)
					select {
					case <-done:
					case <-time.After(15 * time.Second):
						_ = proc.Process.Kill()
						<-done
						t.Error("forced cleanup required")
					}
				}
				body, _ := os.ReadFile(path)
				t.Logf("%s node log:\n%s", mode, body)
			}()
			client := &http.Client{Timeout: time.Second, Transport: &http.Transport{}}
			defer client.CloseIdleConnections()
			eventually(t, 30*time.Second, func() bool {
				select {
				case e := <-done:
					joined = true
					t.Fatalf("node exited early: %v", e)
				default:
				}
				if mode == "disabled" {
					res, e := client.Get("http://127.0.0.1:" + apiPort + "/cosmos/base/tendermint/v1beta1/syncing")
					if e != nil {
						return false
					}
					defer res.Body.Close()
					_, _ = io.Copy(io.Discard, res.Body)
					return res.StatusCode == 200
				}
				body, _ := os.ReadFile(path)
				_, e := os.Stat(filepath.Join(modeDir, "filters.db"))
				return e == nil && bytes.Contains(body, []byte(`"phase":"syncing"`))
			})
			if mode == "disabled" {
				if _, e = os.Stat(modeDir); !os.IsNotExist(e) {
					t.Fatal("disabled node touched BTC state", e)
				}
			}
			recordNodeResources(t, proc.Process.Pid, mode)
			_ = proc.Process.Signal(os.Interrupt)
			select {
			case e = <-done:
				joined = true
				if e != nil {
					t.Fatal(e)
				}
			case <-time.After(15 * time.Second):
				t.Fatal("node did not cancel and join")
			}
			body, _ := os.ReadFile(path)
			if !bytes.Contains(body, []byte("BTC_OBSERVER_JOINED")) || bytes.Contains(body, []byte(`"phase":"observed"`)) {
				t.Fatal("unexpected BTC completion/close")
			}
			if mode == "cancel_zero_peer" && !bytes.Contains(body, []byte(`"phase":"stopped"`)) {
				t.Fatal("pending P2P work did not cancel")
			}
		})
	}
}

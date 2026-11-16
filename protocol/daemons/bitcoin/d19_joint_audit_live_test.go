package bitcoin_test

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

const t07Joint = "NAXA_D19_T07_JOINT_LIVE"

func TestLiveD19LedgerAuditJoint(t *testing.T) {
	if os.Getenv(t07Joint) != "1" {
		t.Skip("explicit T07 joint admission required")
	}
	t.Setenv(t07Live, "1")
	TestLiveD19LedgerAudit(t)
}

func TestLiveD19ReactorShutdownCycles(t *testing.T) {
	if os.Getenv("NAXA_D19_T07_SHUTDOWN_LIVE") != "1" {
		t.Skip("explicit shutdown-cycle admission required")
	}
	t.Setenv("NAXA_D13_LIVE_VOTING", "1")
	t.Setenv(t07Joint, "1")
	n := startValidatorNetwork(t, []int64{1, 1, 1})
	eventually(t, time.Minute, func() bool { return n.height(n.nodes[0]) >= 3 })
	for _, node := range n.nodes {
		n.retain("t07-metrics-admission-"+node.rpc+".json.txt", mustJSON(t, t07ReadMetrics(t, node)))
	}
	for i := 0; i < 12; i++ {
		height := n.height(n.nodes[0])
		n.stop(n.nodes[0])
		if t.Failed() {
			t.Fatal("unclean node shutdown")
		}
		t07RestartAndWait(t, n, n.nodes[0])
		n.retain(fmt.Sprintf("t07-shutdown-cycle-%02d.json.txt", i), mustJSON(t, map[string]any{"before": height, "after": n.height(n.nodes[0]), "clean_exit": true}))
	}
	t.Log("D19_T07_SHUTDOWN_CYCLES_PASS cycles=12 forced_kill=false")
}

func t07EnableMetrics(t *testing.T, node *voteNode, config string) string {
	t.Helper()
	if os.Getenv(t07Joint) != "1" {
		return config
	}
	node.metrics = freePort(t)
	for pattern, next := range map[string]string{`(?m)^[ \t]*prometheus[ \t]*=[ \t]*(true|false)[ \t]*$`: "prometheus = true", `(?m)^[ \t]*prometheus_listen_addr[ \t]*=[ \t]*"[^"]*"[ \t]*$`: `prometheus_listen_addr = "127.0.0.1:` + node.metrics + `"`} {
		re := regexp.MustCompile(pattern)
		if len(re.FindAllStringIndex(config, -1)) != 1 {
			t.Fatalf("missing or ambiguous metrics property %q", pattern)
		}
		config = re.ReplaceAllString(config, next)
	}
	return config
}

func t07ConcurrentCancellation(t *testing.T, n *validatorNetwork, deposit chainhash.Hash) {
	t.Helper()
	if os.Getenv(t07Joint) != "1" {
		return
	}
	owners := []*voteNode{n.nodes[0], n.nodes[1]}
	var args [2][]string
	for i := range owners {
		args[i] = []string{"request-withdrawal", string(n.coreCall("getnewaddress", "t07-cancel", "bech32m")), "2000", "1000", "1000", "--client-id", strings.Repeat(strconv.Itoa(i+1), 32)}
	}
	parallel := func() [2]D15CommandResult {
		var results [2]D15CommandResult
		var wg sync.WaitGroup
		for i := range owners {
			wg.Add(1)
			go func(i int) { defer wg.Done(); results[i] = submitD15(t, n, owners[i], args[i]...) }(i)
		}
		wg.Wait()
		return results
	}
	for _, result := range parallel() {
		requireD15Success(t, result)
	}
	var ids [2]string
	inputs := filepath.Join(n.work, "t07-contended-input.json")
	fixtureJSON(t, inputs, []map[string]any{{"txid": deposit.String(), "vout": 0}})
	for i, node := range owners {
		var list btc.QueryWithdrawalsResponse
		queryD15Proto(t, n, n.nodes[0], 0, &list, "withdrawals", "--owner", node.owner)
		if len(list.Requests) != 1 {
			t.Fatal("one new cancellation request required", i)
		}
		ids[i] = hex.EncodeToString(list.Requests[0].RequestId)
		args[i] = []string{"propose-withdrawal-plan", ids[i], inputs, "--fee-rate-sat-vb", "1"}
	}
	results := parallel()
	successes := 0
	for _, r := range results {
		if r.Code == 0 {
			requireD15Success(t, r)
			successes++
		} else if !strings.Contains(strings.ToLower(r.Log), "reserved") && !strings.Contains(strings.ToLower(r.Log), "conflict") {
			t.Fatalf("wrong plan rejection: %+v", r)
		}
	}
	if successes != 1 {
		t.Fatal("contended input did not have exactly one winner", results)
	}
	n.retain("t07-concurrent-plans.json.txt", mustJSON(t, results))
	t07Checkpoint(t, n, "concurrent-locked", 0, 17000, 4000)
	for i, node := range owners {
		requireD15Success(t, submitD15(t, n, node, "cancel-withdrawal", ids[i]))
	}
	if t06Balance(t, n, owners[0].owner, "naxabtc", 0) != 6000 || t06Balance(t, n, owners[1].owner, "naxabtc", 0) != 5000 {
		t.Fatal("cancel did not restore original bank ownership")
	}
	t07Checkpoint(t, n, "concurrent-cancelled", 0, 17000, 0)
	t.Log("D19_T07_CONCURRENT_CANCEL_PASS requests=2 same_input_winners=1 minted=0 burned=0")
}

type t07ResourceSample struct {
	Round               int
	PID                 int
	Height              int64
	RSS, FD, Goroutines float64
}

func t07ReadMetrics(t *testing.T, node *voteNode) t07ResourceSample {
	t.Helper()
	client := http.Client{Timeout: 5 * time.Second}
	response, err := client.Get("http://127.0.0.1:" + node.metrics + "/metrics")
	if err != nil {
		t.Fatal("metrics unavailable", err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatal("metrics status", response.StatusCode)
	}
	values := map[string]float64{}
	scanner := bufio.NewScanner(response.Body)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 {
			continue
		}
		if fields[0] != "process_resident_memory_bytes" && fields[0] != "process_open_fds" && fields[0] != "go_goroutines" {
			continue
		}
		v, e := strconv.ParseFloat(fields[1], 64)
		if e != nil || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			t.Fatal("invalid resource metric", fields)
		}
		values[fields[0]] = v
	}
	if err = scanner.Err(); err != nil || len(values) != 3 {
		t.Fatal("incomplete resource metrics", err, values)
	}
	return t07ResourceSample{PID: node.process.Process.Pid, RSS: values["process_resident_memory_bytes"], FD: values["process_open_fds"], Goroutines: values["go_goroutines"]}
}

func t07Soak(t *testing.T, n *validatorNetwork) {
	t.Helper()
	t07Checkpoint(t, n, "soak-start", 0, 14000, 0)
	start := time.Now()
	base := make([]t07ResourceSample, len(n.nodes))
	previous := make([]int64, len(n.nodes))
	for round := 0; round <= 6; round++ {
		if wait := time.Until(start.Add(time.Duration(round) * 5 * time.Minute)); wait > 0 {
			time.Sleep(wait)
		}
		for i, node := range n.nodes {
			s := t07ReadMetrics(t, node)
			s.Round = round
			s.Height = n.height(node)
			if round == 0 {
				base[i] = s
			}
			if s.PID != base[i].PID || s.RSS > 1536<<20 || s.RSS > base[i].RSS+256<<20 || s.FD > base[i].FD+64 || s.Goroutines > base[i].Goroutines+64 {
				t.Fatalf("soak resource budget: base=%+v current=%+v", base[i], s)
			}
			if round > 0 && s.Height <= previous[i] {
				t.Fatal("soak chain stopped progressing")
			}
			previous[i] = s.Height
			n.retain(fmt.Sprintf("t07-soak-%d-node-%d.json.txt", round, i), mustJSON(t, s))
		}
		h := n.height(n.nodes[0]) - 1
		var summary btc.QueryReserveSummaryResponse
		queryD15Proto(t, n, n.nodes[0], h, &summary, "reserve-summary")
		var supply banktypes.QuerySupplyOfResponse
		t06Query(t, n, h, &supply, "bank", "total-supply-of", "naxabtc")
		if summary.ReserveSat != 14000 || summary.SupplySat != 14000 || summary.DeficitSat != 0 || summary.Paused || supply.Amount.Amount.Int64() != 14000 {
			t.Fatal("soak ledger changed", summary, supply)
		}
		n.retain(fmt.Sprintf("t07-soak-ledger-%d.json.txt", round), mustJSON(t, map[string]any{"height": h, "reserve": summary, "bank_supply": supply}))
		t.Logf("D19_T07_SOAK_SAMPLE round=%d elapsed=%s height=%d", round, time.Since(start), n.height(n.nodes[0]))
	}
	assertD19SharedProcesses(t, n)
	t07Checkpoint(t, n, "soak-end", 0, 14000, 0)
	t.Log("D19_T07_SOAK_PASS minutes=30 continuous_pids=true")
}

func t07MaintainAndSoak(t *testing.T, n *validatorNetwork, plan redemption.Plan, permit redemption.SignPermit) {
	t.Helper()
	var original dkg.ActivationCertificate
	paths, err := filepath.Glob(filepath.Join(n.nodes[0].home, "tss", "prepared-*.public"))
	if err != nil || len(paths) > 16 {
		t.Fatal("public activation budget", err)
	}
	for _, path := range paths {
		raw, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		cert, e := dkg.DecodeActivation(raw)
		if e == nil && cert.Root.RootID == permit.RootID {
			original = cert
			break
		}
	}
	if original.Root.RootID != permit.RootID {
		t.Fatal("original public root unavailable")
	}
	var before []btc.DepositAddressView
	for _, node := range n.nodes {
		var q btc.QueryDepositAddressResponse
		queryD15Proto(t, n, n.nodes[0], 0, &q, "deposit-address", node.owner)
		before = append(before, q.Address)
	}
	wallet := plan.Inputs[0].WalletID
	var state btc.QueryTSSStateResponse
	queryD15Proto(t, n, n.nodes[0], 0, &state, "tss-state", "--wallet-id", hex.EncodeToString(wallet[:]))
	if state.Current == nil || state.Pending != nil {
		t.Fatal("maintenance requires idle committee")
	}
	current := *state.Current
	next := current
	next.Version++
	next.Epoch++
	next.Status = "Candidate"
	m := manifest.Manifest{Version: 1, NetworkID: original.Manifest.NetworkID, Operation: manifest.Refresh, Attempt: 1, OldEpoch: current.Epoch, NextEpoch: next.Epoch, RootPoint: original.Root.RootPoint[:], ChainCode: original.Root.ChainCode[:], ProtocolVersion: "/naxa/tss/1.0.0", Limits: manifest.DefaultLimits()}
	if _, err = rand.Read(m.SessionID[:]); err != nil {
		t.Fatal(err)
	}
	for _, p := range current.Members {
		m.Old.Members = append(m.Old.Members, d19MaintenanceMember(p))
		m.Next.Members = append(m.Next.Members, d19MaintenanceMember(p))
	}
	m.Old.RequiredSigners = uint16(current.RequiredSigners)
	m.Next.RequiredSigners = uint16(next.RequiredSigners)
	m.Participants = d19MaintenanceRoles(m.Old, m.Next)
	if err = m.ValidateTransport(); err != nil {
		t.Fatal(err)
	}
	taskID := make([]byte, 32)
	if _, err = rand.Read(taskID); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	task := btc.TSSCeremony{TaskId: taskID, Attempt: 1, SessionId: m.SessionID[:], WalletId: current.WalletId, Operation: "Refresh", OldVersion: current.Version, Next: &next, Manifest: raw, ValidFromHeight: 1, ValidUntilHeight: 10000}
	authority := d19GovAuthority(t, n.nodes[0].owner)
	proposal := map[string]any{"messages": []json.RawMessage{d19GovernanceMessage(t, &btc.MsgProposeTSSConfig{Authority: authority, Committee: &next, ExpectedVersion: current.Version}), d19GovernanceMessage(t, &btc.MsgAuthorizeTSSCeremony{Authority: authority, Task: &task})}, "metadata": "", "deposit": "1adv4tnt", "title": "T07 settled-wallet refresh", "summary": "Independent ledger remains unchanged", "expedited": false}
	path := filepath.Join(n.work, "t07-refresh-proposal.json")
	fixtureJSON(t, path, proposal)
	send := func(node *voteNode, args ...string) {
		hash := n.broadcast(n.nodes[0], node, args)
		eventually(t, 40*time.Second, func() bool { _, ok := n.committed(n.nodes[0], hash); return ok })
	}
	send(n.nodes[0], "tx", "gov", "submit-proposal", path)
	for _, node := range n.nodes {
		send(node, "tx", "gov", "vote", "4", "yes")
	}
	var public []byte
	eventually(t, 3*time.Minute, func() bool {
		public = nil
		for _, node := range n.nodes {
			body, e := os.ReadFile(filepath.Join(node.home, "tss", "prepared-"+hex.EncodeToString(taskID)+".public"))
			if e != nil {
				return false
			}
			if public == nil {
				public = body
			} else if !bytes.Equal(public, body) {
				t.Fatal("refresh certificates disagree")
			}
		}
		return len(public) > 0
	})
	var cert maintenance.Certificate
	if err = maintenance.Decode(public, &cert, maintenance.MaxCertificateBytes); err != nil {
		t.Fatal(err)
	}
	if cert.Next.RootID != original.Root.RootID || cert.Next.RootPoint != original.Root.RootPoint || cert.Next.ChainCode != original.Root.ChainCode {
		t.Fatal("refresh changed permanent public root")
	}
	t07Checkpoint(t, n, "maintenance-pending", 0, 14000, 0)
	receipt := submitD15(t, n, n.nodes[2], "submit-tss-activation", hex.EncodeToString(taskID), hex.EncodeToString(public))
	requireD15Success(t, receipt)
	eventually(t, time.Minute, func() bool {
		for _, node := range n.nodes {
			keys, e := keystore.Open(filepath.Join(node.home, "tss"))
			if e != nil {
				return false
			}
			local, e := keys.CurrentStatus(cert.Next.RootID)
			closeErr := keys.Close()
			if e != nil || closeErr != nil {
				return false
			}
			at, e := local.History.Current()
			if e != nil || local.Blocked || at.Epoch != next.Epoch || at.RootPoint != original.Root.RootPoint {
				return false
			}
		}
		return true
	})
	for i, node := range n.nodes {
		var q btc.QueryDepositAddressResponse
		queryD15Proto(t, n, n.nodes[0], 0, &q, "deposit-address", node.owner)
		a, b := q.Address, before[i]
		if a.RegistrationId != b.RegistrationId || a.AllocationIndex != b.AllocationIndex || a.InitialKeyEpoch != b.InitialKeyEpoch || !bytes.Equal(a.Script, b.Script) || a.Status != "Registered" {
			t.Fatal("refresh changed address binding")
		}
	}
	n.retain("t07-refresh-activation.public.json.txt", public)
	t07Checkpoint(t, n, "maintenance-active", receipt.Height, 14000, 0)
	t.Logf("D19_T07_MAINTENANCE_PASS epoch=%d same_scripts=true supply=14000", next.Epoch)
	t07Soak(t, n)
}

package bitcoin_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/facts"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	bitcoin "github.com/dydxprotocol/v4-chain/protocol/daemons/bitcoin"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

// D15 uses the existing executable fixture. These types are not production APIs.
type D15CommandResult struct {
	Command        []string `json:"command,omitempty"`
	Exit           int
	Stdout, Stderr string
	Code           uint32 `json:"code"`
	Codespace      string `json:"codespace"`
	Hash           string `json:"txhash"`
	Log            string `json:"raw_log"`
	Height         int64  `json:"committed_height"`
	Committed      bool
	Events         json.RawMessage `json:"events"`
}

func runD15Command(ctx context.Context, bin string, args ...string) (D15CommandResult, error) {
	var stdout, stderr bytes.Buffer
	c := exec.CommandContext(ctx, bin, args...)
	c.Stdout, c.Stderr = &stdout, &stderr
	err := c.Run()
	r := D15CommandResult{Command: append([]string{bin}, args...), Stdout: stdout.String(), Stderr: stderr.String()}
	if err != nil {
		r.Exit = -1
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			r.Exit = exit.ExitCode()
		}
		return r, err
	}
	return r, nil
}

func broadcastD15(ctx context.Context, n *validatorNetwork, signer *voteNode, args ...string) (D15CommandResult, error) {
	a := append([]string{"tx", "btcbridge"}, args...)
	a = append(a, "--from", "validator", "--keyring-backend", "test", "--home", signer.home,
		"--chain-id", n.chain, "--node", "tcp://127.0.0.1:"+n.nodes[0].rpc, "--gas", "10000000",
		"--fees", "250000000000000000adv4tnt", "--broadcast-mode", "sync", "--yes", "--output", "json")
	if os.Getenv("NAXA_D19_T02A") == "1" || os.Getenv("NAXA_D19_WITHDRAWAL_SIGNING_LIVE") == "1" {
		query, err := runD15Command(ctx, n.bin, "query", "auth", "account", signer.owner, "--node", "tcp://127.0.0.1:"+n.nodes[0].rpc, "--output", "json")
		if err != nil {
			return query, err
		}
		number, sequence, err := d15SigningAccount([]byte(query.Stdout), signer.owner)
		n.retain(fmt.Sprintf("signing-account-%d.json.txt", time.Now().UnixNano()), []byte(query.Stdout))
		if err != nil {
			return query, err
		}
		a = append(a, "--account-number", number, "--sequence", sequence)
	}
	r, err := runD15Command(ctx, n.bin, a...)
	if err != nil {
		return r, err
	}
	var decoded D15CommandResult
	if err = json.Unmarshal([]byte(r.Stdout), &decoded); err != nil {
		return r, err
	}
	decoded.Stdout, decoded.Stderr, decoded.Exit = r.Stdout, r.Stderr, r.Exit
	decoded.Command = r.Command
	if decoded.Hash == "" {
		return decoded, fmt.Errorf("broadcast omitted transaction hash")
	}
	return decoded, nil
}

func waitD15Tx(ctx context.Context, n *validatorNetwork, r D15CommandResult) (D15CommandResult, error) {
	if r.Code != 0 {
		return r, nil
	}
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		var response struct {
			Result struct {
				Hash, Height string
				TxResult     struct {
					Code           uint32
					Codespace, Log string
					Events         json.RawMessage
				} `json:"tx_result"`
			}
		}
		if rpcJSON(n.nodes[0].rpc, "/tx?hash=0x"+r.Hash, &response) == nil && strings.EqualFold(response.Result.Hash, r.Hash) {
			h, err := strconv.ParseInt(response.Result.Height, 10, 64)
			if err != nil || h <= 0 {
				return r, fmt.Errorf("invalid committed height")
			}
			r.Height, r.Committed = h, true
			r.Code, r.Codespace, r.Log = response.Result.TxResult.Code, response.Result.TxResult.Codespace, response.Result.TxResult.Log
			r.Events = bytes.Clone(response.Result.TxResult.Events)
			return r, nil
		}
		select {
		case <-ctx.Done():
			return r, ctx.Err()
		case <-ticker.C:
		}
	}
}

func submitD15(t *testing.T, n *validatorNetwork, signer *voteNode, args ...string) D15CommandResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	r, err := broadcastD15(ctx, n, signer, args...)
	if err == nil {
		r, err = waitD15Tx(ctx, n, r)
	}
	raw, _ := json.Marshal(r)
	n.retain(fmt.Sprintf("result-%d-%s.json.txt", time.Now().UnixNano(), r.Hash), raw)
	if err != nil {
		t.Fatalf("transaction transport: %v %+v", err, r)
	}
	return r
}

func requireD15Success(t *testing.T, r D15CommandResult) {
	t.Helper()
	if r.Exit != 0 || !r.Committed || r.Code != 0 {
		t.Fatalf("not a successful committed SDK transaction: %+v", r)
	}
}

var errD15ResponseLost = errors.New("injected client response loss after actual commit")

func submitD15AndLoseResponse(t *testing.T, n *validatorNetwork, path string) error {
	t.Helper()
	// The fault is at the client-result boundary, not a fake chain receipt or
	// an assertion that TCP packets were lost. The harness retains the real tx.
	requireD15Success(t, submitD15(t, n, n.nodes[2], "deposit-btc", path))
	return errD15ResponseLost
}

func queryD15Proto(t *testing.T, n *validatorNetwork, node *voteNode, height int64, out interface {
	ProtoMessage()
	Reset()
	String() string
}, args ...string) {
	t.Helper()
	a := append([]string{"query", "btcbridge"}, args...)
	a = append(a, "--node", "tcp://127.0.0.1:"+node.rpc, "--output", "json")
	if height > 0 {
		a = append(a, "--height", strconv.FormatInt(height, 10))
	}
	raw := cli(t, n.bin, a...)
	if err := codec.NewProtoCodec(codectypes.NewInterfaceRegistry()).UnmarshalJSON(raw, out); err != nil {
		t.Fatal(err, string(raw))
	}
}

func registerD15Address(t *testing.T, n *validatorNetwork, user *voteNode, entry registry.Entry) btc.DepositAddressView {
	t.Helper()
	requireD15Success(t, submitD15(t, n, user, "request-deposit-address"))
	var requested btc.QueryDepositAddressResponse
	queryD15Proto(t, n, n.nodes[0], 0, &requested, "deposit-address", user.owner)
	if requested.Address.Status != "Requested" || requested.Address.RequestId == 0 {
		t.Fatal("request was not committed", requested.Address)
	}
	r := submitD15(t, n, n.nodes[0], "finalize-deposit-address", strconv.FormatUint(requested.Address.RequestId, 10), user.owner,
		hex.EncodeToString(entry.Script), entry.CustodyKeyID, entry.DerivationReference, entry.GenerationReference, strconv.FormatUint(entry.KeyEpoch, 10))
	requireD15Success(t, r)
	var registered btc.QueryDepositAddressResponse
	queryD15Proto(t, n, n.nodes[0], r.Height, &registered, "deposit-address", user.owner)
	v := registered.Address
	if v.Status != "Registered" || v.Recipient != user.owner || !bytes.Equal(v.Script, entry.Script) || v.RegistryVersion == 0 || !v.HeadReady {
		t.Fatalf("incorrect permanent registration: %+v", v)
	}
	requireD15Success(t, submitD15(t, n, user, "request-deposit-address"))
	var repeated btc.QueryDepositAddressResponse
	queryD15Proto(t, n, n.nodes[0], 0, &repeated, "deposit-address", user.owner)
	if repeated.Address.RegistrationId != v.RegistrationId || !bytes.Equal(repeated.Address.Script, v.Script) {
		t.Fatal("request changed permanent address")
	}
	return v
}

type D15ScanEvidence struct {
	Headers [][]byte
	Proofs  []btc.MsgSubmitTxEvidence
	Facts   []facts.View
	Items   []outbox.Item
	Next    uint32
}

// Mature regtest inputs require over 100 historical blocks. The real runtime
// advances bounded history/backfill/assembly steps, not an unbounded fast path.
func waitD15Progress(t *testing.T, node *voteNode, want uint32, check func(liveProgress) bool) {
	t.Helper()
	if want > 256 {
		t.Fatal("D15 fixture history exceeds its reviewed wait budget")
	}
	eventually(t, time.Duration(3*want+120)*time.Second, func() bool {
		data, err := os.ReadFile(node.logPath)
		if err != nil {
			return false
		}
		last, found := latestD19Observer(data, node.process.Process.Pid)
		return found && check(last)
	})
}

// Exclusive DB ownership is released before reading. Three equal validators
// remain online; this helper must not be used to stop a weighted quorum.
func exportD15ScanEvidence(t *testing.T, n *validatorNetwork, node *voteNode, id chainhash.Hash, vouts []uint32, want uint32) D15ScanEvidence {
	t.Helper()
	waitD15Progress(t, node, want, func(p liveProgress) bool { return p.Next >= want || (len(vouts) == 0 && p.Published >= want) })
	at := n.height(node)
	n.stop(node)
	defer func() {
		n.start(node, true)
		eventually(t, 90*time.Second, func() bool { return n.height(node) > at })
	}()
	db, _ := openContinuousStore(t, node.observerStateDir)
	defer db.Close()
	h, err := history.New(db)
	if err != nil {
		t.Fatal(err)
	}
	next, err := h.Next()
	if err != nil || (len(vouts) > 0 && next < want) {
		t.Fatal("incomplete durable scan", next, err)
	}
	e := D15ScanEvidence{Next: next}
	for _, vout := range vouts {
		view, err := facts.Lookup(db, *chaincfg.RegressionNetParams.GenesisHash, wire.OutPoint{Hash: id, Index: vout})
		if err != nil || view.Identity == nil || view.Position == nil {
			t.Fatal("missing real matched output", vout, view, err)
		}
		e.Facts = append(e.Facts, view)
	}
	var bounds struct{ Head, Tail uint64 }
	err = db.View(func(v store.View) error {
		raw, err := v.Get([]byte("outbox/v1/meta"))
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, &bounds)
	})
	if err != nil || bounds.Tail > outbox.MaxEntries {
		t.Fatal("invalid queue", err, bounds)
	}
	transport := bitcoin.SDKTransport{Sender: n.nodes[2].owner}
	seenHeaders := map[chainhash.Hash]bool{}
	for i := uint64(0); i < bounds.Tail; i++ {
		var entry struct {
			Item        outbox.Item
			Invalidated bool
		}
		err = db.View(func(v store.View) error {
			raw, err := v.Get([]byte(fmt.Sprintf("outbox/v1/entry/%010d", i)))
			if err != nil {
				return err
			}
			return json.Unmarshal(raw, &entry)
		})
		if err != nil {
			t.Fatal(err)
		}
		if entry.Invalidated {
			continue
		}
		msg, err := transport.Message(entry.Item)
		if err != nil {
			t.Fatal("non-current durable work", err)
		}
		switch m := msg.(type) {
		case *btc.MsgSubmitHeaders:
			var bh wire.BlockHeader
			if err = bh.Deserialize(bytes.NewReader(m.Headers[0])); err != nil {
				t.Fatal(err)
			}
			hash := bh.BlockHash()
			if !seenHeaders[hash] {
				e.Headers = append(e.Headers, bytes.Clone(m.Headers[0]))
				seenHeaders[hash] = true
			}
		case *btc.MsgSubmitTxEvidence:
			e.Proofs = append(e.Proofs, *m)
		}
		e.Items = append(e.Items, entry.Item)
	}
	raw, _ := json.Marshal(e)
	n.retain(fmt.Sprintf("scan-%s-%d.json.txt", id, time.Now().UnixNano()), raw)
	return e
}

func submitD15Headers(t *testing.T, n *validatorNetwork, e D15ScanEvidence) int64 {
	t.Helper()
	var last int64
	// Bounded batches preserve actual P2P order, including already-known headers.
	for start := 0; start < len(e.Headers); start += 64 {
		end := start + 64
		if end > len(e.Headers) {
			end = len(e.Headers)
		}
		a := []string{"submit-headers"}
		for _, h := range e.Headers[start:end] {
			a = append(a, hex.EncodeToString(h))
		}
		r := submitD15(t, n, n.nodes[2], a...)
		requireD15Success(t, r)
		last = r.Height
	}
	for _, node := range n.nodes {
		if d19RegistryBudgetLimited(node) {
			waitD19RegistryBudgetPause(t, node)
			continue
		}
		waitD15Progress(t, node, e.Next, func(p liveProgress) bool {
			return p.RegistryHeight >= uint64(last) && p.Phase == "waiting_transport" && p.Hash == string(n.coreCall("getbestblockhash"))
		})
	}
	return last
}

type d15Bundle struct {
	Version uint32                    `json:"version"`
	Network string                    `json:"network"`
	Proofs  []btc.MsgSubmitTxEvidence `json:"proofs"`
	Credits []btc.MsgCreditDeposit    `json:"credits"`
}

func buildD15Bundle(e D15ScanEvidence, id chainhash.Hash, vouts []uint32) (d15Bundle, error) {
	b := d15Bundle{Version: 1, Network: "regtest"}
	proofs := map[chainhash.Hash]btc.MsgSubmitTxEvidence{}
	for _, p := range e.Proofs {
		var tx wire.MsgTx
		if err := tx.Deserialize(bytes.NewReader(p.RawTx)); err != nil {
			return b, err
		}
		proofs[tx.TxHash()] = p
	}
	p, ok := proofs[id]
	if !ok {
		return b, fmt.Errorf("scanner omitted payment proof")
	}
	var tx wire.MsgTx
	if err := tx.Deserialize(bytes.NewReader(p.RawTx)); err != nil {
		return b, err
	}
	gen := chaincfg.RegressionNetParams.GenesisHash
	ref := func(id chainhash.Hash, p btc.MsgSubmitTxEvidence) btc.TxEvidenceRef {
		return btc.TxEvidenceRef{BitcoinGenesis: gen[:], BlockHash: p.BlockHash, TxIndex: p.TxIndex, Txid: id[:]}
	}
	var prev []btc.TxEvidenceRef
	added := map[chainhash.Hash]bool{}
	for _, input := range tx.TxIn {
		pid := input.PreviousOutPoint.Hash
		pp, ok := proofs[pid]
		if !ok {
			return b, fmt.Errorf("scanner omitted direct prevout proof %s", pid)
		}
		prev = append(prev, ref(pid, pp))
		if !added[pid] {
			b.Proofs = append(b.Proofs, pp)
			added[pid] = true
		}
	}
	b.Proofs = append(b.Proofs, p)
	for _, vout := range vouts {
		if uint64(vout) >= uint64(len(tx.TxOut)) {
			return b, fmt.Errorf("vout outside transaction")
		}
		r := ref(id, p)
		b.Credits = append(b.Credits, btc.MsgCreditDeposit{RuleVersion: 1, TxRef: &r, Vout: vout, PrevoutRefs: prev})
	}
	return b, nil
}

func d15BundleFile(t *testing.T, n *validatorNetwork, b d15Bundle) string {
	t.Helper()
	path := filepath.Join(n.work, fmt.Sprintf("bundle-%d.json", time.Now().UnixNano()))
	fixtureJSON(t, path, b)
	return path
}

func submitD15Proof(t *testing.T, n *validatorNetwork, p btc.MsgSubmitTxEvidence) D15CommandResult {
	t.Helper()
	var hash chainhash.Hash
	copy(hash[:], p.BlockHash)
	a := []string{"submit-tx-evidence", hash.String(), strconv.FormatUint(uint64(p.TxIndex), 10), hex.EncodeToString(p.RawTx)}
	for _, s := range p.MerkleSiblings {
		var h chainhash.Hash
		copy(h[:], s)
		a = append(a, h.String())
	}
	return submitD15(t, n, n.nodes[2], a...)
}

func assertD15ProofsAbsent(t *testing.T, n *validatorNetwork, b d15Bundle) {
	t.Helper()
	conn, err := grpc.NewClient("127.0.0.1:"+n.nodes[0].grpc, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	q := btc.NewQueryClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, p := range b.Proofs {
		var tx wire.MsgTx
		if err = tx.Deserialize(bytes.NewReader(p.RawTx)); err != nil {
			t.Fatal(err)
		}
		id := tx.TxHash()
		_, err = q.TxEvidence(ctx, &btc.QueryTxEvidenceRequest{Network: "regtest", Ref: &btc.TxEvidenceRef{BitcoinGenesis: p.BitcoinGenesis, BlockHash: p.BlockHash, TxIndex: p.TxIndex, Txid: id[:]}})
		if status.Code(err) != codes.NotFound {
			t.Fatal("failed outer transaction retained proof", err)
		}
	}
}

type D15Snapshot struct {
	Height   int64
	AppHash  string
	Balances map[string]int64
	Supply   int64
	Summary  btc.QueryReserveSummaryResponse
	Journal  []btc.JournalEntry
	Credits  []btc.QueryCreditResponse
	Sources  []btc.QuerySourceResponse
}

func queryD15Snapshot(t *testing.T, n *validatorNetwork, height int64, id chainhash.Hash, vouts []uint32) D15Snapshot {
	t.Helper()
	s := D15Snapshot{Height: height, Balances: map[string]int64{}}
	for _, v := range n.nodes {
		if !v.stopped {
			eventually(t, 45*time.Second, func() bool { return n.height(v) > height })
		}
	}
	var block struct {
		Result struct {
			Block struct {
				Header struct {
					AppHash string `json:"app_hash"`
				}
			}
		}
	}
	if err := rpcJSON(n.nodes[0].rpc, "/block?height="+strconv.FormatInt(height+1, 10), &block); err != nil {
		t.Fatal(err)
	}
	s.AppHash = block.Result.Block.Header.AppHash
	if s.AppHash == "" {
		t.Fatal("missing post-height app hash")
	}
	for _, v := range n.nodes {
		var response struct {
			Balances []struct{ Denom, Amount string }
		}
		raw := cli(t, n.bin, "query", "bank", "balances", v.owner, "--node", "tcp://127.0.0.1:"+n.nodes[0].rpc, "--height", strconv.FormatInt(height, 10), "--output", "json")
		if err := json.Unmarshal(raw, &response); err != nil {
			t.Fatal(err)
		}
		for _, coin := range response.Balances {
			if coin.Denom == "naxabtc" {
				value, err := strconv.ParseInt(coin.Amount, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				s.Balances[v.owner] = value
			}
		}
	}
	var supply struct{ Amount struct{ Amount string } }
	raw := cli(t, n.bin, "query", "bank", "total-supply-of", "naxabtc", "--node", "tcp://127.0.0.1:"+n.nodes[0].rpc, "--height", strconv.FormatInt(height, 10), "--output", "json")
	if err := json.Unmarshal(raw, &supply); err != nil {
		t.Fatal(err)
	}
	var err error
	s.Supply, err = strconv.ParseInt(supply.Amount.Amount, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	queryD15Proto(t, n, n.nodes[0], height, &s.Summary, "reserve-summary")
	for cursor := uint64(0); ; {
		var page btc.QueryJournalResponse
		queryD15Proto(t, n, n.nodes[0], height, &page, "journal", strconv.FormatUint(cursor, 10), "100")
		if len(page.Entries) == 0 {
			break
		}
		if page.NextId <= cursor || len(s.Journal)+len(page.Entries) > 65536 {
			t.Fatal("invalid journal cursor")
		}
		s.Journal = append(s.Journal, page.Entries...)
		cursor = page.NextId
	}
	for _, vout := range vouts {
		var c btc.QueryCreditResponse
		var source btc.QuerySourceResponse
		queryD15Proto(t, n, n.nodes[0], height, &c, "credit", id.String(), strconv.FormatUint(uint64(vout), 10))
		queryD15Proto(t, n, n.nodes[0], height, &source, "source", id.String(), strconv.FormatUint(uint64(vout), 10))
		s.Credits = append(s.Credits, c)
		s.Sources = append(s.Sources, source)
	}
	raw, _ = json.Marshal(s)
	n.retain(fmt.Sprintf("snapshot-%d-%d.json.txt", height, time.Now().UnixNano()), raw)
	return s
}

// Payment construction uses integer satoshis; RPC is only the regtest wallet.
func fundD15Transaction(t *testing.T, n *validatorNetwork, entries []registry.Entry) chainhash.Hash {
	t.Helper()
	miner := string(n.coreCall("getnewaddress"))
	n.coreCall("generatetoaddress", "101", miner)
	external := string(n.coreCall("getnewaddress"))
	prev := string(n.coreCall("sendtoaddress", external, "0.00020000"))
	n.coreCall("generatetoaddress", "1", miner)
	pid, err := chainhash.NewHashFromStr(prev)
	if err != nil {
		t.Fatal(err)
	}
	var change struct {
		Script string `json:"scriptPubKey"`
	}
	if err = json.Unmarshal(n.coreCall("getaddressinfo", external), &change); err != nil {
		t.Fatal(err)
	}
	changeScript, err := hex.DecodeString(change.Script)
	if err != nil {
		t.Fatal(err)
	}
	var funding struct{ Hex string }
	if err = json.Unmarshal(n.coreCall("gettransaction", prev), &funding); err != nil {
		t.Fatal(err)
	}
	fundingRaw, err := hex.DecodeString(funding.Hex)
	if err != nil {
		t.Fatal(err)
	}
	var fundingTx wire.MsgTx
	if err = fundingTx.Deserialize(bytes.NewReader(fundingRaw)); err != nil {
		t.Fatal(err)
	}
	var prevIndex uint32
	found := false
	for i, o := range fundingTx.TxOut {
		if bytes.Equal(o.PkScript, changeScript) && o.Value == 20000 {
			prevIndex = uint32(i)
			found = true
		}
	}
	if !found {
		t.Fatal("funded external prevout missing")
	}
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: *pid, Index: prevIndex}, nil, nil))
	for i, amount := range []int64{10000, 5000} {
		tx.AddTxOut(wire.NewTxOut(amount, entries[i].Script))
	}
	tx.AddTxOut(wire.NewTxOut(4000, changeScript))
	var buf bytes.Buffer
	_ = tx.Serialize(&buf)
	var signed struct {
		Hex      string
		Complete bool
	}
	if err = json.Unmarshal(n.coreCall("signrawtransactionwithwallet", hex.EncodeToString(buf.Bytes())), &signed); err != nil || !signed.Complete {
		t.Fatal("wallet signing", err)
	}
	id, err := chainhash.NewHashFromStr(string(n.coreCall("sendrawtransaction", signed.Hex)))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := hex.DecodeString(signed.Hex)
	if err != nil {
		t.Fatal(err)
	}
	var actual wire.MsgTx
	if err = actual.Deserialize(bytes.NewReader(raw)); err != nil || actual.TxHash() != *id {
		t.Fatal("signed payment mismatch", err)
	}
	if len(actual.TxIn) != 1 || len(actual.TxOut) != 3 || actual.TxOut[0].Value+actual.TxOut[1].Value+actual.TxOut[2].Value != 19000 {
		t.Fatal("payment conservation")
	}
	n.retain("standard-payment.hex.txt", []byte(signed.Hex))
	return *id
}

func recoverD15ProofReceipts(t *testing.T, n *validatorNetwork, node *voteNode, want int) {
	t.Helper()
	at := n.height(node)
	n.stop(node)
	defer func() {
		n.start(node, true)
		eventually(t, 90*time.Second, func() bool { return n.height(node) > at })
	}()
	db, _ := openContinuousStore(t, node.observerStateDir)
	defer db.Close()
	q, err := outbox.New(db, n.nodes[0].owner)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := grpc.NewClient("127.0.0.1:"+n.nodes[1].grpc, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	tr := bitcoin.SDKTransport{Sender: n.nodes[0].owner, Query: btc.NewQueryClient(conn)}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for i := 0; i < outbox.MaxEntries; i++ {
		err = q.ProcessOne(ctx, tr)
		if errors.Is(err, outbox.ErrEmpty) {
			break
		}
		if err != nil {
			t.Fatal("query-only receipt recovery", err)
		}
	}
	count := 0
	err = db.View(func(v store.View) error {
		raw, err := v.Get([]byte("outbox/v1/meta"))
		if err != nil {
			return err
		}
		var bounds struct{ Head, Tail uint64 }
		if err = json.Unmarshal(raw, &bounds); err != nil {
			return err
		}
		if bounds.Head != bounds.Tail {
			return fmt.Errorf("receipt queue not drained %d/%d", bounds.Head, bounds.Tail)
		}
		for i := uint64(0); i < bounds.Tail; i++ {
			raw, err = v.Get([]byte(fmt.Sprintf("outbox/v1/entry/%010d", i)))
			if err != nil {
				return err
			}
			var e struct {
				Item    outbox.Item
				Status  string
				Receipt []byte
			}
			if err = json.Unmarshal(raw, &e); err != nil {
				return err
			}
			if e.Item.Kind == outbox.TxEvidence {
				var receipt struct{ State string }
				if err = json.Unmarshal(e.Receipt, &receipt); err != nil {
					return err
				}
				if e.Status != "Done" || receipt.State != "ProofStored" {
					return fmt.Errorf("proof receipt is not stored proof")
				}
				count++
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count < want {
		t.Fatal("missing proof receipts", count, want)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, _ = openContinuousStore(t, node.observerStateDir)
	defer db.Close()
	if _, err = outbox.New(db, n.nodes[0].owner); err != nil {
		t.Fatal("receipt reopen", err)
	}
	t.Logf("query-only recovery: %d real ProofStored receipts, no Broadcast", count)
}

func TestD15CommandAndBundleContracts(t *testing.T) {
	t.Run("sdk-height-is-a-string", func(t *testing.T) {
		var r D15CommandResult
		if err := json.Unmarshal([]byte(`{"height":"0","code":0,"txhash":"abc"}`), &r); err != nil || r.Committed || r.Height != 0 || r.Hash != "abc" {
			t.Fatal("CheckTx decoder", r, err)
		}
	})
	t.Run("exit-is-not-commit", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		r, err := runD15Command(ctx, "/bin/sh", "-c", "printf failure >&2; exit 7")
		if err == nil || r.Exit != 7 || r.Stderr != "failure" || r.Committed {
			t.Fatalf("lost failure semantics: %+v %v", r, err)
		}
	})
	t.Run("missing-scan-material-rejected", func(t *testing.T) {
		if _, err := buildD15Bundle(D15ScanEvidence{}, chainhash.Hash{1}, []uint32{0}); err == nil {
			t.Fatal("missing proof accepted")
		}
	})
}

func TestLiveD15DepositEndToEnd(t *testing.T) {
	runD15DepositEndToEnd(t, nil)
}

func runD15DepositEndToEnd(t *testing.T, audit d15AuditHook) {
	runD15DepositWorkflow(t, audit, false)
}

func runD15DepositWorkflow(t *testing.T, audit d15AuditHook, sharedProcessOnly bool) {
	if os.Getenv("NAXA_D15_LIVE") != "1" {
		t.Skip("requires explicit NAXA_D15_LIVE=1")
	}
	runID := fmt.Sprintf("naxa-d15-%d", time.Now().UnixNano())
	var entries []registry.Entry
	n := startValidatorNetworkWithSpec(t, validatorNetworkSpec{ChainID: runID, Powers: []int64{1, 1, 1, 1}, RegistryEntries: func(n *validatorNetwork) []registry.Entry {
		n.coreCall("createwallet", "d15-external")
		n.coreCall("createwallet", "d15-controlled")
		rawCall := n.coreCallResult
		walletCall := func(wallet string, args ...string) []byte {
			out, err := rawCall(append([]string{"-rpcwallet=" + wallet}, args...)...)
			if err != nil {
				t.Fatalf("isolated wallet %s: %v %s", wallet, err, out)
			}
			return bytes.TrimSpace(out)
		}
		n.coreCall = func(args ...string) []byte { return walletCall("d15-external", args...) }
		n.coreCall("settxfee", "0.00001000")
		for i := 0; i < 2; i++ {
			address := string(walletCall("d15-controlled", "getnewaddress", "", "bech32"))
			var info struct {
				Script string `json:"scriptPubKey"`
				IsMine bool   `json:"ismine"`
			}
			if err := json.Unmarshal(walletCall("d15-controlled", "getaddressinfo", address), &info); err != nil || !info.IsMine {
				t.Fatal("controlled wallet ownership", err)
			}
			var outside struct {
				IsMine bool `json:"ismine"`
			}
			if err := json.Unmarshal(n.coreCall("getaddressinfo", address), &outside); err != nil || outside.IsMine {
				t.Fatal("external wallet owns custody address", err)
			}
			script, err := hex.DecodeString(info.Script)
			if err != nil || len(script) != 22 {
				t.Fatal("P2WPKH script required", err)
			}
			entries = append(entries, registry.Entry{Recipient: n.nodes[i].owner, Script: script, CustodyKeyID: "test-root", DerivationReference: fmt.Sprintf("d15-path-%d", i), GenerationReference: fmt.Sprintf("public-%d", i), KeyEpoch: 1, RuleVersion: 1})
		}
		return append([]registry.Entry(nil), entries...)
	}})
	manifest := struct {
		Chain   string
		Source  string
		Wallets []string
		PID     []int
		Owners  []string
		Entries []registry.Entry
	}{Chain: n.chain, Source: "53c539da plus D15 independent-accounting tests", Wallets: []string{"d15-external", "d15-controlled"}, Entries: entries}
	for _, node := range n.nodes {
		manifest.PID = append(manifest.PID, node.process.Process.Pid)
		manifest.Owners = append(manifest.Owners, node.owner)
	}
	raw, _ := json.Marshal(manifest)
	n.retain("manifest.json.txt", raw)
	n.captureVotes([]int64{1, 1, 1, 1})
	for i := range entries {
		if entries[i].Recipient != n.nodes[i].owner {
			t.Fatal("fixture role order changed")
		}
		registerD15Address(t, n, n.nodes[i], entries[i])
	}
	if audit != nil {
		audit(t, n, n.height(n.nodes[0])-1, entries, "initial")
	}
	id := fundD15Transaction(t, n, entries)
	miner := string(n.coreCall("getnewaddress"))
	n.coreCall("generatetoaddress", "1", miner)
	// Inclusion has one confirmation. Read actual facts without waiting for K.
	e := exportD15ScanEvidence(t, n, n.nodes[0], id, nil, 104)
	submitD15Headers(t, n, e)
	pending := exportD15ScanEvidence(t, n, n.nodes[0], id, []uint32{0, 1}, 104)
	for i, f := range pending.Facts {
		if f.Identity.AmountSat != []int64{10000, 5000}[i] || !bytes.Equal(f.Identity.Script, entries[i].Script) {
			t.Fatal("wrong pending output", f)
		}
	}
	var summary btc.QueryReserveSummaryResponse
	queryD15Proto(t, n, n.nodes[0], 0, &summary, "reserve-summary")
	if summary.SupplySat != 0 {
		t.Fatal("pending deposit minted")
	}
	n.coreCall("generatetoaddress", "1", miner)
	e = exportD15ScanEvidence(t, n, n.nodes[0], id, nil, 105)
	submitD15Headers(t, n, e)
	e = exportD15ScanEvidence(t, n, n.nodes[0], id, []uint32{0, 1}, 105)
	b, err := buildD15Bundle(e, id, []uint32{0, 1})
	if err != nil {
		t.Fatal(err)
	}
	// Fail the second output after valid first-output processing in one SDK tx.
	bad := b
	bad.Credits = append([]btc.MsgCreditDeposit(nil), b.Credits...)
	bad.Credits[1].Vout = 2
	failed := submitD15(t, n, n.nodes[2], "deposit-btc", d15BundleFile(t, n, bad))
	if !failed.Committed || failed.Code != btc.ErrCreditUnavailable.ABCICode() || failed.Codespace != btc.ModuleName || !strings.Contains(failed.Log, fmt.Sprintf("message index: %d", len(b.Proofs)+1)) {
		t.Fatalf("wrong second-credit rollback failure layer: %+v", failed)
	}
	rollback := queryD15Snapshot(t, n, failed.Height, id, nil)
	if rollback.Supply != 0 || rollback.Summary.ReserveSat != 0 || len(rollback.Journal) != 0 {
		t.Fatal("failed transaction leaked ledger state", rollback)
	}
	assertD15ProofsAbsent(t, n, b)
	for _, p := range b.Proofs {
		requireD15Success(t, submitD15Proof(t, n, p))
	}
	queryD15Proto(t, n, n.nodes[0], 0, &summary, "reserve-summary")
	if summary.SupplySat != 0 || summary.ReserveSat != 15000 || summary.UnissuedSat != 15000 || summary.UnissuedRestrictedSat != 15000 || summary.DeficitSat != 0 {
		t.Fatal("proof storage must record restricted unissued sources, not mint", summary)
	}
	// Keep the fourth validator offline before the actual credit commits.
	lagging := n.nodes[3]
	crashHeight := n.height(lagging)
	if err = lagging.process.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-lagging.done:
		lagging.stopped = true
	case <-time.After(15 * time.Second):
		t.Fatal("owned process did not exit")
	}
	t.Logf("owned validator SIGKILL before credit: pid=%d height=%d", lagging.process.Process.Pid, crashHeight)
	// Two independently sequenced payers race the exact same two outpoints.
	path := d15BundleFile(t, n, b)
	var results [2]D15CommandResult
	var errs [2]error
	barrier := make(chan struct{})
	var wg sync.WaitGroup
	for i, signer := range []*voteNode{n.nodes[2], n.nodes[3]} {
		wg.Add(1)
		go func(i int, signer *voteNode) {
			defer wg.Done()
			<-barrier
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
			defer cancel()
			results[i], errs[i] = broadcastD15(ctx, n, signer, "deposit-btc", path)
			if errs[i] == nil {
				results[i], errs[i] = waitD15Tx(ctx, n, results[i])
			}
		}(i, signer)
	}
	close(barrier)
	wg.Wait()
	creditedEvents := 0
	for i, r := range results {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		requireD15Success(t, r)
		raw, _ := json.Marshal(r)
		n.retain(fmt.Sprintf("concurrent-result-%d.json.txt", i), raw)
		var events []struct{ Type string }
		if err := json.Unmarshal(r.Events, &events); err != nil {
			t.Fatal(err)
		}
		for _, e := range events {
			if e.Type == "btc_deposit_credited" {
				creditedEvents++
			}
		}
	}
	if creditedEvents != 2 {
		t.Fatal("duplicate or missing credit events", creditedEvents)
	}
	if results[0].Hash == results[1].Hash {
		t.Fatal("not independently signed transactions")
	}
	height := results[0].Height
	if results[1].Height > height {
		height = results[1].Height
	}
	s := queryD15Snapshot(t, n, height, id, []uint32{0, 1})
	n.verifyCommittedVotes(height, []int64{1, 1, 1, 1}, 0)
	if s.Supply != 15000 || s.Balances[n.nodes[0].owner] != 10000 || s.Balances[n.nodes[1].owner] != 5000 || s.Balances[n.nodes[2].owner] != 0 || s.Balances[n.nodes[3].owner] != 0 || s.Summary.SupplySat != 15000 || s.Summary.ReserveSat != 15000 || s.Summary.UnissuedSat != 0 || s.Summary.DeficitSat != 0 || s.Summary.Paused || len(s.Journal) != 4 {
		t.Fatalf("wrong double-user accounting: %+v", s)
	}
	for i, c := range s.Credits {
		if c.Credit == nil || c.Credit.AmountSat != uint64([]int{10000, 5000}[i]) || c.Credit.Recipient != n.nodes[i].owner || !s.Sources[i].Active || !s.Sources[i].Credited {
			t.Fatal("wrong output identity", c)
		}
		matched := 0
		for _, j := range s.Journal {
			if j.Id == c.Credit.JournalId {
				if j.Operation != "credit" || j.AmountSat != c.Credit.AmountSat || j.Vout != c.Credit.Vout || !bytes.Equal(j.Txid, c.Credit.Txid) {
					t.Fatal("wrong credit provenance", j)
				}
				matched++
			}
		}
		if matched != 1 {
			t.Fatal("missing unique credit journal", c.Credit.JournalId)
		}
	}

	// A real committed response is deliberately discarded; query and retry.
	if err := submitD15AndLoseResponse(t, n, path); !errors.Is(err, errD15ResponseLost) {
		t.Fatal("response-loss injection did not run", err)
	}
	var recoveredCredit btc.QueryCreditResponse
	queryD15Proto(t, n, n.nodes[0], 0, &recoveredCredit, "credit", id.String(), "0")
	if recoveredCredit.Credit == nil || recoveredCredit.Credit.JournalId != s.Credits[0].Credit.JournalId {
		t.Fatal("lost response could not be resolved by permanent credit query")
	}
	retry := submitD15(t, n, n.nodes[3], "deposit-btc", path)
	requireD15Success(t, retry)
	after := queryD15Snapshot(t, n, retry.Height, id, []uint32{0, 1})
	if after.Supply != s.Supply || len(after.Journal) != len(s.Journal) {
		t.Fatal("retry minted or journaled twice")
	}
	recoverD15ProofReceipts(t, n, n.nodes[0], len(b.Proofs))
	// Replay genuinely missed credit blocks with Bitcoin disabled, same home.
	node := lagging
	if crashHeight >= retry.Height {
		t.Fatal("lagging node did not miss credit blocks")
	}
	n.start(node, false)
	eventually(t, 90*time.Second, func() bool { return n.height(node) >= retry.Height+1 })
	var replica btc.QueryCreditResponse
	queryD15Proto(t, n, node, retry.Height, &replica, "credit", id.String(), "0")
	if replica.Credit == nil || replica.Credit.AmountSat != 10000 {
		t.Fatal("BTC-off same-home crash recovery lost credit")
	}
	var recovered struct {
		Result struct {
			Block struct {
				Header struct {
					AppHash string `json:"app_hash"`
				}
			}
		}
	}
	if err = rpcJSON(node.rpc, "/block?height="+strconv.FormatInt(retry.Height+1, 10), &recovered); err != nil || recovered.Result.Block.Header.AppHash != after.AppHash {
		t.Fatal("BTC-off recovery AppHash mismatch", err)
	}
	// Re-enable Bitcoin before offline export so the other three validators
	// remain online. Then replace the credited transaction's actual block.
	at := n.height(node)
	n.stop(node)
	n.start(node, true)
	eventually(t, 90*time.Second, func() bool { return n.height(node) > at })
	if sharedProcessOnly {
		assertD19SharedProcesses(t, n)
		t.Logf("D19_SHARED_DEPOSIT_PASS tx=%s K=2 bank_balances=10000,5000 supply=15000", id)
		return
	}
	var hook func(int64, string)
	if audit != nil {
		audit(t, n, retry.Height, entries, "baseline")
		hook = func(height int64, phase string) { audit(t, n, height, entries, phase) }
	}
	runD15CreditedReorg(t, n, id, s, hook)
	// The raw transaction and scan proofs have stable content hashes in artifacts.
	digest := sha256.Sum256(raw)
	t.Logf("D15 double-user closed loop: chain=%s tx=%s K=2 supply=15000 manifest=%x", n.chain, id, digest)
}

func runD15CreditedReorg(t *testing.T, n *validatorNetwork, id chainhash.Hash, before D15Snapshot, audit func(int64, string)) {
	t.Helper()
	old := string(n.coreCall("getblockhash", "103"))
	n.coreCall("invalidateblock", old)
	n.coreCall("generatetoaddress", "3", string(n.coreCall("getnewaddress")))
	if string(n.coreCall("getblockhash", "103")) == old {
		t.Fatal("no actual replacement block")
	}
	// While the old accepted branch remains selected, only forward headers
	// may advance. Do not claim replacement business facts before acceptance.
	e := exportD15ScanEvidence(t, n, n.nodes[0], id, nil, 106)
	lossHeight := submitD15Headers(t, n, e)
	loss := queryD15Snapshot(t, n, lossHeight, id, []uint32{0, 1})
	if loss.Supply != 15000 || loss.Summary.SupplySat != 15000 || loss.Summary.ReserveSat != 0 || loss.Summary.DeficitSat != 15000 || !loss.Summary.Paused {
		t.Fatal("issued source loss did not preserve liability and pause", loss)
	}
	if audit != nil {
		audit(lossHeight, "loss")
	}
	e = exportD15ScanEvidence(t, n, n.nodes[0], id, []uint32{0, 1}, 106)
	b, err := buildD15Bundle(e, id, []uint32{0, 1})
	if err != nil {
		t.Fatal(err)
	}
	r := submitD15(t, n, n.nodes[2], "deposit-btc", d15BundleFile(t, n, b))
	requireD15Success(t, r)
	after := queryD15Snapshot(t, n, r.Height, id, []uint32{0, 1})
	// Both sources fit in one EndBlock inventory pass. The keeper regression
	// separately checks the pre-EndBlock fence and multi-block cursor behavior.
	if after.Supply != before.Supply || after.Summary.ReserveSat != 15000 || after.Summary.DeficitSat != 0 || after.Summary.Paused || after.Summary.Reconciling || after.Summary.Reason != "" {
		t.Fatal("source return did not complete bounded reconciliation", after)
	}
	for i, c := range after.Credits {
		if c.Credit == nil || c.Credit.JournalId != before.Credits[i].Credit.JournalId || c.Credit.Height != before.Credits[i].Credit.Height || after.Balances[n.nodes[i].owner] != before.Balances[n.nodes[i].owner] || !after.Sources[i].Active {
			t.Fatal("reorg changed permanent credit", i, c)
		}
	}
	var events []struct{ Type string }
	if err = json.Unmarshal(r.Events, &events); err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		if e.Type == "btc_deposit_credited" {
			t.Fatal("reorg emitted a second credit event")
		}
	}
	// A normal extension must preserve the completed reconciliation and must
	// never cause another mint of the permanent outpoint credit.
	n.coreCall("generatetoaddress", "1", string(n.coreCall("getnewaddress")))
	headers := exportD15ScanEvidence(t, n, n.nodes[0], id, nil, 107)
	finalHeight := submitD15Headers(t, n, headers)
	final := queryD15Snapshot(t, n, finalHeight, id, []uint32{0, 1})
	if final.Supply != before.Supply || final.Summary.ReserveSat != 15000 || final.Summary.DeficitSat != 0 || final.Summary.Paused || final.Summary.Reconciling {
		t.Fatal("completed canonical reconciliation did not restore availability", final)
	}
	if audit != nil {
		audit(finalHeight, "restored")
	}
	t.Logf("real P2P credited reorg: txid=%s old_block=%s reserve 15000 -> 0 -> 15000, supply unchanged", id, old)
}

// Decode the SDK's public BaseAccount response, including Amino's omitted zeros.
// Unknown wrappers and mismatched owners must never supply signing defaults.
func d15SigningAccount(raw []byte, owner string) (string, string, error) {
	type account struct {
		Address  string `json:"address"`
		Number   string `json:"account_number"`
		Sequence string `json:"sequence"`
	}
	var response struct {
		Account json.RawMessage `json:"account"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return "", "", err
	}
	var wrapper struct {
		Type  string  `json:"type"`
		Value account `json:"value"`
	}
	if err := json.Unmarshal(response.Account, &wrapper); err != nil {
		return "", "", err
	}
	var a account
	if wrapper.Type != "" {
		if wrapper.Type != "cosmos-sdk/BaseAccount" {
			return "", "", fmt.Errorf("unsupported signing account type %q", wrapper.Type)
		}
		a = wrapper.Value
		if a.Number == "" {
			a.Number = "0"
		}
		if a.Sequence == "" {
			a.Sequence = "0"
		}
	} else if err := json.Unmarshal(response.Account, &a); err != nil {
		return "", "", err
	}
	if a.Address != owner || a.Number == "" || a.Sequence == "" {
		return "", "", fmt.Errorf("missing or mismatched signing account metadata")
	}
	if _, err := strconv.ParseUint(a.Number, 10, 64); err != nil {
		return "", "", err
	}
	if _, err := strconv.ParseUint(a.Sequence, 10, 64); err != nil {
		return "", "", err
	}
	return a.Number, a.Sequence, nil
}

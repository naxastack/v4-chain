package bitcoin_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/facts"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	bitcoin "github.com/dydxprotocol/v4-chain/protocol/daemons/bitcoin"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type liveProgress struct {
	RegistryVersion uint64 `json:"registry_version"`
	RegistryHeight  uint64 `json:"registry_height"`
	PID             int    `json:"pid"`
	Phase           string `json:"phase"`
	Next            uint32 `json:"indexed_next"`
	Published       uint32 `json:"header_publication_next"`
	Hash            string `json:"hash"`
	Error           string `json:"error"`
}

func waitContinuous(t *testing.T, path string, pid int, check func(liveProgress) bool) liveProgress {
	t.Helper()
	var last liveProgress
	eventually(t, 150*time.Second, func() bool {
		data, _ := os.ReadFile(path)
		for _, line := range strings.Split(string(data), "\n") {
			var v liveProgress
			if json.Unmarshal([]byte(line), &v) == nil && v.PID == pid && v.Phase != "" {
				last = v
			}
		}
		return last.PID == pid && check(last)
	})
	t.Logf("continuous pid=%d phase=%s next=%d published=%d hash=%s error=%s", pid, last.Phase, last.Next, last.Published, last.Hash, last.Error)
	return last
}

// auditContinuous runs only after this test's node has stopped and released its
// exclusive DB. It audits existing data, never creates missing storage.
func openContinuousStore(t *testing.T, path string) (*store.Store, store.Config) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(path, "CURRENT")); err != nil {
		t.Fatal(err)
	}
	raw, err := leveldb.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var meta []byte
	err = raw.View(func(r kv.Reader) error {
		var e error
		meta, e = r.Get([]byte("observer/v1/meta"))
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = raw.Close(); err != nil {
		t.Fatal(err)
	}
	var persisted struct{ Config store.Config }
	if err = json.Unmarshal(meta, &persisted); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(path, persisted.Config)
	if err != nil {
		t.Fatal(err)
	}
	return db, persisted.Config
}

func auditContinuous(t *testing.T, path, owner string, want uint32, txid chainhash.Hash, wantFact bool, orphan ...bool) [32]byte {
	t.Helper()
	db, config := openContinuousStore(t, path)
	defer db.Close()
	h, err := history.New(db)
	if err != nil {
		t.Fatal(err)
	}
	if next, err := h.Next(); err != nil || next != want {
		t.Fatalf("durable prefix: next=%d want=%d error=%v", next, want, err)
	}
	if _, err = outbox.New(db, owner); err != nil {
		t.Fatal(err)
	}
	var queue []byte
	if err = db.View(func(v store.View) error { var e error; queue, e = v.Get([]byte("outbox/v1/meta")); return e }); err != nil || len(queue) == 0 {
		t.Fatal("missing durable queue", err)
	}
	var bounds struct{ Head, Tail uint64 }
	if err = json.Unmarshal(queue, &bounds); err != nil || bounds.Tail == 0 || bounds.Tail > 1000 {
		t.Fatal("invalid test queue bounds", err)
	}
	covered := make(map[int64]bool)
	for i := uint64(0); i < bounds.Tail; i++ {
		var raw []byte
		if err = db.View(func(v store.View) error {
			var e error
			raw, e = v.Get([]byte(fmt.Sprintf("outbox/v1/entry/%010d", i)))
			return e
		}); err != nil {
			t.Fatal(err)
		}
		var entry struct {
			Item    outbox.Item
			Status  string
			Receipt []byte
		}
		if err = json.Unmarshal(raw, &entry); err != nil {
			t.Fatal(err)
		}
		if len(entry.Receipt) != 0 && entry.Item.Kind != outbox.Header {
			t.Fatal("unexpected proof receipt without a signer")
		}
		switch entry.Item.Kind {
		case outbox.Header:
			var work outbox.HeaderWork
			if err = json.Unmarshal(entry.Item.Payload, &work); err != nil {
				t.Fatal(err)
			}
			if len(entry.Receipt) > 0 {
				var receipt struct {
					State string
					Hash  []byte
				}
				if err = json.Unmarshal(entry.Receipt, &receipt); err != nil || entry.Status != "Done" || receipt.State != "HeaderAccepted" || !bytes.Equal(receipt.Hash, work.Hash[:]) {
					t.Fatal("invalid real header receipt", err)
				}
			}
			if work.Height < int64(want) {
				hash, e := h.Hash(context.Background(), work.Height)
				if e != nil {
					t.Fatal(e)
				}
				if hash == work.Hash {
					covered[work.Height] = true
				}
			}
		case outbox.TxEvidence:
		default:
			t.Fatal("legacy work revived", entry.Item.Kind)
		}
	}
	if len(covered) != int(want) {
		t.Fatalf("forward header queue incomplete: %d/%d", len(covered), want)
	}
	// The actual account is bound in metadata; the queue owner is audited by
	// the runtime on reopen. Do not create or acknowledge a synthetic receipt.
	view, err := facts.Lookup(db, *chaincfg.RegressionNetParams.GenesisHash, wire.OutPoint{Hash: txid})
	if err != nil {
		t.Fatal(err)
	}
	if !wantFact {
		if len(orphan) > 0 && orphan[0] {
			if view.Identity == nil || view.Position != nil {
				t.Fatal("orphan lost permanent identity or kept current position")
			}
			return [32]byte{}
		}
		if view.Identity != nil || view.Position != nil {
			t.Fatal("business fact advanced before accepted header")
		}
		return [32]byte{}
	}
	if view.Identity == nil || view.Position == nil {
		t.Fatalf("missing durable matched fact: %+v %v", view, err)
	}
	t.Logf("durable prefix=%d fact=%s:0 position_height=%d", want, txid, view.Position.Height)
	identity, err := json.Marshal(struct {
		Config store.Config
		Queue  json.RawMessage
		Fact   facts.View
	}{config, queue, view})
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(identity)
}

func exerciseContinuousNode(t *testing.T, node, home, rpc, grpcPort, denom, owner, lateOwner, state, log string, pid int,
	core func(...string) ([]byte, error), start func() int, stop func(bool), setEnabled func(bool)) {
	t.Helper()
	// Only tests sign. The node's observer has no default signing authority.
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	txFlags := []string{"--from", "validator", "--home", home, "--keyring-backend", "test", "--chain-id", "naxa-d12-c", "--node", "tcp://127.0.0.1:" + rpc, "--gas", "1000000", "--fees", "25000000000000000" + denom, "--broadcast-mode", "sync", "--yes", "--output", "json"}
	data, err := core("getblockhash", "1")
	if err != nil {
		t.Fatal(err)
	}
	first := strings.TrimSpace(string(data))
	if _, err = chainhash.NewHashFromStr(first); err != nil {
		t.Fatal(err)
	}
	data, err = core("getblock", first, "1")
	if err != nil {
		t.Fatal(err)
	}
	var block struct {
		Tx []string `json:"tx"`
	}
	if err = json.Unmarshal(data, &block); err != nil || len(block.Tx) == 0 {
		t.Fatal(err)
	}
	txid, err := chainhash.NewHashFromStr(block.Tx[0])
	if err != nil {
		t.Fatal(err)
	}

	send := func(messages []string, signer string) uint64 {
		t.Helper()
		var committed uint64
		flags := append([]string(nil), txFlags...)
		flags[1] = signer
		args := append([]string{"tx", "btcbridge"}, messages...)
		args = append(args, flags...)
		result := cli(t, node, args...)
		var broadcast struct {
			Code uint32 `json:"code"`
			Hash string `json:"txhash"`
		}
		if err = json.Unmarshal(result, &broadcast); err != nil || broadcast.Code != 0 || broadcast.Hash == "" {
			t.Fatalf("header broadcast failed: %s %v", result, err)
		}
		t.Logf("header broadcast accepted tx=%s", broadcast.Hash)
		firstQuery := true
		eventually(t, 45*time.Second, func() bool {
			response, err := client.Get("http://127.0.0.1:" + rpc + "/tx?hash=0x" + broadcast.Hash)
			if err != nil {
				return false
			}
			defer response.Body.Close()
			var receipt struct {
				Result struct {
					Hash     string `json:"hash"`
					Height   string `json:"height"`
					TxResult struct {
						Code uint32 `json:"code"`
					} `json:"tx_result"`
				} `json:"result"`
				Error *struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&receipt)
			if firstQuery {
				t.Logf("first Comet receipt query: http=%d error=%v rpc_error=%v", response.StatusCode, err, receipt.Error)
				firstQuery = false
			}
			if err != nil || receipt.Error != nil || receipt.Result.Height == "" {
				return false
			}
			if !strings.EqualFold(receipt.Result.Hash, broadcast.Hash) || receipt.Result.TxResult.Code != 0 {
				t.Fatalf("committed header rejected or mismatched: %+v", receipt.Result)
			}
			t.Logf("committed operation=%s naxa_height=%s tx=%s", messages[0], receipt.Result.Height, broadcast.Hash)
			committed, err = strconv.ParseUint(receipt.Result.Height, 10, 64)
			if err != nil || committed == 0 {
				t.Fatal("invalid committed height", receipt.Result.Height, err)
			}
			return true
		})
		return committed
	}
	submit := func(hash string) uint64 {
		data, err := core("getblockheader", hash, "false")
		if err != nil {
			t.Fatal(err)
		}
		header := strings.TrimSpace(string(data))
		if len(header) != 160 {
			t.Fatal("invalid Core header length", len(header))
		}
		return send([]string{"submit-headers", header}, "validator")
	}

	// Raw history may advance; business facts must wait for the accepted tip.
	waitContinuous(t, log, pid, func(v liveProgress) bool { return v.Next == 2 && v.Phase == "waiting_transport" })
	stop(false)
	auditContinuous(t, state+"-observer", owner, 2, *txid, false)
	pid = start()
	waitContinuous(t, log, pid, func(v liveProgress) bool { return v.Next == 2 && v.Phase == "waiting_transport" })
	firstHeight := submit(first)
	waitContinuous(t, log, pid, func(v liveProgress) bool {
		return v.RegistryHeight >= firstHeight && v.Next == 2 && v.Hash == first && v.Phase == "waiting_transport"
	})
	data, err = core("generatetoaddress", "1", mustCoreAddress(t, core))
	if err != nil {
		t.Fatal(err)
	}
	var second []string
	if err = json.Unmarshal(data, &second); err != nil || len(second) != 1 {
		t.Fatal(err)
	}
	secondHash := second[0]
	waitContinuous(t, log, pid, func(v liveProgress) bool { return v.Next == 3 && v.Hash == secondHash })
	secondHeight := submit(secondHash)
	waitContinuous(t, log, pid, func(v liveProgress) bool {
		return v.RegistryHeight >= secondHeight && v.Next == 3 && v.Hash == secondHash && v.Phase == "waiting_transport"
	})
	stop(false)
	auditContinuous(t, state+"-observer", owner, 3, *txid, true)
	// Keep the same chain running while its observer is disabled. A real late
	// registration and a later Bitcoin output must be caught up on re-enable.
	setEnabled(false)
	pid = start()
	eventually(t, 30*time.Second, func() bool {
		response, err := client.Get("http://127.0.0.1:" + rpc + "/status")
		if err != nil {
			return false
		}
		defer response.Body.Close()
		var status struct {
			Result struct {
				Sync struct {
					Height string `json:"latest_block_height"`
				} `json:"sync_info"`
			} `json:"result"`
		}
		return json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&status) == nil && status.Result.Sync.Height != "" && status.Result.Sync.Height != "0"
	})
	recoverCommittedHeaderReceipts(t, state+"-observer", owner, grpcPort)
	send([]string{"request-deposit-address"}, "late")
	address := cli(t, node, "query", "btcbridge", "deposit-address", lateOwner, "--home", home, "--node", "tcp://127.0.0.1:"+rpc, "--output", "json")
	var requested struct {
		Address struct {
			ID string `json:"request_id"`
		} `json:"address"`
	}
	if err = json.Unmarshal(address, &requested); err != nil || requested.Address.ID == "" {
		t.Fatal("missing committed address request", err)
	}
	registered := send([]string{"finalize-deposit-address", requested.Address.ID, lateOwner, "0014" + strings.Repeat("02", 20), "test-root", "test-late", "test-proof-late", "1"}, "validator")
	lateAddress, err := btcutil.NewAddressWitnessPubKeyHash(bytes.Repeat([]byte{2}, 20), &chaincfg.RegressionNetParams)
	if err != nil {
		t.Fatal(err)
	}
	data, err = core("generatetoaddress", "1", lateAddress.EncodeAddress())
	if err != nil {
		t.Fatal(err)
	}
	var third []string
	if err = json.Unmarshal(data, &third); err != nil || len(third) != 1 {
		t.Fatal(err)
	}
	submit(third[0])
	data, err = core("getblock", third[0], "1")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &block); err != nil || len(block.Tx) == 0 {
		t.Fatal(err)
	}
	lateTxid, err := chainhash.NewHashFromStr(block.Tx[0])
	if err != nil {
		t.Fatal(err)
	}
	stop(false)
	auditContinuous(t, state+"-observer", owner, 3, *lateTxid, false)
	setEnabled(true)
	pid = start()
	waitContinuous(t, log, pid, func(v liveProgress) bool {
		return v.RegistryVersion == 2 && v.RegistryHeight >= registered && v.Next == 4 && v.Hash == third[0] && v.Phase == "waiting_transport"
	})
	// A real heavier fork must publish headers before switching business facts.
	if _, err = core("invalidateblock", secondHash); err != nil {
		t.Fatal(err)
	}
	otherAddress, err := btcutil.NewAddressWitnessPubKeyHash(bytes.Repeat([]byte{3}, 20), &chaincfg.RegressionNetParams)
	if err != nil {
		t.Fatal(err)
	}
	data, err = core("generatetoaddress", "3", otherAddress.EncodeAddress())
	if err != nil {
		t.Fatal(err)
	}
	var fork []string
	if err = json.Unmarshal(data, &fork); err != nil || len(fork) != 3 {
		t.Fatal(err)
	}
	waitContinuous(t, log, pid, func(v liveProgress) bool {
		return v.Phase == "waiting_accepted_fork" && v.Next == 4 && v.Hash == third[0] && v.Published >= 5
	})
	headers := []string{"submit-headers"}
	for _, hash := range fork {
		data, err = core("getblockheader", hash, "false")
		if err != nil {
			t.Fatal(err)
		}
		headers = append(headers, strings.TrimSpace(string(data)))
	}
	forkHeight := send(headers, "validator")
	waitContinuous(t, log, pid, func(v liveProgress) bool {
		return v.RegistryHeight >= forkHeight && v.Next == 5 && v.Hash == fork[2] && v.Phase == "waiting_transport"
	})
	stop(true)
	oldBefore := auditContinuous(t, state+"-observer", owner, 5, *txid, true)
	auditContinuous(t, state+"-observer", owner, 5, *lateTxid, false, true)
	pid = start()
	waitContinuous(t, log, pid, func(v liveProgress) bool {
		return v.RegistryVersion == 2 && v.Next == 5 && v.Hash == fork[2] && v.Phase == "waiting_transport"
	})
	children, err := os.ReadFile(fmt.Sprintf("/proc/%d/task/%d/children", pid, pid))
	if err != nil || len(bytes.TrimSpace(children)) != 0 {
		t.Fatal("continuous node launched a child process", err)
	}
	supply := cli(t, node, "query", "bank", "total-supply-of", "naxabtc", "--home", home, "--node", "tcp://127.0.0.1:"+rpc, "--output", "json")
	var bank struct {
		Amount struct {
			Denom  string `json:"denom"`
			Amount string `json:"amount"`
		} `json:"amount"`
	}
	if err = json.Unmarshal(supply, &bank); err != nil || bank.Amount.Denom != "naxabtc" || bank.Amount.Amount != "0" {
		t.Fatal("observation unexpectedly changed BTC supply", string(supply), err)
	}
	stop(false)
	if after := auditContinuous(t, state+"-observer", owner, 5, *txid, true); after != oldBefore {
		t.Fatal("restart changed old identity/position/config or queue bounds")
	}
	auditContinuous(t, state+"-observer", owner, 5, *lateTxid, false, true)
	t.Logf("continuous two-round same-home graceful and SIGKILL recovery passed owner=%s; no mint or observer signing", owner)
}

// The observer is stopped while the same chain remains running. This models
// externally committed headers whose local queue never recorded the receipt.
// SDKTransport must query real chain state and must not require a signer.
func recoverCommittedHeaderReceipts(t *testing.T, path, owner, port string) {
	t.Helper()
	conn, err := grpc.NewClient("127.0.0.1:"+port, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	query := btc.NewQueryClient(conn)
	// RPC may serve the persisted height before the restarted app has begun
	// its first new block. Wait for a real, coherent query context, not a sleep.
	eventually(t, 30*time.Second, func() bool {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		status, err := query.Status(ctx, &btc.QueryStatusRequest{})
		return err == nil && status.Ready
	})
	db, _ := openContinuousStore(t, path)
	q, err := outbox.New(db, owner)
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	transport := bitcoin.SDKTransport{Sender: owner, Query: query}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for i := 0; i < 2; i++ {
		if err = q.ProcessOne(ctx, transport); err != nil {
			_ = db.Close()
			t.Fatal("real header query-before-send failed", err)
		}
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, _ = openContinuousStore(t, path)
	defer db.Close()
	if _, err = outbox.New(db, owner); err != nil {
		t.Fatal("receipt archive did not survive reopen", err)
	}
	var raw []byte
	if err = db.View(func(v store.View) error { var e error; raw, e = v.Get([]byte("outbox/v1/meta")); return e }); err != nil {
		t.Fatal(err)
	}
	var meta struct{ Head uint64 }
	if err = json.Unmarshal(raw, &meta); err != nil || meta.Head != 2 {
		t.Fatal("receipt recovery did not advance exactly two headers", meta.Head, err)
	}
	t.Log("two real committed header receipts recovered without any Broadcast signer; archive reopened")
}

func mustCoreAddress(t *testing.T, core func(...string) ([]byte, error)) string {
	t.Helper()
	// No wallet/keys are needed: mine to a fixed test address whose private
	// key is not present in this fixture (not a consensus-unspendable script).
	// This is observation material only, never a withdrawal or issuance fixture.
	data, err := core("getblock", mustCoreHash(t, core), "2")
	if err != nil {
		t.Fatal(err)
	}
	var b struct {
		Tx []struct {
			Vout []struct {
				Script struct {
					Address string `json:"address"`
				} `json:"scriptPubKey"`
			} `json:"vout"`
		} `json:"tx"`
	}
	if err = json.Unmarshal(data, &b); err != nil || len(b.Tx) == 0 || len(b.Tx[0].Vout) == 0 || b.Tx[0].Vout[0].Script.Address == "" {
		t.Fatal("missing fixture coinbase address", err)
	}
	return b.Tx[0].Vout[0].Script.Address
}

func mustCoreHash(t *testing.T, core func(...string) ([]byte, error)) string {
	t.Helper()
	data, err := core("getblockhash", "1")
	if err != nil {
		t.Fatal(err)
	}
	hash := strings.TrimSpace(string(data))
	if _, err = chainhash.NewHashFromStr(hash); err != nil {
		t.Fatal(err)
	}
	return hash
}

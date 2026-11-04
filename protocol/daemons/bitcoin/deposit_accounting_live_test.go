package bitcoin_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	query "github.com/cosmos/cosmos-sdk/types/query"
	bank "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type d15AuditHook func(*testing.T, *validatorNetwork, int64, []registry.Entry, string)
type d15CoreCall struct {
	Args   []string
	Result json.RawMessage
}

func collectD15AuditInput(t *testing.T, n *validatorNetwork, height int64, entries []registry.Entry, phase string) D15AuditInput {
	t.Helper()
	s := queryD15Snapshot(t, n, height, chainhash.Hash{}, nil)
	in := D15AuditInput{Phase: phase, Chain: n.chain, SDKHeight: height, AppHash: s.AppHash, Summary: s.Summary, BankSupply: s.Supply}
	// Mining is synchronous in this fixture. No worker mines in the background.
	// Retain every independent Core request/result, including the anchor pair.
	var calls []d15CoreCall
	defer func() {
		raw, _ := json.Marshal(calls)
		n.retain("audit-"+phase+"-core-rpc.json.txt", raw)
		raw, _ = json.Marshal(in)
		n.retain("audit-"+phase+"-input.json.txt", raw)
	}()
	core := func(args ...string) []byte {
		raw := n.coreCall(args...)
		value := bytes.Clone(raw)
		if !json.Valid(value) {
			value, _ = json.Marshal(string(value))
		}
		calls = append(calls, d15CoreCall{Args: append([]string(nil), args...), Result: value})
		return raw
	}
	in.CoreStart = string(core("getbestblockhash"))
	tip, err := strconv.ParseUint(string(core("getblockcount")), 10, 32)
	if err != nil || tip > 255 {
		t.Fatal("bounded audit BTC history", tip, err)
	}
	in.CoreHeight = uint32(tip)
	for h := uint64(0); h <= tip; h++ {
		hash := string(core("getblockhash", strconv.FormatUint(h, 10)))
		raw, e := hex.DecodeString(string(core("getblock", hash, "0")))
		if e != nil {
			t.Fatal(e)
		}
		in.Blocks = append(in.Blocks, raw)
	}
	for _, e := range entries {
		var r btc.QueryDepositAddressResponse
		queryD15Proto(t, n, n.nodes[0], height, &r, "deposit-address", e.Recipient)
		if !bytes.Equal(r.Address.Script, e.Script) {
			t.Fatal("registered control changed")
		}
		in.Bindings = append(in.Bindings, r.Address)
	}
	var params btc.QueryStatusResponse
	queryD15Proto(t, n, n.nodes[0], height, &params, "status")
	if params.Params.Issuance == nil {
		t.Fatal("explicit issuance parameters required")
	}
	in.Limits = *params.Params.Issuance
	// Enumerate from independently decoded raw blocks, not production source lists.
	outputs, _, err := d15CanonicalOutputs(in)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range outputs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	seenHistory := map[string]bool{}
	creditConn, err := grpc.NewClient("127.0.0.1:"+n.nodes[0].grpc, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer creditConn.Close()
	creditClient := btc.NewQueryClient(creditConn)
	for _, key := range keys {
		o := outputs[key]
		id := o.Tx.TxHash()
		var vout uint64
		for v := range o.Tx.TxOut {
			if d15Outpoint(id.String(), uint32(v)) == key {
				vout = uint64(v)
				break
			}
		}
		var src btc.QuerySourceResponse
		ctx, cancel := context.WithTimeout(metadata.NewOutgoingContext(context.Background(), metadata.Pairs("x-cosmos-block-height", strconv.FormatInt(height, 10))), 10*time.Second)
		var headers metadata.MD
		genesis := btc.EvidenceConfig().Genesis
		c, creditErr := creditClient.Credit(ctx, &btc.QueryCreditRequest{BitcoinGenesis: genesis[:], Txid: id[:], Vout: uint32(vout)}, grpc.Header(&headers))
		cancel()
		if creditErr != nil && status.Code(creditErr) != codes.NotFound {
			t.Fatal("fixed-height credit query", creditErr)
		}
		if creditErr == nil && (c == nil || c.Credit == nil || len(headers.Get("x-cosmos-block-height")) != 1 || headers.Get("x-cosmos-block-height")[0] != strconv.FormatInt(height, 10)) {
			t.Fatal("credit query omitted height or record", c, headers)
		}
		if creditErr == nil {
			in.Credits = append(in.Credits, *c.Credit)
		}
		queryD15Proto(t, n, n.nodes[0], height, &src, "source", id.String(), strconv.FormatUint(vout, 10))
		in.Sources = append(in.Sources, D15AuditSource{TxID: id.String(), Vout: uint32(vout), Source: src})
		if creditErr == nil && c.Credit.FirstEvidence == nil {
			t.Fatal("credit missing original evidence")
		}
		if creditErr == nil {
			original, e := chainhash.NewHash(c.Credit.FirstEvidence.BlockHash)
			if e != nil {
				t.Fatal(e)
			}
			if !seenHistory[original.String()] {
				raw, e := hex.DecodeString(string(core("getblock", original.String(), "0")))
				if e != nil {
					t.Fatal(e)
				}
				in.HistoricalBlocks = append(in.HistoricalBlocks, raw)
				seenHistory[original.String()] = true
			}
		}
		u := D15UTXO{TxID: id.String(), Vout: uint32(vout)}
		raw := core("gettxout", id.String(), strconv.FormatUint(vout, 10), "false")
		if string(raw) != "null" && len(bytes.TrimSpace(raw)) > 0 {
			var x struct {
				BestBlock string      `json:"bestblock"`
				Value     json.Number `json:"value"`
				Script    struct {
					Hex string `json:"hex"`
				} `json:"scriptPubKey"`
			}
			if e := json.Unmarshal(raw, &x); e != nil {
				t.Fatal(e)
			}
			u.Found = true
			u.BestBlock = x.BestBlock
			u.Amount, err = d15BTCToSat(string(x.Value))
			if err != nil {
				t.Fatal(err)
			}
			u.Script, err = hex.DecodeString(x.Script.Hex)
			if err != nil {
				t.Fatal(err)
			}
		}
		in.UTXOs = append(in.UTXOs, u)
	}
	for cursor := uint64(0); ; {
		var p btc.QueryJournalResponse
		queryD15Proto(t, n, n.nodes[0], height, &p, "journal", strconv.FormatUint(cursor, 10), "2")
		in.JournalPages = append(in.JournalPages, D15JournalPage{Height: height, After: cursor, Page: p})
		if len(in.JournalPages) > 32769 {
			t.Fatal("journal page budget")
		}
		if len(p.Entries) == 0 {
			break
		}
		if p.NextId <= cursor {
			t.Fatal("journal cursor stalled")
		}
		cursor = p.NextId
	}
	// gRPC query height is explicit; inspect the returned height on every page.
	conn, err := grpc.DialContext(context.Background(), "127.0.0.1:"+n.nodes[0].grpc, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := bank.NewQueryClient(conn)
	var key []byte
	for pages := 0; ; pages++ {
		if pages >= 4096 {
			t.Fatal("owner page budget")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs("x-cosmos-block-height", strconv.FormatInt(height, 10)))
		var head metadata.MD
		p, e := client.DenomOwners(ctx, &bank.QueryDenomOwnersRequest{Denom: "naxabtc", Pagination: &query.PageRequest{Key: key, Limit: 1}}, grpc.Header(&head))
		cancel()
		if e != nil {
			t.Fatal(e)
		}
		hs := head.Get("x-cosmos-block-height")
		if len(hs) != 1 || hs[0] != strconv.FormatInt(height, 10) {
			t.Fatal("owner query did not confirm fixed height", hs)
		}
		page := D15OwnerPage{Height: height, Request: bytes.Clone(key)}
		if p.Pagination == nil {
			t.Fatal("missing owner pagination")
		}
		page.Next = bytes.Clone(p.Pagination.NextKey)
		for _, o := range p.DenomOwners {
			if !o.Balance.Amount.IsInt64() || o.Balance.Denom != "naxabtc" {
				t.Fatal("invalid bank amount")
			}
			page.Owners = append(page.Owners, D15Owner{Address: o.Address, Amount: o.Balance.Amount.Int64()})
		}
		in.OwnerPages = append(in.OwnerPages, page)
		if len(page.Next) == 0 {
			break
		}
		if bytes.Equal(key, page.Next) {
			t.Fatal("owner cursor stalled")
		}
		key = page.Next
	}
	var counter struct {
		Result struct {
			Response struct {
				Code   uint32
				Height string
				Value  []byte
			}
		}
	}
	path := "/abci_query?path=" + url.QueryEscape(strconv.Quote("/store/btcbridge/key")) + "&data=0x" + hex.EncodeToString([]byte("btc/issuance/v1/counter")) + "&height=" + strconv.FormatInt(height, 10) + "&prove=false"
	if err = rpcJSON(n.nodes[0].rpc, path, &counter); err != nil {
		t.Fatal(err)
	}
	in.QueriedHeight, err = strconv.ParseInt(counter.Result.Response.Height, 10, 64)
	if err != nil || counter.Result.Response.Code != 0 || in.QueriedHeight != height {
		t.Fatal("fixed-height counter query failed", counter, err)
	}
	if len(counter.Result.Response.Value) > 0 {
		if err = json.Unmarshal(counter.Result.Response.Value, &in.Counter); err != nil {
			t.Fatal(err)
		}
	}
	in.CoreEnd = string(core("getbestblockhash"))
	if in.CoreEnd != in.CoreStart {
		t.Fatal("Core moved during audit")
	}
	return in
}

func TestD15IndependentAccounting(t *testing.T) {
	if os.Getenv("NAXA_D15_LIVE") != "1" {
		t.Skip("requires explicit NAXA_D15_LIVE=1")
	}
	phases := map[string]D15Audit{}
	runD15DepositEndToEnd(t, func(t *testing.T, n *validatorNetwork, h int64, entries []registry.Entry, phase string) {
		in := collectD15AuditInput(t, n, h, entries, phase)
		out, err := rebuildD15Accounting(in)
		if err != nil {
			t.Fatal(phase, err)
		}
		phases[phase] = out
		raw, _ := json.Marshal(out)
		n.retain("audit-"+phase+"-result.json.txt", raw)
		t.Logf("independent audit phase=%s H=%d R=%d S=%d U=%d deficit=%d CoreUTXO=%d", phase, h, out.Reserve, out.Supply, out.Unissued, out.Deficit, out.Observed)
	})
	for _, phase := range []string{"initial", "baseline", "loss", "restored"} {
		if _, ok := phases[phase]; !ok {
			t.Fatal("audit phase missing", phase)
		}
	}
	if phases["initial"].Supply != 0 || phases["baseline"].Supply != 15000 || phases["baseline"].Reserve != 15000 || phases["baseline"].Unissued != 0 || phases["loss"].Reserve != 0 || phases["loss"].Deficit != 15000 || phases["loss"].Observed != 15000 || phases["restored"].Supply != 15000 || phases["restored"].Reserve != 15000 {
		t.Fatal("normalized workload differs from run12 baseline", phases)
	}
	t.Log("clean configuration audit completed; T01 retained cases and bank-external pool checks remain NOT_RUN")
}

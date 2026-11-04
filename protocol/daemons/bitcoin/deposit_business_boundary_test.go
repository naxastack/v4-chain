package bitcoin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"
	"time"

	query "github.com/cosmos/cosmos-sdk/types/query"
	bank "github.com/cosmos/cosmos-sdk/x/bank/types"
	sa "github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

type D15BusinessPage struct {
	Height        int64
	Request, Next []byte
	Accounts      []sa.Subaccount
}
type D15BusinessBoundary struct {
	Height, PoolHeight                 int64
	PoolAddress, PoolDenom, PoolAmount string
	Pages                              []D15BusinessPage
}

// This checks the zero-activity boundary, not positive Funding/trading behavior.
func validateD15BusinessBoundary(in D15BusinessBoundary) error {
	if in.Height <= 0 || in.PoolHeight != in.Height || in.PoolAddress != sa.ModuleAddress.String() || in.PoolDenom != "naxabtc" || in.PoolAmount != "0" || len(in.Pages) == 0 {
		return fmt.Errorf("invalid bank-only pool anchor/balance")
	}
	var next []byte
	seen := map[string]bool{}
	for i, p := range in.Pages {
		if p.Height != in.Height || !bytes.Equal(p.Request, next) || (i < len(in.Pages)-1 && len(p.Next) == 0) {
			return fmt.Errorf("incomplete or wrong-height internal pagination")
		}
		for _, a := range p.Accounts {
			if a.Id == nil {
				return fmt.Errorf("missing internal account identity")
			}
			key := fmt.Sprintf("%s/%d", a.Id.Owner, a.Id.Number)
			if seen[key] {
				return fmt.Errorf("duplicate internal account")
			}
			seen[key] = true
			for _, pos := range a.AssetPositions {
				if pos == nil {
					return fmt.Errorf("nil internal asset position")
				}
				if pos.AssetId == 2 && (pos.Quantums.Sign() != 0 || pos.StatefulReservedQuantums.Sign() != 0) {
					return fmt.Errorf("BTC escaped bank-only workload")
				}
			}
		}
		next = p.Next
	}
	if len(next) != 0 {
		return fmt.Errorf("unterminated internal pagination")
	}
	return nil
}

func collectD15BusinessBoundary(t *testing.T, n *validatorNetwork, h int64, phase string) {
	t.Helper()
	in := D15BusinessBoundary{Height: h, PoolAddress: sa.ModuleAddress.String(), PoolDenom: "naxabtc"}
	defer func() { raw, _ := json.Marshal(in); n.retain("audit-"+phase+"-business-boundary.json.txt", raw) }()
	conn, err := grpc.NewClient("127.0.0.1:"+n.nodes[0].grpc, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := sa.NewQueryClient(conn)
	var key []byte
	seen := map[string]bool{}
	for pages := 0; ; pages++ {
		if pages >= 65536 {
			t.Fatal("bounded internal pagination")
		}
		ctx, cancel := context.WithTimeout(metadata.NewOutgoingContext(context.Background(), metadata.Pairs("x-cosmos-block-height", strconv.FormatInt(h, 10))), 10*time.Second)
		var headers metadata.MD
		r, e := client.SubaccountAll(ctx, &sa.QueryAllSubaccountRequest{Pagination: &query.PageRequest{Key: key, Limit: 1}}, grpc.Header(&headers))
		cancel()
		if e != nil || r == nil || r.Pagination == nil || len(headers.Get("x-cosmos-block-height")) != 1 || headers.Get("x-cosmos-block-height")[0] != strconv.FormatInt(h, 10) {
			t.Fatal("fixed-height internal accounts query", r, headers, e)
		}
		next := bytes.Clone(r.Pagination.NextKey)
		in.Pages = append(in.Pages, D15BusinessPage{Height: h, Request: bytes.Clone(key), Next: next, Accounts: r.Subaccount})
		if len(next) == 0 {
			break
		}
		if seen[string(next)] {
			t.Fatal("cyclic internal pagination")
		}
		seen[string(next)] = true
		key = next
	}
	ctx, cancel := context.WithTimeout(metadata.NewOutgoingContext(context.Background(), metadata.Pairs("x-cosmos-block-height", strconv.FormatInt(h, 10))), 10*time.Second)
	defer cancel()
	var headers metadata.MD
	pool, err := bank.NewQueryClient(conn).Balance(ctx, &bank.QueryBalanceRequest{Address: in.PoolAddress, Denom: in.PoolDenom}, grpc.Header(&headers))
	if err != nil || pool == nil || pool.Balance == nil || len(headers.Get("x-cosmos-block-height")) != 1 {
		t.Fatal("fixed-height pool query", pool, headers, err)
	}
	in.PoolHeight, err = strconv.ParseInt(headers.Get("x-cosmos-block-height")[0], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	in.PoolAmount = pool.Balance.Amount.String()
	if err = validateD15BusinessBoundary(in); err != nil {
		t.Fatal(err)
	}
	t.Logf("bank-only boundary H=%d complete internal pages=%d, BTC Funding/SPOT/reserved=0; actual pool=%s balance=0", h, len(in.Pages), in.PoolAddress)
}

func TestD15BusinessBoundary(t *testing.T) {
	valid := func() D15BusinessBoundary {
		return D15BusinessBoundary{Height: 12, PoolHeight: 12, PoolAddress: sa.ModuleAddress.String(), PoolDenom: "naxabtc", PoolAmount: "0", Pages: []D15BusinessPage{{Height: 12}}}
	}
	if err := validateD15BusinessBoundary(valid()); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"pool-balance", "height", "missing-page", "duplicate-account", "internal-BTC"} {
		t.Run(kind, func(t *testing.T) {
			v := valid()
			switch kind {
			case "pool-balance":
				v.PoolAmount = "1"
			case "height":
				v.Pages[0].Height++
			case "missing-page":
				v.Pages[0].Next = []byte{1}
			case "duplicate-account":
				a := sa.Subaccount{Id: &sa.SubaccountId{Owner: "owner"}}
				v.Pages[0].Accounts = []sa.Subaccount{a, a}
			case "internal-BTC":
				var p sa.AssetPosition
				p.AssetId = 2
				if err := json.Unmarshal([]byte(`"1"`), &p.Quantums); err != nil {
					t.Fatal(err)
				}
				v.Pages[0].Accounts = []sa.Subaccount{{Id: &sa.SubaccountId{Owner: "owner"}, AssetPositions: []*sa.AssetPosition{&p}}}
			}
			if validateD15BusinessBoundary(v) == nil {
				t.Fatal("corrupt business boundary accepted")
			}
		})
	}
}

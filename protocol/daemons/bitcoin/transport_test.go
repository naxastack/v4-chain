package bitcoin

import (
	"bytes"
	"context"
	"errors"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/cosmos/cosmos-sdk/client"
	clienttx "github.com/cosmos/cosmos-sdk/client/tx"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"google.golang.org/grpc"
	"testing"
)

type queryStub struct {
	btc.QueryClient
	header *btc.QueryHeaderResponse
}

func (q queryStub) Header(context.Context, *btc.QueryHeaderRequest, ...grpc.CallOption) (*btc.QueryHeaderResponse, error) {
	return q.header, nil
}
func TestSDKTransportNeverAcknowledgesCheckTx(t *testing.T) {
	var raw bytes.Buffer
	g := chaincfg.RegressionNetParams.GenesisBlock
	g.Header.Serialize(&raw)
	item, err := outbox.HeaderItem(*chaincfg.RegressionNetParams.GenesisHash, 0, g.BlockHash(), raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	tr := SDKTransport{Sender: sdk.AccAddress(bytes.Repeat([]byte{1}, 20)).String(), Query: queryStub{header: &btc.QueryHeaderResponse{Header: raw.Bytes(), Canonical: true, Ready: true}}, Broadcast: func(context.Context, sdk.Msg) error { calls++; return nil }}
	receipt, err := tr.Submit(context.Background(), item)
	if !errors.Is(err, ErrAwaitingCommit) || len(receipt) != 0 || calls != 1 {
		t.Fatal("CheckTx was acknowledged", err)
	}
	receipt, found, err := tr.Receipt(context.Background(), item)
	if err != nil || !found || len(receipt) == 0 {
		t.Fatal("committed header receipt", err)
	}
	item.Kind = outbox.ReportHealth
	if _, err = tr.Message(item); !errors.Is(err, outbox.ErrObsolete) {
		t.Fatal("legacy work signed")
	}
	if err = SDKBroadcaster(client.Context{}, clienttx.Factory{})(context.Background(), &btc.MsgSubmitHeaders{}); err == nil {
		t.Fatal("default signing authority")
	}
}

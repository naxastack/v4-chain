package eventcodec

import (
	"encoding/base64"
	"encoding/json"
	"github.com/cosmos/gogoproto/proto"
	spot "github.com/dydxprotocol/v4-chain/protocol/indexer/spot/v1"
	"github.com/stretchr/testify/require"
	"os"
	"testing"
)

func TestGoToTypeScriptGoldenVector(t *testing.T) {
	raw, e := os.ReadFile("testdata/go-ts-balance.json")
	require.NoError(t, e)
	var vector struct {
		Subtype              string
		Version              uint32
		Base64, Total, Epoch string
	}
	require.NoError(t, json.Unmarshal(raw, &vector))
	expected, e := base64.StdEncoding.DecodeString(vector.Base64)
	require.NoError(t, e)
	message := &spot.BusinessBalanceEventV1{Account: &spot.AccountRef{Owner: "owner", Number: 1, AccountType: 2, EndpointKind: "subaccount"}, AssetId: 1, TotalQuantums: "9007199254740993", StatefulReservedQuantums: "0", OrderEpoch: 9007199254740995}
	actual, e := proto.Marshal(message)
	require.NoError(t, e)
	require.Equal(t, expected, actual)
	decoded, e := Decode(vector.Subtype, vector.Version, actual)
	require.NoError(t, e)
	require.Equal(t, message, decoded)
}

package keeper

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/chaincfg/chainhash"

	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/grpc-ecosystem/grpc-gateway/runtime"
)

func TestEvidenceRESTGatewayUsesExactRawReference(t *testing.T) {
	ctx, k, msg := evidenceFixture(t)
	out, e := NewMsgServerImpl(k).SubmitTxEvidence(ctx, msg)
	if e != nil {
		t.Fatal(e)
	}
	mux := runtime.NewServeMux()
	if e = types.RegisterQueryHandlerServer(ctx, mux, NewQueryServer(k)); e != nil {
		t.Fatal(e)
	}
	ref := out.Evidence.Ref
	args := url.Values{"network": {"regtest"}, "ref.bitcoin_genesis": {base64.StdEncoding.EncodeToString(ref.BitcoinGenesis)}, "ref.block_hash": {base64.StdEncoding.EncodeToString(ref.BlockHash)}, "ref.tx_index": {"0"}, "ref.txid": {base64.StdEncoding.EncodeToString(ref.Txid)}}
	req := httptest.NewRequest(http.MethodGet, "/naxa/btcbridge/v1/tx-evidence?"+args.Encode(), nil).WithContext(ctx)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK || !bytes.Contains(recorder.Body.Bytes(), []byte("UNBOUND_INCLUSION_CANDIDATE")) {
		t.Fatal(recorder.Code, recorder.Body.String())
	}
	// Missing exact reference is an argument error, not a full-store listing.
	req = httptest.NewRequest(http.MethodGet, "/naxa/btcbridge/v1/tx-evidence?network=regtest", nil).WithContext(ctx)
	recorder = httptest.NewRecorder()
	mux.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusBadRequest {
		t.Fatal(recorder.Code)
	}
}

func legacyEvidenceImage(t *testing.T, raw []byte) []byte {
	t.Helper()
	var image struct {
		Format  uint32
		Entries []struct{ Key, Value []byte }
	}
	if e := json.Unmarshal(raw, &image); e != nil {
		t.Fatal(e)
	}
	metaIndex := -1
	size := uint64(0)
	for i := range image.Entries {
		entry := &image.Entries[i]
		key := string(entry.Key)
		switch {
		case key == "btc/evidence/v1/meta":
			metaIndex = i
			continue
		case key == "btc/evidence/v1/bound":
			entry.Value = []byte{1}
			continue
		case strings.HasPrefix(key, "btc/evidence/v1/position/"):
			var ids []chainhash.Hash
			if e := json.Unmarshal(entry.Value, &ids); e != nil || len(ids) != 1 {
				t.Fatal(e)
			}
			entry.Value = bytes.Clone(ids[0][:])
		}
		size += uint64(len(entry.Key) + len(entry.Value))
	}
	if metaIndex < 0 {
		t.Fatal("no metadata")
	}
	var meta map[string]json.RawMessage
	if e := json.Unmarshal(image.Entries[metaIndex].Value, &meta); e != nil {
		t.Fatal(e)
	}
	meta["Format"] = json.RawMessage("1")
	meta["Bytes"], _ = json.Marshal(size)
	image.Entries[metaIndex].Value, _ = json.Marshal(meta)
	result, e := json.Marshal(image)
	if e != nil {
		t.Fatal(e)
	}
	return result
}

func TestEvidenceSDKLegacyMigrationRequiresExplicitGenesisFlag(t *testing.T) {
	ctx, k, msg := evidenceFixture(t)
	out, e := NewMsgServerImpl(k).SubmitTxEvidence(ctx, msg)
	if e != nil {
		t.Fatal(e)
	}
	g, e := k.ExportModuleGenesis(ctx)
	if e != nil {
		t.Fatal(e)
	}
	g.Evidence.Snapshot = legacyEvidenceImage(t, g.Evidence.Snapshot)
	other, copy := fixture(t)
	if e = copy.InitModuleGenesis(other, *g); e == nil {
		t.Fatal("implicit legacy migration")
	}
	g.Evidence.MigrateLegacy = true
	if e = copy.InitModuleGenesis(other, *g); e != nil {
		t.Fatal(e)
	}
	got, e := NewQueryServer(copy).TxEvidence(other, evidenceQuery(msg, out.Evidence.Ref.Txid))
	if e != nil || got.Evidence.IssuanceReady {
		t.Fatal(got, e)
	}
	again, e := copy.ExportModuleGenesis(other)
	if e != nil || again.Evidence.MigrateLegacy {
		t.Fatal("export requests another migration", e)
	}
	if bytes.Equal(again.Evidence.Snapshot, g.Evidence.Snapshot) {
		t.Fatal("legacy namespace not converted")
	}
}

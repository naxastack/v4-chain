package p2p

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
)

func TestPeerAndStateAdmission(t *testing.T) {
	for _, peers := range [][]string{nil, {"example.com:8333"}, {"8.8.8.8:8333"}, {"127.0.0.1:0"}, {"127.0.0.1:1", "127.0.0.1:1"}} {
		if validatePeers(peers) == nil {
			t.Fatalf("accepted invalid peers: %v", peers)
		}
	}
	if err := validatePeers([]string{"127.0.0.1:18444", "127.0.0.1:18445"}); err != nil {
		t.Fatal(err)
	}
	if err := validateState(t.TempDir()); err == nil {
		t.Fatal("ordinary directory accepted as quota mount")
	}
}

func TestResponseValidation(t *testing.T) {
	for _, raw := range []string{"{\"Version\":1,\"ID\":1,\"unexpected\":true}\n", "{\"Version\":1,\"ID\":1} {}\n"} {
		if _, err := decodeResponse(strings.NewReader(raw), 1); err == nil {
			t.Fatal("invalid response fields/trailing data accepted")
		}
	}
	valid, _ := json.Marshal(response{Version: 1, ID: 1})
	if _, err := decodeResponse(bytes.NewReader(append(valid, '\n')), 1); err != nil {
		t.Fatal(err)
	}
	for _, value := range []response{{ID: 2}, {ID: 1, Error: "missing history"}} {
		raw, _ := json.Marshal(value)
		if _, err := decodeResponse(bytes.NewReader(append(raw, '\n')), 1); err == nil {
			t.Fatal("invalid response accepted")
		}
	}
	if _, err := decodeResponse(bytes.NewReader(bytes.Repeat([]byte{'x'}, maxFrame+1)), 1); err == nil {
		t.Fatal("oversized frame accepted")
	}
}

func TestFailClosedHistoricalLookup(t *testing.T) {
	s := &Source{}
	if _, err := s.Locate(context.Background(), *chaincfg.RegressionNetParams.GenesisHash); err == nil {
		t.Fatal("unprepared history guessed")
	}
}

package tssnetworkvalidation_test

import (
	"testing"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	libp2p "github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/p2p/security/noise"
	bolt "go.etcd.io/bbolt"
)

// This is the minimal separate-module dependency consumer, not a worker CLI.
func TestCoreConsumerAndDependencyAPI(t *testing.T) {
	if tss.TransportProtocolID != "/naxa/tss/1.0.0" {
		t.Fatal("core protocol binding changed")
	}
	var _ libp2p.Option = libp2p.NoTransports
	_ = noise.New
	_ = bolt.Options{NoSync: false}
}

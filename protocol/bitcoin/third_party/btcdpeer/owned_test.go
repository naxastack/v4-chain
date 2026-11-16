package peer

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
)

func TestOwnedPeerCancelNegotiation(t *testing.T) {
	for i := 0; i < 100; i++ {
		p, err := NewOutboundPeer(&Config{ChainParams: &chaincfg.RegressionNetParams}, "127.0.0.1:18444")
		if err != nil {
			t.Fatal(err)
		}
		local, remote := net.Pipe()
		p.AssociateConnection(local)
		p.Disconnect()
		done := make(chan struct{})
		go func() { p.WaitForShutdown(); close(done) }()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("owned negotiation did not terminate")
		}
		remote.Close()
	}
}

func TestOwnedPeerQueueCanceled(t *testing.T) {
	p, err := NewOutboundPeer(&Config{ChainParams: &chaincfg.RegressionNetParams}, "127.0.0.1:18444")
	if err != nil {
		t.Fatal(err)
	}
	local, remote := net.Pipe()
	defer remote.Close()
	p.AssociateConnection(local)
	defer func() { p.Disconnect(); p.WaitForShutdown() }()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.QueueMessageContext(ctx, wire.NewMsgVerAck(), nil, wire.WitnessEncoding); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled enqueue = %v", err)
	}
}

func TestOwnedPeerDisconnectedNotification(t *testing.T) {
	p := NewInboundPeer(&Config{ChainParams: &chaincfg.RegressionNetParams})
	done := make(chan struct{}, 1)
	p.QueueMessage(wire.NewMsgVerAck(), done)
	select {
	case <-done:
	default:
		t.Fatal("disconnected completion was not synchronous")
	}
}

package runtime

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/libp2p/go-libp2p/core/network"
)

// A node can move to the next input while its peer is still publishing the
// preceding input result. Both sessions reuse committee-approved listeners.
func TestSigningConsecutiveInputsWithDelayedPeer(t *testing.T) {
	if os.Getenv("NAXA_TSS_P2P_ADMISSION") != "1" {
		t.Skip("explicit isolated P2P admission required")
	}
	m, history, jobs := epochFixture(t)
	root, err := history.Current()
	if err != nil {
		t.Fatal(err)
	}
	m.Operation = manifest.Sign
	m.Old = m.Next
	m.OldEpoch, m.NextEpoch = 1, 1
	m.RootPoint, m.ChainCode = root.RootPoint[:], root.ChainCode[:]
	m.Signers = []uint16{1, 2}
	m.Participants = []manifest.RoleMember{{RouteSlot: 1, NodeID: jobs[0].Node, OldSlot: 1, OldDealer: true}, {RouteSlot: 2, NodeID: jobs[1].Node, OldSlot: 2, OldDealer: true}}
	inputs := make([]manifest.Manifest, 2)
	for i := range inputs {
		v := m
		if _, err = rand.Read(v.SessionID[:]); err != nil {
			t.Fatal(err)
		}
		v.Path = []uint32{0, uint32(i + 1)}
		derived, e := bitcoin.DerivePath(bitcoin.PublicRoot{Point: root.RootPoint, ChainCode: root.ChainCode}, v.Path)
		if e != nil {
			t.Fatal(e)
		}
		output, e := bitcoin.BuildOutput(derived)
		if e != nil {
			t.Fatal(e)
		}
		payment, e := bitcoin.BuildPayment(bitcoin.FundingUTXO{Outpoint: wire.OutPoint{Hash: chainhash.Hash{byte(i + 7)}, Index: 1}, AmountSat: 100000, Script: output.Script}, output.Script, output.Script, 50000, 2000)
		if e != nil {
			t.Fatal(e)
		}
		v.Payment, e = bitcoin.EncodePaymentRequest(payment)
		if e != nil {
			t.Fatal(e)
		}
		digest, e := bitcoin.PaymentHash(payment)
		if e != nil {
			t.Fatal(e)
		}
		v.MessageDigest = digest[:]
		inputs[i] = v
	}
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
	defer stop()
	results := make(chan error, 2)
	for node := 0; node < 2; node++ {
		go func(node int) {
			for i, v := range inputs {
				w, e := NewSigningWorker(jobs[node].Home, jobs[node].Node, v, root.RootID)
				if e != nil {
					results <- e
					return
				}
				// The host process owns two workers, just as an embedded node
				// has unrelated goroutines and descriptors.
				w.embedded = true
				child, cancel := context.WithCancel(ctx)
				_, e = w.Run(child, func(s SigningSummary) error {
					if len(s.Signature) != 64 {
						return fmt.Errorf("missing signature")
					}
					if node == 0 && i == 0 {
						time.Sleep(350 * time.Millisecond)
					}
					cancel()
					return nil
				})
				cancel()
				if e != nil {
					results <- fmt.Errorf("node %d input %d: %w", node, i, e)
					return
				}
			}
			results <- nil
		}(node)
	}
	for i := 0; i < 2; i++ {
		if e := <-results; e != nil {
			var describe func(error) string
			describe = func(err error) string {
				s := fmt.Sprintf("%T", err)
				if group, ok := err.(interface{ Unwrap() []error }); ok {
					for _, child := range group.Unwrap() {
						s += "[" + describe(child) + "]"
					}
				} else if child := errors.Unwrap(err); child != nil {
					s += "[" + describe(child) + "]"
				}
				return s
			}
			t.Log("public error types:", describe(e))
			t.Errorf("%v protocol=%v auth=%v replay=%v resource=%v eof=%v reset=%v deadline=%v", e, errors.Is(e, tss.ErrProtocol), errors.Is(e, tss.ErrAuth), errors.Is(e, tss.ErrReplay), errors.Is(e, tss.ErrResource), errors.Is(e, io.EOF), errors.Is(e, network.ErrReset), errors.Is(e, context.DeadlineExceeded))
		}
	}
}

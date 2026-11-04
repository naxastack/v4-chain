package taurus_test

import (
	"bytes"
	"errors"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"testing"
	"time"
)

func TestDriverRequiresCertifiedPublicMessagesAndValidatesResult(t *testing.T) {
	m := fixture(t)
	drivers := make([]*adapter.Driver, 3)
	for i := range drivers {
		d, e := adapter.NewDriver(m, uint16(i+1))
		if e != nil {
			t.Fatal(e)
		}
		drivers[i] = d
		t.Cleanup(d.Stop)
	}
	deadline := time.Now().Add(5 * time.Second)
	closed := map[int]bool{}
	pending := []struct {
		origin uint16
		packet adapter.Outbound
	}{}
	for len(closed) < 3 {
		if time.Now().After(deadline) {
			t.Fatal("SDK failed to finish")
		}
		progress := false
		for i, d := range drivers {
			if closed[i] {
				continue
			}
			select {
			case msg, ok := <-d.Outgoing():
				progress = true
				if !ok {
					d.OutputClosed()
					closed[i] = true
					continue
				}
				p, e := d.WrapOutgoing(msg)
				if e != nil {
					for _, category := range []string{"broadcast verification failed", "VSS failed", "failed to verify chain key commitment", "failed to verify schnorr proof", "commitment", "failed to unmarshal"} {
						if bytes.Contains(msg.Data, []byte(category)) {
							t.Log("SDK abort category:", category)
						}
					}
					t.Fatalf("wrap round=%d to-length=%d verification-length=%d: %v", msg.RoundNumber, len(msg.To), len(msg.BroadcastVerification), e)
				}
				if p.Recipient == 0 {
					pending = append(pending, struct {
						origin uint16
						packet adapter.Outbound
					}{uint16(i + 1), p})
				} else {
					if e := drivers[p.Recipient-1].Receive(p.Payload, uint16(i+1), p.Recipient); e != nil {
						t.Fatal(e)
					}
				}
			default:
			}
		}
		for len(pending) > 0 {
			p := pending[0]
			pending = pending[1:]
			for _, d := range drivers {
				if e := d.Receive(p.packet.Payload, p.origin, 0); e != nil {
					t.Fatal(e)
				}
				if e := d.Receive(p.packet.Payload, p.origin, 0); e != nil {
					t.Fatal("duplicate not idempotent")
				}
			}
		}
		if !progress {
			time.Sleep(time.Millisecond)
		}
	}
	var first adapter.PublicResult
	for i, d := range drivers {
		local, pub, e := d.Result()
		if e != nil {
			t.Fatal(e)
		}
		if local == nil || local.Threshold != 1 || len(pub.VerificationShares) != 3 {
			t.Fatal("invalid result")
		}
		if i > 0 && (first.RootPoint != pub.RootPoint || first.ChainCode != pub.ChainCode || first.CommitmentDigest != pub.CommitmentDigest) {
			t.Fatal("public results disagree")
		}
		first = pub
	}
	d, e := adapter.NewDriver(fixture(t), 1)
	if e != nil {
		t.Fatal(e)
	}
	defer d.Stop()
	if _, _, e = d.Result(); !errors.Is(e, adapter.ErrNotReady) {
		t.Fatal("early result admitted")
	}
}

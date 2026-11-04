package taurus_test

import (
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"github.com/fxamacker/cbor/v2"
	"testing"
	"time"
)

func TestSDKRejectsWellFormedInvalidContributionAndOpening(t *testing.T) {
	for _, fault := range []string{"VSS", "opening"} {
		t.Run(fault, func(t *testing.T) {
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
			injected := false
			rejected := false
			closed := map[int]bool{}
			deadline := time.Now().Add(5 * time.Second)
			for !rejected && len(closed) < 3 {
				if time.Now().After(deadline) {
					t.Fatal("invalid contribution did not terminate")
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
							closed[i] = true
							d.OutputClosed()
							continue
						}
						if i == 0 && !injected && msg.RoundNumber == 3 && (fault == "VSS" && !msg.Broadcast || fault == "opening" && msg.Broadcast) {
							var body map[string]cbor.RawMessage
							if e := cbor.Unmarshal(msg.Data, &body); e != nil {
								t.Fatal(e)
							}
							key := "F_li"
							if fault == "opening" {
								key = "C_l"
							}
							raw := make([]byte, 32)
							if fault == "opening" {
								if e := cbor.Unmarshal(body[key], &raw); e != nil {
									t.Fatal(e)
								}
								raw[0] ^= 1
							}
							var e error
							body[key], e = cbor.Marshal(raw)
							if e != nil {
								t.Fatal(e)
							}
							msg.Data, e = cbor.Marshal(body)
							if e != nil {
								t.Fatal(e)
							}
							injected = true
						}
						p, e := d.WrapOutgoing(msg)
						if e != nil {
							if !injected {
								t.Fatal(e)
							}
							rejected = true
							break
						}
						for j, receiver := range drivers {
							if p.Recipient != 0 && p.Recipient != uint16(j+1) {
								continue
							}
							if e = receiver.Receive(p.Payload, uint16(i+1), p.Recipient); e != nil {
								if !injected {
									t.Fatal(e)
								}
								rejected = true
								break
							}
						}
					default:
					}
				}
				if !progress {
					time.Sleep(time.Millisecond)
				}
			}
			if !injected {
				t.Fatal("fault was not injected")
			}
			if !rejected {
				for _, d := range drivers {
					if _, _, e := d.Result(); e != nil {
						rejected = true
					}
				}
			}
			if !rejected {
				t.Fatal("invalid contribution yielded all valid roots")
			}
		})
	}
}

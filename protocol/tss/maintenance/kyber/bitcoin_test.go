package kyber

import (
	"bytes"
	"crypto/rand"
	bitcoin "github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"github.com/taurusgroup/multi-party-sig/pkg/taproot"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
	"testing"
	"time"
)

func TestTenPathsLocalTaprootSigners(t *testing.T) {
	ctx, configs := bridgeFixture(t)
	root := bitcoin.PublicRoot{Point: ctx.RootPoint, ChainCode: ctx.ChainCode}
	addresses := map[string]bool{}
	for index := uint32(0); index < 10; index++ {
		plan, err := bitcoin.DerivePath(root, []uint32{0, index})
		if err != nil {
			t.Fatal(err)
		}
		out, err := bitcoin.BuildOutput(plan)
		if err != nil {
			t.Fatal(err)
		}
		if addresses[out.Address] {
			t.Fatal("duplicate child address")
		}
		addresses[out.Address] = true
		var local []*frost.TaprootConfig
		for _, cfg := range configs {
			c, err := bitcoin.PrepareLocalSigner(cfg, plan, out)
			if err != nil {
				t.Fatal(err)
			}
			local = append(local, c)
		}
		ids := []party.ID{local[0].ID, local[2].ID}
		message := make([]byte, 32)
		message[0] = byte(index + 1)
		var binding [32]byte
		if _, err := rand.Read(binding[:]); err != nil {
			t.Fatal(err)
		}
		handlers := map[party.ID]*protocol.MultiHandler{}
		for _, i := range []int{0, 2} {
			h, err := protocol.NewMultiHandler(frost.SignTaproot(local[i], ids, message), binding[:])
			if err != nil {
				t.Fatal(err)
			}
			handlers[local[i].ID] = h
		}
		closed := map[party.ID]bool{}
		deadline := time.Now().Add(10 * time.Second)
		for len(closed) < len(handlers) {
			if time.Now().After(deadline) {
				for _, h := range handlers {
					h.Stop()
				}
				t.Fatal("Taproot signing timeout")
			}
			progress := false
			for id, h := range handlers {
				if closed[id] {
					continue
				}
				select {
				case msg, ok := <-h.Listen():
					progress = true
					if !ok {
						closed[id] = true
						continue
					}
					for other, target := range handlers {
						if other != id && (msg.To == "" || msg.To == other) {
							target.Accept(msg)
						}
					}
				default:
				}
			}
			if !progress {
				time.Sleep(time.Millisecond)
			}
		}
		var signature []byte
		for _, h := range handlers {
			result, err := h.Result()
			h.Stop()
			if err != nil {
				t.Fatal(err)
			}
			sig, ok := result.(taproot.Signature)
			if !ok || !taproot.PublicKey(out.Key[:]).Verify(sig, message) {
				t.Fatal("invalid Taproot signature")
			}
			if signature != nil && !bytes.Equal(signature, sig) {
				t.Fatal("different signatures")
			}
			signature = append([]byte(nil), sig...)
		}
		changed := plan
		changed.Path = []uint32{0, index + 1}
		if _, err := bitcoin.PrepareLocalSigner(configs[0], changed, out); err == nil {
			t.Fatal("changed path accepted")
		}
		bad := out
		bad.Tweak[0] ^= 1
		if _, err := bitcoin.PrepareLocalSigner(configs[0], plan, bad); err == nil {
			t.Fatal("changed tweak accepted")
		}
	}
	if _, err := bitcoin.DerivePath(root, []uint32{1 << 31}); err == nil {
		t.Fatal("hardened path accepted")
	}
	if _, err := bitcoin.PrepareLocalSigner(nil, bitcoin.DerivationPlan{}, bitcoin.OutputPlan{}); err == nil {
		t.Fatal("nil configuration accepted")
	}
}

package frost

import (
	"bytes"
	"encoding/binary"
	"sync"
	"testing"

	"github.com/taurusgroup/multi-party-sig/internal/test"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
)

// These local SDK tests never reconstruct a complete secret scalar. Only public
// results leave each simulated party; production isolation is tested separately.
func TestNaxaDKGChainKeyPropagation(t *testing.T) {
	for _, taproot := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "taproot"}[taproot], func(t *testing.T) {
			ids := make(party.IDSlice, 3)
			for i := range ids {
				var b [32]byte
				binary.BigEndian.PutUint16(b[30:], uint16(i+1))
				ids[i] = party.ID(string(b[:]))
			}
			network := test.NewNetwork(ids)
			type public struct {
				key, chain []byte
				err        error
			}
			results := make(chan public, 3)
			var wg sync.WaitGroup
			for _, id := range ids {
				wg.Add(1)
				go func(id party.ID) {
					defer wg.Done()
					start := Keygen(curve.Secp256k1{}, id, ids, 1)
					if taproot {
						start = KeygenTaproot(id, ids, 1)
					}
					h, err := protocol.NewMultiHandler(start, []byte("naxa-chainkey-test"))
					if err != nil {
						results <- public{err: err}
						return
					}
					test.HandlerLoop(id, h, network)
					r, err := h.Result()
					if err != nil {
						results <- public{err: err}
						return
					}
					var p public
					if taproot {
						c := r.(*TaprootConfig)
						p.key = bytes.Clone(c.PublicKey)
						p.chain = bytes.Clone(c.ChainKey)
					} else {
						c := r.(*Config)
						p.key, err = c.PublicKey.MarshalBinary()
						p.chain = bytes.Clone(c.ChainKey)
					}
					p.err = err
					results <- p
				}(id)
			}
			wg.Wait()
			close(results)
			var expected public
			for p := range results {
				if p.err != nil {
					t.Fatal(p.err)
				}
				if len(p.chain) != 32 {
					t.Fatalf("missing chain code: length=%d", len(p.chain))
				}
				if expected.key != nil && (!bytes.Equal(p.key, expected.key) || !bytes.Equal(p.chain, expected.chain)) {
					t.Fatal("public DKG results disagree")
				}
				expected = p
			}
		})
	}
}

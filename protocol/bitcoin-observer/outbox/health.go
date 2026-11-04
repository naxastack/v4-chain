package outbox

import (
	"crypto/sha256"
	"encoding/json"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
)

// HealthWork is local desired work, NOT a chain health receipt. The chain sets
// received height. D13 must query epoch+observer, compare the exact accepted tip
// and require an actual received height >= MinimumReceivedHeight before acking.
// An old successful declaration is not proof that a heartbeat was refreshed.
type HealthWork struct {
	Chain, Observer       string
	Genesis               chainhash.Hash
	Epoch                 uint64
	Height                uint32
	Hash                  chainhash.Hash
	MinimumReceivedHeight uint64
}

func HealthItem(w HealthWork) (Item, error) {
	if w.Chain == "" || len(w.Chain) > 128 || w.Observer == "" || len(w.Observer) > 128 || w.Genesis != *chaincfg.RegressionNetParams.GenesisHash || w.Height > 4096 || w.Hash == (chainhash.Hash{}) || w.MinimumReceivedHeight == 0 || w.Epoch != w.MinimumReceivedHeight/100 || (w.Height == 0 && w.Hash != w.Genesis) {
		return Item{}, ErrState
	}
	body, e := json.Marshal(w)
	if e != nil {
		return Item{}, e
	}
	// This hash keys only local work/cadence. It is not a new V or signing codec.
	identity := sha256.Sum256(body)
	return Item{Kind: ReportHealth, Identity: identity[:], Payload: body}, nil
}

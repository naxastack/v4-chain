package outbox

import (
	"bytes"
	"encoding/json"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
)

// HeaderWork is a local transport envelope, not a new canonical V encoding.
type HeaderWork struct {
	Genesis chainhash.Hash
	Height  int64
	Hash    chainhash.Hash
	Header  []byte
}

// HeaderItem gives forward indexing and candidate assembly the identical queue
// key and payload. Structural validation is not on-chain PoW acceptance.
func HeaderItem(genesis chainhash.Hash, height int64, hash chainhash.Hash, header []byte) (Item, error) {
	if genesis != *chaincfg.RegressionNetParams.GenesisHash || height < 0 || height > 4096 || len(header) != 80 {
		return Item{}, ErrState
	}
	var h wire.BlockHeader
	if e := h.Deserialize(bytes.NewReader(header)); e != nil || h.BlockHash() != hash {
		return Item{}, ErrState
	}
	if height == 0 && hash != genesis {
		return Item{}, ErrState
	}
	body, e := json.Marshal(HeaderWork{Genesis: genesis, Height: height, Hash: hash, Header: bytes.Clone(header)})
	if e != nil {
		return Item{}, e
	}
	return Item{Kind: Header, Identity: append(bytes.Clone(genesis[:]), hash[:]...), Payload: body}, nil
}

package redemption

import (
	"bytes"
	"encoding/json"
	"io"
)

// Fixed hashes use bounded base64 byte strings in public/storage JSON. Decimal
// arrays can otherwise make a supported sixteen-input plan exceed 16 KiB.
// The PlanID encoding is independent of this presentation/storage encoding.
type outpointJSON struct {
	Genesis, TxID []byte
	Vout          uint32
}
type refJSON struct {
	Genesis, BlockHash, TxID []byte
	TxIndex                  uint32
}
type utxoJSON struct {
	Format                          uint32
	Outpoint                        outpointJSON
	AmountSat                       uint64
	Script                          []byte
	WalletID, RootID, CommitteeHash []byte
	Epoch                           uint64
	Path                            []uint32
	Ref                             refJSON
}

func (u UTXO) MarshalJSON() ([]byte, error) {
	return json.Marshal(utxoJSON{1, outpointJSON{u.Outpoint.Genesis[:], u.Outpoint.TxID[:], u.Outpoint.Vout}, u.AmountSat, u.Script, u.WalletID[:], u.RootID[:], u.CommitteeHash[:], u.Epoch, u.Path, refJSON{u.Ref.Genesis[:], u.Ref.BlockHash[:], u.Ref.TxID[:], u.Ref.TxIndex}})
}
func (u *UTXO) UnmarshalJSON(b []byte) error {
	if len(b) > 16384 {
		return ErrLimit
	}
	var v utxoJSON
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || d.Decode(new(any)) != io.EOF || v.Format != 1 {
		return ErrState
	}
	for _, h := range [][]byte{v.Outpoint.Genesis, v.Outpoint.TxID, v.WalletID, v.RootID, v.CommitteeHash, v.Ref.Genesis, v.Ref.BlockHash, v.Ref.TxID} {
		if len(h) != 32 {
			return ErrState
		}
	}
	*u = UTXO{AmountSat: v.AmountSat, Script: v.Script, Epoch: v.Epoch, Path: v.Path}
	u.Outpoint.Vout = v.Outpoint.Vout
	u.Ref.TxIndex = v.Ref.TxIndex
	copy(u.Outpoint.Genesis[:], v.Outpoint.Genesis)
	copy(u.Outpoint.TxID[:], v.Outpoint.TxID)
	copy(u.WalletID[:], v.WalletID)
	copy(u.RootID[:], v.RootID)
	copy(u.CommitteeHash[:], v.CommitteeHash)
	copy(u.Ref.Genesis[:], v.Ref.Genesis)
	copy(u.Ref.BlockHash[:], v.Ref.BlockHash)
	copy(u.Ref.TxID[:], v.Ref.TxID)
	return nil
}

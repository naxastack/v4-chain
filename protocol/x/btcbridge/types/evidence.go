package types

import (
	"bytes"
	"errors"

	errorsmod "cosmossdk.io/errors"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
)

var (
	ErrInvalidEvidence      = errorsmod.Register(ModuleName, 15, "invalid Bitcoin transaction inclusion evidence")
	ErrEvidenceDisabled     = errorsmod.Register(ModuleName, 16, "Bitcoin evidence submission is disabled")
	ErrEvidenceNotConfirmed = errorsmod.Register(ModuleName, 17, "Bitcoin evidence is not on the ready confirmed chain")
	ErrMixedBTCBlock        = errorsmod.Register(ModuleName, 18, "Bitcoin headers and evidence must use different naxa blocks")
	ErrEvidenceMigration    = errorsmod.Register(ModuleName, 19, "Bitcoin evidence requires explicit genesis snapshot migration")
)

func DefaultEvidenceParams() *EvidenceParams {
	return &EvidenceParams{ConfirmationDepth: 2, MaxRecords: 4096, MaxBytes: 32 << 20, MaxPositionRefs: 8}
}
func (p Params) EffectiveEvidenceParams() EvidenceParams {
	if p.Evidence == nil {
		return *DefaultEvidenceParams()
	}
	return *p.Evidence
}
func (p EvidenceParams) Limits() evidence.Limits {
	return evidence.Limits{MaxRecords: p.MaxRecords, MaxBytes: p.MaxBytes, MaxPositionRefs: p.MaxPositionRefs}
}
func (p EvidenceParams) Validate() error {
	if p.ConfirmationDepth != 2 || p.MaxRecords == 0 || p.MaxRecords > 4096 || p.MaxBytes == 0 || p.MaxBytes > 32<<20 || p.MaxPositionRefs == 0 || p.MaxPositionRefs > 8 {
		return errors.New("invalid isolated regtest evidence parameters (K=2 required)")
	}
	return nil
}
func EvidenceConfig() evidence.Config {
	return evidence.Config{Genesis: *chaincfg.RegressionNetParams.GenesisHash, RuleVersion: 1}
}
func (m MsgSubmitTxEvidence) ValidateBasic() error {
	if _, e := sdk.AccAddressFromBech32(m.Sender); e != nil {
		return errorsmod.Wrap(ErrInvalidEvidence, "invalid sender")
	}
	_, e := m.Core()
	return e
}
func (m MsgSubmitTxEvidence) Core() (evidence.Request, error) {
	var out evidence.Request
	cfg := EvidenceConfig()
	if m.Network != "regtest" || m.RuleVersion != cfg.RuleVersion || !bytes.Equal(m.BitcoinGenesis, cfg.Genesis[:]) {
		return out, ErrNetwork
	}
	if len(m.BlockHash) != 32 || len(m.RawTx) < 10 || len(m.RawTx) > evidence.MaxRawTxBytes || len(m.MerkleSiblings) > evidence.MaxMerkleDepth ||
		(len(m.MerkleSiblings) < 32 && uint64(m.TxIndex)>>uint(len(m.MerkleSiblings)) != 0) {
		return out, ErrInvalidEvidence
	}
	out.Genesis = cfg.Genesis
	out.RuleVersion = m.RuleVersion
	copy(out.BlockHash[:], m.BlockHash)
	out.TxIndex = m.TxIndex
	out.RawTx = bytes.Clone(m.RawTx)
	for _, s := range m.MerkleSiblings {
		if len(s) != 32 {
			return evidence.Request{}, ErrInvalidEvidence
		}
		var h chainhash.Hash
		copy(h[:], s)
		out.Siblings = append(out.Siblings, h)
	}
	return out, nil
}
func EvidenceRefFromCore(r evidence.Ref) TxEvidenceRef {
	return TxEvidenceRef{BitcoinGenesis: bytes.Clone(r.Genesis[:]), BlockHash: bytes.Clone(r.BlockHash[:]), TxIndex: r.TxIndex, Txid: bytes.Clone(r.TxID[:])}
}
func (r TxEvidenceRef) Core() (evidence.Ref, error) {
	var out evidence.Ref
	cfg := EvidenceConfig()
	if !bytes.Equal(r.BitcoinGenesis, cfg.Genesis[:]) || len(r.BlockHash) != 32 || len(r.Txid) != 32 {
		return out, ErrInvalidEvidence
	}
	out.Genesis = cfg.Genesis
	copy(out.BlockHash[:], r.BlockHash)
	copy(out.TxID[:], r.Txid)
	out.TxIndex = r.TxIndex
	return out, nil
}

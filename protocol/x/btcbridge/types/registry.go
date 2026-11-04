package types

import (
	"bytes"
	errorsmod "cosmossdk.io/errors"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
)

var (
	ErrRegistryUnauthorized = errorsmod.Register(ModuleName, 10, "unauthorized address finalizer")
	ErrBindingConflict      = errorsmod.Register(ModuleName, 11, "permanent address binding conflict")
	ErrGenerationEvidence   = errorsmod.Register(ModuleName, 12, "invalid approved address evidence")
	ErrRegistryState        = errorsmod.Register(ModuleName, 13, "address registry state unavailable")
	ErrRegistryCapacity     = errorsmod.Register(ModuleName, 14, "address registry capacity exhausted")
)

func (e ApprovedAddress) Core() registry.Entry {
	return registry.Entry{Recipient: e.Recipient, Script: e.Script, CustodyKeyID: e.CustodyKeyId, DerivationReference: e.DerivationReference, GenerationReference: e.GenerationReference, KeyEpoch: e.KeyEpoch, RuleVersion: e.RuleVersion}
}
func ApprovedFromCore(e registry.Entry) ApprovedAddress {
	return ApprovedAddress{Recipient: e.Recipient, Script: e.Script, CustodyKeyId: e.CustodyKeyID, DerivationReference: e.DerivationReference, GenerationReference: e.GenerationReference, KeyEpoch: e.KeyEpoch, RuleVersion: e.RuleVersion}
}
func DefaultRegistryConfig(chain string) RegistryConfig {
	g := chaincfg.RegressionNetParams.GenesisHash
	return RegistryConfig{NaxaChainId: chain, Network: "regtest", BitcoinGenesis: g[:], ScanAnchor: HeaderTip{Hash: g[:]}, MaxAddresses: 100}
}
func (p RegistryConfig) Core(chain string) (registry.Config, error) {
	if p.NaxaChainId == "" && !p.Enabled {
		p.NaxaChainId = chain
	}
	if p.NaxaChainId != chain {
		return registry.Config{}, fmt.Errorf("registry chain_id does not match SDK chain")
	}
	if p.ScanAnchor.Revision != 0 || p.ScanAnchor.LastProgress != 0 {
		return registry.Config{}, ErrGenerationEvidence
	}
	c := registry.Config{Enabled: p.Enabled, ChainID: p.NaxaChainId, Network: p.Network, Genesis: p.BitcoinGenesis, ScanAnchor: registry.Point{Height: p.ScanAnchor.Height, Hash: p.ScanAnchor.Hash}, Generators: p.Generators, MaxAddresses: p.MaxAddresses, ControlScripts: p.ControlScripts}
	for _, g := range p.Generators {
		if _, e := sdk.AccAddressFromBech32(g); e != nil {
			return c, e
		}
	}
	for _, v := range p.Entries {
		if _, e := sdk.AccAddressFromBech32(v.Recipient); e != nil {
			return c, e
		}
		c.Entries = append(c.Entries, v.Core())
	}
	return registry.Normalize(c)
}
func RegistryConfigFromCore(c registry.Config) RegistryConfig {
	p := RegistryConfig{Enabled: c.Enabled, NaxaChainId: c.ChainID, Network: c.Network, BitcoinGenesis: c.Genesis, ScanAnchor: HeaderTip{Height: c.ScanAnchor.Height, Hash: c.ScanAnchor.Hash}, Generators: c.Generators, MaxAddresses: c.MaxAddresses, ControlScripts: c.ControlScripts}
	for _, v := range c.Entries {
		p.Entries = append(p.Entries, ApprovedFromCore(v))
	}
	return p
}
func registryDomain(sender, network string, rule uint32) error {
	if _, e := sdk.AccAddressFromBech32(sender); e != nil {
		return errorsmod.Wrap(ErrGenerationEvidence, "invalid sender")
	}
	if network != "regtest" || rule != 1 {
		return ErrNetwork
	}
	return nil
}
func (m MsgRequestDepositAddress) ValidateBasic() error {
	return registryDomain(m.Sender, m.Network, m.RuleVersion)
}
func (m MsgFinalizeDepositAddress) ValidateBasic() error {
	if e := registryDomain(m.Sender, m.Network, m.RuleVersion); e != nil {
		return e
	}
	if _, e := sdk.AccAddressFromBech32(m.Evidence.Recipient); e != nil {
		return ErrGenerationEvidence
	}
	if m.RequestId == 0 || len(m.Evidence.Script) != 22 || !bytes.Equal(m.Evidence.Script[:2], []byte{0, 20}) || m.Evidence.KeyEpoch == 0 || m.Evidence.RuleVersion != 1 {
		return ErrGenerationEvidence
	}
	for _, s := range []string{m.Evidence.CustodyKeyId, m.Evidence.DerivationReference, m.Evidence.GenerationReference} {
		if len(s) == 0 || len(s) > 128 {
			return ErrGenerationEvidence
		}
	}
	return nil
}

// Package scriptpolicy validates the Bitcoin scripts admitted by the address registry.
// It does not authorize payments or infer control of arbitrary derived addresses.
package scriptpolicy

import (
	"errors"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
)

var ErrScript = errors.New("unsupported controlled Bitcoin script")
var ErrNetwork = errors.New("unsupported Bitcoin address network")

// ValidateControlledScript accepts only legacy P2WPKH and pure key-path P2TR.
func ValidateControlledScript(s []byte) error {
	if (len(s) == 22 && s[0] == 0 && s[1] == 20) || (len(s) == 34 && s[0] == 0x51 && s[1] == 32) {
		return nil
	}
	return ErrScript
}

// EncodeAddress preserves the registry's regtest-only admission boundary.
func EncodeAddress(s []byte, network string) (string, error) {
	if err := ValidateControlledScript(s); err != nil {
		return "", err
	}
	if network != "regtest" {
		return "", ErrNetwork
	}
	var a btcutil.Address
	var err error
	if len(s) == 22 {
		a, err = btcutil.NewAddressWitnessPubKeyHash(s[2:], &chaincfg.RegressionNetParams)
	} else {
		a, err = btcutil.NewAddressTaproot(s[2:], &chaincfg.RegressionNetParams)
	}
	if err != nil {
		return "", err
	}
	return a.EncodeAddress(), nil
}

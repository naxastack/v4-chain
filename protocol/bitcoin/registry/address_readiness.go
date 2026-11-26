package registry

import "github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"

// CheckAddressAllocation reads existing policy/root/count checks without deriving or reserving an address.
// Existing addresses remain readable when new allocations are disabled.
func CheckAddressAllocation(s kv.Store, root AddressRoot) error {
	return s.View(func(r kv.Reader) error {
		m, e := readAddressMeta(r)
		if e != nil {
			return e
		}
		if e = validateActiveRoot(m, root); e != nil {
			return e
		}
		return CanAllocateAddress(addressCounts(m))
	})
}

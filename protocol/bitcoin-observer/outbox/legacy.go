package outbox

import "github.com/dydxprotocol/v4-chain/bitcoin-observer/store"

var legacyDisabledKey = []byte("outbox/v1/legacy-disabled")

func IsLegacy(kind Kind) bool {
	return kind == CoverageBatch || kind == ReportCoverage || kind == ReportHealth
}

// ArchiveLegacy preserves every payload and real receipt. It creates neither a
// successful acknowledgement nor a synthetic credit, and frees the live head.
func ArchiveLegacy(tx *store.Tx, account string) error {
	m, err := loadMeta(tx, account)
	if err != nil {
		return err
	}
	// One atomic policy marker avoids rewriting a potentially large payload
	// archive into a batch that exceeds the existing storage budget.
	if err = tx.Put(legacyDisabledKey, []byte{1}); err != nil {
		return err
	}
	return advance(tx, &m)
}

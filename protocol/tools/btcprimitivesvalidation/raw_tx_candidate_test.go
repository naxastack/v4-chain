package btcprimitivesvalidation

import (
	"bytes"
	"fmt"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/wire"
)

// Test-only candidate boundary, not the production evidence admission path.
// Sanity does not execute scripts, validate prevouts or authenticate a leaf's
// unique position. Keep coverage and issuance gates separate.
func parseCandidateTransaction(raw []byte) (*wire.MsgTx, error) {
	if len(raw) == 0 || len(raw) > 100*1024 {
		return nil, fmt.Errorf("raw transaction outside phase-one byte budget")
	}
	reader := bytes.NewReader(raw)
	var tx wire.MsgTx
	if err := tx.Deserialize(reader); err != nil {
		return nil, err
	}
	if reader.Len() != 0 {
		return nil, fmt.Errorf("trailing transaction bytes")
	}
	if err := blockchain.CheckTransactionSanity(btcutil.NewTx(&tx)); err != nil {
		return nil, err
	}
	return &tx, nil
}

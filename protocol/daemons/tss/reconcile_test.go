package tss

import (
	"bytes"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func TestLocalActivationDoesNotCreateShareOrRunProtocol(t *testing.T) {
	home := filepath.Join(t.TempDir(), "node")
	wallet := bytes.Repeat([]byte{9}, 32)
	if _, e := InitNode(home, "naxa-local", wallet, "N1", 1, "/ip4/127.0.0.1/tcp/19001"); e != nil {
		t.Fatal(e)
	}
	taskID := bytes.Repeat([]byte{4}, 32)
	prepared := filepath.Join(home, "prepared-"+hex.EncodeToString(taskID)+".public")
	if e := os.WriteFile(prepared, []byte{1, 2, 3}, 0600); e != nil {
		t.Fatal(e)
	}
	mismatched := types.TSSCeremony{TaskId: taskID, Operation: "DKG", Status: "Active", ActivationCertificate: []byte{9}}
	if e := activateLocalShare(home, mismatched); !errors.Is(e, ErrLocalRecoveryRequired) {
		t.Fatal("certificate conflict was not reported", e)
	}
	missing := types.TSSCeremony{TaskId: bytes.Repeat([]byte{5}, 32), Operation: "DKG", Status: "Active", ActivationCertificate: []byte{8}}
	if e := activateLocalShare(home, missing); !errors.Is(e, ErrLocalRecoveryRequired) {
		t.Fatal("invalid recovery evidence was not reported", e)
	}
	if _, e := os.Stat(filepath.Join(home, "journal.db")); !os.IsNotExist(e) {
		t.Fatal("protocol journal was created without a share", e)
	}
}

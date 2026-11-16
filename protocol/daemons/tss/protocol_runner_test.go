package tss

import (
	"bytes"
	"context"
	"encoding/hex"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"os"
	"path/filepath"
	"testing"
)

type activationReader struct {
	t    *testing.T
	home string
	task types.TSSCeremony
	cert []byte
}

func (r activationReader) State(context.Context, uint64, []byte, int64) (*types.QueryTSSStateResponse, error) {
	raw, e := os.ReadFile(filepath.Join(r.home, "prepared-"+hex.EncodeToString(r.task.TaskId)+".public"))
	if e != nil || !bytes.Equal(raw, r.cert) {
		r.t.Fatal("query before durable prepared evidence", e)
	}
	task := r.task
	task.Status = "Active"
	task.ActivationCertificate = r.cert
	return &types.QueryTSSStateResponse{Height: 1, Tasks: []types.TSSCeremony{task}}, nil
}
func TestRunnerGatePersistsBeforeReadingActivation(t *testing.T) {
	home := t.TempDir()
	if e := os.Chmod(home, 0700); e != nil {
		t.Fatal(e)
	}
	task := types.TSSCeremony{TaskId: bytes.Repeat([]byte{1}, 32)}
	cert := []byte{1, 2, 3}
	runner := ProtocolRunner{Config: Config{Home: home}, State: activationReader{t, home, task, cert}}
	if e := runner.gate(task)(context.Background(), cert); e != nil {
		t.Fatal(e)
	}
	if e := runner.gate(task)(context.Background(), []byte{4}); e == nil {
		t.Fatal("conflicting local certificate accepted")
	}
}

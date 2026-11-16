package tss

import (
	"context"
	"encoding/json"
	"github.com/dydxprotocol/v4-chain/protocol/tss/authorization"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/service"
	"testing"
)

type rejectedSigningReader struct {
	calls int
	view  authorization.View
}

func (r *rejectedSigningReader) ReadCommitted(context.Context, authorization.Query) (authorization.View, error) {
	r.calls++
	return r.view, nil
}
func TestSigningRunnerRejectsForgedOrUncommittedStateBeforeStorage(t *testing.T) {
	q := signingJob{RequestID: [32]byte{1}, PermitID: [32]byte{2}, Attempt: 1}
	raw, _ := json.Marshal(q)
	request := service.Request{ID: signingJobID(q), Operation: manifest.Sign, Payload: raw}
	r := &SigningRunner{Config: Config{Enabled: true, SigningEnabled: true, ChainID: "chain", GenesisID: [32]byte{3}, Home: "/path-that-must-never-be-opened"}}
	if e := r.PrepareExecution(context.Background(), request); e == nil {
		t.Fatal("missing trusted reader")
	}
	for _, v := range []authorization.View{{}, {ChainID: "wrong", Genesis: [32]byte{3}, Height: 1, CommitID: [32]byte{4}, Executable: true}, {ChainID: "chain", Genesis: [32]byte{3}, Height: 0, Executable: true}, {ChainID: "chain", Genesis: [32]byte{3}, Height: 1, CommitID: [32]byte{4}, Executable: false}} {
		reader := &rejectedSigningReader{view: v}
		r.State = reader
		if e := r.PrepareExecution(context.Background(), request); e == nil {
			t.Fatal("forged view accepted")
		}
		if reader.calls != 1 {
			t.Fatal("unexpected alternate state source")
		}
	}
	request.ID[0] ^= 1
	if e := r.Verify(context.Background(), request); e == nil {
		t.Fatal("job binding ignored")
	}
}

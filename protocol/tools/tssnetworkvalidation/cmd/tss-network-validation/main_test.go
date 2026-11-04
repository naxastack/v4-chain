package main

import (
	"bytes"
	"context"
	"errors"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"testing"
)

func TestMaintenanceCommandsRequireExplicitState(t *testing.T) {
	for _, name := range []string{"refresh", "reshare"} {
		var out bytes.Buffer
		e := run(context.Background(), []string{name}, &out)
		if !errors.Is(e, tss.ErrConfig) || out.Len() != 0 || tss.ExitCode(e) != 2 {
			t.Fatalf("%s produced a fake result", name)
		}
	}
}
func TestInvalidArgumentsProduceNoSuccessJSON(t *testing.T) {
	for _, args := range [][]string{nil, {"epoch-status"}, {"epoch-recover"}, {"sign"}, {"sign", "--unknown"}, {"worker", "--unknown"}, {"worker"}, {"init-identity"}, {"probe"}, {"dkg"}, {"dkg", "--members", "5"}, {"init-dkg"}, {"root-status"}, {"root-recover"}, {"not-a-command"}} {
		var out bytes.Buffer
		e := run(context.Background(), args, &out)
		if e == nil || out.Len() != 0 || tss.ExitCode(e) != 2 {
			t.Fatalf("arguments accepted: %v", args)
		}
	}
}

package runtime

import (
	"errors"
	"strings"
	"testing"
)

func TestSigningStageErrorDoesNotFormatCause(t *testing.T) {
	cause := errors.New("private-material-must-not-be-logged")
	err := &SigningStageError{stage: "sdk_receive", cause: cause}
	if !errors.Is(err, cause) || err.PublicSigningStage() != "sdk_receive" || strings.Contains(err.Error(), cause.Error()) {
		t.Fatal("public diagnostic leaked or lost error classification")
	}
}

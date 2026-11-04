package frost

import (
	"bytes"
	"errors"
	"github.com/taurusgroup/multi-party-sig/internal/round"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
)

// SessionDescriptor comes from the actual, once-created SDK session, never from
// the first peer message. No round internals or secret configuration escape.
type SessionDescriptor struct {
	SSID       []byte
	Protocol   string
	FinalRound uint16
}

func NewKeygenSession(self party.ID, members []party.ID, degree int, input []byte) (*protocol.MultiHandler, SessionDescriptor, error) {
	var d SessionDescriptor
	if len(members) < 2 || len(members) > 4 || degree < 1 || degree >= len(members) || len(input) != 32 {
		return nil, d, errors.New("keygen outside controlled validation bounds")
	}
	start := Keygen(curve.Secp256k1{}, self, append([]party.ID(nil), members...), degree)
	wrapped := func(id []byte) (round.Session, error) {
		r, e := start(id)
		if e != nil {
			return nil, e
		}
		d = SessionDescriptor{bytes.Clone(r.SSID()), r.ProtocolID(), uint16(r.FinalRoundNumber())}
		return r, nil
	}
	h, e := protocol.NewMultiHandler(wrapped, bytes.Clone(input))
	return h, d, e
}

// NewSigningSession captures the descriptor of the same real handler which
// consumes network messages. No nonce or round-internal type is exported.
func NewSigningSession(config *TaprootConfig, members []party.ID, message, input []byte) (*protocol.MultiHandler, SessionDescriptor, error) {
	var d SessionDescriptor
	if config == nil || len(members) < 2 || len(members) > 4 || len(message) != 32 || len(input) != 32 {
		return nil, d, errors.New("signing outside controlled validation bounds")
	}
	return newDescribedSession(SignTaproot(config, append([]party.ID(nil), members...), bytes.Clone(message)), input)
}

func NewRefreshSession(config *Config, members []party.ID, input []byte) (*protocol.MultiHandler, SessionDescriptor, error) {
	var d SessionDescriptor
	if config == nil || len(members) < 2 || len(members) > 4 || len(input) != 32 {
		return nil, d, errors.New("refresh outside controlled validation bounds")
	}
	return newDescribedSession(Refresh(config, append([]party.ID(nil), members...)), input)
}

func newDescribedSession(start protocol.StartFunc, input []byte) (*protocol.MultiHandler, SessionDescriptor, error) {
	var d SessionDescriptor
	wrapped := func(id []byte) (round.Session, error) {
		r, e := start(id)
		if e != nil {
			return nil, e
		}
		d = SessionDescriptor{bytes.Clone(r.SSID()), r.ProtocolID(), uint16(r.FinalRoundNumber())}
		return r, nil
	}
	h, e := protocol.NewMultiHandler(wrapped, bytes.Clone(input))
	return h, d, e
}

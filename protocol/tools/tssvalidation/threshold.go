// Package tssvalidation is an isolated, in-memory cryptographic experiment.
// It is not a production wallet or a node service.
package tssvalidation

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	bitcoin "github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"sort"
	"time"

	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/math/polynomial"
	"github.com/taurusgroup/multi-party-sig/pkg/math/sample"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
)

var group = curve.Secp256k1{}
var errInvalid = errors.New("invalid participants or metadata")
var errSession = errors.New("session rejected")
var activeSessions = make(chan struct{}, 2)

type PublicRoot = bitcoin.PublicRoot

// Fixture deliberately contains all simulated parties in one process.
// Unexported fields prevent accidental JSON disclosure; no secret-export API exists.
type Fixture struct {
	configs map[party.ID]*frost.Config
	root    PublicRoot
	epoch   uint64
}

func (*Fixture) String() string     { return "Fixture[REDACTED]" }
func (f *Fixture) Root() PublicRoot { return f.root }
func (f *Fixture) IDs() []party.ID {
	ids := make([]party.ID, 0, len(f.configs))
	for id := range f.configs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func scalarCopy(s curve.Scalar) curve.Scalar { return group.NewScalar().Set(s) }
func pointCopy(p curve.Point) curve.Point {
	// MarshalBinary/Equal may normalize the receiver in place in this SDK.
	// Copy coordinates first; serialization is not a concurrency-safe clone.
	return group.NewPoint().(*curve.Secp256k1Point).Set(p)
}
func cloneConfig(c *frost.Config) *frost.Config {
	m := make(map[party.ID]curve.Point, len(c.VerificationShares.Points))
	for id, p := range c.VerificationShares.Points {
		m[id] = pointCopy(p)
	}
	return &frost.Config{ID: c.ID, Threshold: c.Threshold, PrivateShare: scalarCopy(c.PrivateShare), PublicKey: pointCopy(c.PublicKey), ChainKey: bytes.Clone(c.ChainKey), VerificationShares: party.NewPointMap(m)}
}
func ValidatePartyIDs(ids []party.ID) error {
	if len(ids) < 2 || len(ids) > 4 {
		return errInvalid
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if len(id) == 0 || len(id) > 32 {
			return errInvalid
		}
		s := id.Scalar(group)
		b, _ := s.MarshalBinary()
		if s.IsZero() || seen[string(b)] {
			return errInvalid
		}
		seen[string(b)] = true
	}
	return nil
}
func RunFixture(ids []party.ID, required int) (*Fixture, error) {
	if ValidatePartyIDs(ids) != nil || (len(ids) != 3 && len(ids) != 4) || required != 2 {
		return nil, errInvalid
	}
	secret := sample.Scalar(rand.Reader, group)
	if secret.IsZero() {
		return nil, errInvalid
	}
	p := polynomial.NewPolynomial(group, required-1, secret)
	f := &Fixture{configs: map[party.ID]*frost.Config{}}
	if _, e := rand.Read(f.root.ChainCode[:]); e != nil {
		return nil, errSession
	}
	b, e := secret.ActOnBase().MarshalBinary()
	if e != nil {
		return nil, errInvalid
	}
	copy(f.root.Point[:], b)
	shares := map[party.ID]curve.Scalar{}
	pub := map[party.ID]curve.Point{}
	for _, id := range ids {
		shares[id] = p.Evaluate(id.Scalar(group))
		pub[id] = shares[id].ActOnBase()
	}
	for _, id := range ids {
		f.configs[id] = cloneConfig(&frost.Config{ID: id, Threshold: required - 1, PrivateShare: shares[id], PublicKey: secret.ActOnBase(), ChainKey: f.root.ChainCode[:], VerificationShares: party.NewPointMap(pub)})
	}
	if e := validateFixture(f); e != nil {
		return nil, e
	}
	return f, nil
}
func validateFixture(f *Fixture) error {
	if f == nil {
		return errInvalid
	}
	ids := f.IDs()
	if ValidatePartyIDs(ids) != nil {
		return errInvalid
	}
	for _, id := range ids {
		c := f.configs[id]
		if c == nil || c.PrivateShare == nil || c.PublicKey == nil || c.VerificationShares == nil {
			return errInvalid
		}
	}
	for _, id := range ids {
		c := f.configs[id]
		if c == nil || c.ID != id || c.Threshold != 1 || len(c.ChainKey) != 32 || !bytes.Equal(c.ChainKey, f.root.ChainCode[:]) || len(c.VerificationShares.Points) != len(ids) {
			return errInvalid
		}
		b, _ := pointCopy(c.PublicKey).MarshalBinary()
		if !bytes.Equal(b, f.root.Point[:]) {
			return errInvalid
		}
		for _, j := range ids {
			y := c.VerificationShares.Points[j]
			if y == nil || !pointCopy(y).Equal(f.configs[j].PrivateShare.ActOnBase()) {
				return errInvalid
			}
		}
		for i := 0; i < len(ids); i++ {
			for j := i + 1; j < len(ids); j++ {
				subset := []party.ID{ids[i], ids[j]}
				coeff := polynomial.Lagrange(group, subset)
				sum := group.NewPoint()
				for _, k := range subset {
					sum = sum.Add(coeff[k].Act(pointCopy(c.VerificationShares.Points[k])))
				}
				if !sum.Equal(pointCopy(c.PublicKey)) {
					return errInvalid
				}
			}
		}
	}
	return nil
}

type driveOptions struct {
	maxDeliveries int
	mutate        func(*protocol.Message) *protocol.Message
	reverse       bool
	replay        bool
}

func drive(ctx context.Context, ids []party.ID, starts map[party.ID]protocol.StartFunc, binding []byte, opt driveOptions) (map[party.ID]interface{}, error) {
	select {
	case activeSessions <- struct{}{}:
		defer func() { <-activeSessions }()
	default:
		return nil, ErrResourceBudget
	}
	if ValidatePartyIDs(ids) != nil {
		return nil, errInvalid
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	finish, err := processSessions.reserve(binding)
	if err != nil {
		return nil, err
	}
	defer finish()
	handlers := map[party.ID]*protocol.MultiHandler{}
	done := map[party.ID]bool{}
	results := map[party.ID]interface{}{}
	for _, id := range ids {
		if starts[id] == nil {
			return nil, errInvalid
		}
		h, e := protocol.NewMultiHandler(starts[id], binding)
		if e != nil {
			return nil, errSession
		}
		handlers[id] = h
	}
	limit := opt.maxDeliveries
	if limit <= 0 || limit > 1024 {
		limit = 1024
	}
	deliveries := 0
	totalBytes := 0
	type deliveryKey struct {
		from, to  party.ID
		round     uint64
		broadcast bool
	}
	seen := map[deliveryKey]bool{}
	order := append([]party.ID(nil), ids...)
	if opt.reverse {
		for i, j := 0, len(order)-1; i < j; i, j = i+1, j-1 {
			order[i], order[j] = order[j], order[i]
		}
	}
	for len(results) < len(ids) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		progress := false
		queued := 0
		for _, h := range handlers {
			queued += len(h.Listen())
		}
		if e := checkSessionBudget(deliveries, 0, queued, totalBytes); e != nil {
			return nil, e
		}
		// One bounded sweep: process each emitted message immediately, never queue unbounded data.
		for _, id := range order {
			if done[id] {
				continue
			}
			select {
			case msg, ok := <-handlers[id].Listen():
				progress = true
				if !ok {
					r, e := handlers[id].Result()
					if e != nil {
						return nil, errSession
					}
					results[id] = r
					done[id] = true
					continue
				}
				if msg == nil || msg.From != id || msg.RoundNumber == 0 {
					return nil, errSession
				}
				if e := checkSessionBudget(deliveries, len(msg.Data), queued, totalBytes); e != nil {
					return nil, e
				}
				for _, to := range ids {
					if to == id || !msg.IsFor(to) {
						continue
					}
					if done[to] {
						return nil, errSession
					}
					if ctx.Err() != nil {
						return nil, ctx.Err()
					}
					cp := *msg
					cp.Data = bytes.Clone(msg.Data)
					cp.SSID = bytes.Clone(msg.SSID)
					cp.BroadcastVerification = bytes.Clone(msg.BroadcastVerification)
					if opt.mutate != nil {
						changed := opt.mutate(&cp)
						if changed == nil {
							continue
						}
						cp = *changed
					}
					deliveries++
					totalBytes += len(cp.Data)
					if deliveries > limit {
						return nil, ErrResourceBudget
					}
					if e := checkSessionBudget(deliveries, len(cp.Data), queued, totalBytes); e != nil {
						return nil, e
					}
					if cp.From != id || !handlers[to].CanAccept(&cp) {
						return nil, errSession
					}
					attempts := 1
					if opt.replay {
						attempts = 2
					}
					for attempt := 0; attempt < attempts; attempt++ {
						key := deliveryKey{from: id, to: to, round: uint64(cp.RoundNumber), broadcast: cp.Broadcast}
						if seen[key] {
							return nil, errSession
						}
						seen[key] = true
						if ctx.Err() != nil {
							return nil, ctx.Err()
						}
						handlers[to].Accept(&cp)
					}
				}
			default:
			}
		}
		if !progress {
			return nil, errors.New("session stalled")
		}
	}
	return results, nil
}
func sessionBinding(domain string, metadata []byte) ([]byte, error) {
	var fresh [32]byte
	if _, e := rand.Read(fresh[:]); e != nil {
		return nil, errSession
	}
	h := sha256.New()
	h.Write([]byte(domain))
	h.Write(metadata)
	h.Write(fresh[:])
	return h.Sum(nil), nil
}

type SignerSet struct {
	configs  map[party.ID]*frost.TaprootConfig
	output   OutputPlan
	epoch    uint64
	metadata []byte
}

func (*SignerSet) String() string { return "SignerSet[REDACTED]" }
func RunThresholdSign(ctx context.Context, s *SignerSet, selected []party.ID, msg [32]byte) ([64]byte, error) {
	var zero [64]byte
	if s == nil || ValidatePartyIDs(selected) != nil {
		return zero, errInvalid
	}
	metadata := append(bytes.Clone(s.metadata), msg[:]...)
	var epoch [8]byte
	binary.BigEndian.PutUint64(epoch[:], s.epoch)
	metadata = append(metadata, epoch[:]...)
	starts := map[party.ID]protocol.StartFunc{}
	for _, id := range selected {
		c := s.configs[id]
		if c == nil || c.ID != id || c.Threshold != 1 || c.PrivateShare == nil || !bytes.Equal(c.PublicKey, s.output.Key[:]) || c.VerificationShares[id] == nil {
			return zero, errInvalid
		}
		if !c.PrivateShare.ActOnBase().Equal(pointCopy(c.VerificationShares[id])) {
			return zero, errInvalid
		}
		for _, other := range selected {
			if s.configs[other] == nil || s.configs[other].VerificationShares[id] == nil || !pointCopy(c.VerificationShares[id]).Equal(pointCopy(s.configs[other].VerificationShares[id])) {
				return zero, errInvalid
			}
		}
		metadata = append(metadata, byte(len(id)))
		metadata = append(metadata, []byte(id)...)
		isolated := &frost.TaprootConfig{ID: c.ID, Threshold: c.Threshold, PrivateShare: scalarCopy(c.PrivateShare).(*curve.Secp256k1Scalar), PublicKey: bytes.Clone(c.PublicKey), ChainKey: bytes.Clone(c.ChainKey), VerificationShares: map[party.ID]*curve.Secp256k1Point{}}
		for k, v := range c.VerificationShares {
			if v == nil {
				return zero, errInvalid
			}
			isolated.VerificationShares[k] = pointCopy(v).(*curve.Secp256k1Point)
		}
		starts[id] = frost.SignTaproot(isolated, selected, msg[:])
	}
	binding, e := sessionBinding("naxa-demo-sign-v1", metadata)
	if e != nil {
		return zero, e
	}
	results, e := drive(ctx, selected, starts, binding, driveOptions{})
	if e != nil {
		return zero, e
	}
	return collectSignatures(results, selected, s.output.Key, msg)
}

func refreshSubset(ctx context.Context, f *Fixture, ids []party.ID) (*Fixture, error) {
	return refreshSubsetWithHooks(ctx, f, ids, refreshHooks{})
}
func RefreshFixture(ctx context.Context, f *Fixture) (*Fixture, error) {
	if f == nil {
		return nil, errInvalid
	}
	return refreshSubset(ctx, f, f.IDs())
}

package tssvalidation

import (
	"bytes"
	"context"

	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"

	"naxa.local/tssvalidation/internal/repair"
)

func ReshareSameThreshold(ctx context.Context, f *Fixture, targets []party.ID) (*Fixture, error) {
	return reshare(ctx, f, targets, nil)
}

// inject is available only inside this package's tests; never exposed by CLI.
func reshare(ctx context.Context, f *Fixture, targets []party.ID, inject func() error) (*Fixture, error) {
	return reshareWithHooks(ctx, f, targets, reshareHooks{afterRefresh: inject})
}

type reshareHooks struct {
	afterRefresh func() error
	afterTarget  func(int, *Fixture) error
}

func reshareMetadata(f *Fixture, targets, helpers []party.ID, target party.ID) []byte {
	// Reuse canonical, length-delimited old/new membership and rule binding.
	metadata := refreshMetadata(f, targets)
	metadata = append(metadata, byte(len(helpers)))
	for _, id := range helpers {
		metadata = append(metadata, byte(len(id)))
		metadata = append(metadata, []byte(id)...)
	}
	metadata = append(metadata, byte(len(target)))
	return append(metadata, []byte(target)...)
}

func reshareWithHooks(ctx context.Context, f *Fixture, targets []party.ID, hooks reshareHooks) (*Fixture, error) {
	if f == nil || validateFixture(f) != nil || ValidatePartyIDs(targets) != nil || len(targets) < 3 || len(targets) > 4 {
		return nil, errInvalid
	}
	helpers := f.IDs()[:2]
	h, e := refreshSubset(ctx, f, helpers)
	if e != nil {
		return nil, e
	}
	if hooks.afterRefresh != nil {
		if e := hooks.afterRefresh(); e != nil {
			return nil, e
		}
	}
	next := &Fixture{root: f.root, epoch: f.epoch + 1, configs: map[party.ID]*frost.Config{}}
	pub := map[party.ID]curve.Point{}
	for index, target := range targets {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if c := h.configs[target]; c != nil {
			next.configs[target] = cloneConfig(c)
			pub[target] = pointCopy(c.VerificationShares.Points[target])
			if hooks.afterTarget != nil {
				if e := hooks.afterTarget(index+1, next); e != nil {
					return nil, e
				}
			}
			continue
		}
		coeff, e := repair.LagrangeAt(helpers, target)
		if e != nil {
			return nil, e
		}
		y := group.NewPoint()
		for _, id := range helpers {
			y = y.Add(coeff[id].Act(pointCopy(h.configs[id].VerificationShares.Points[id])))
		}
		metadata := reshareMetadata(f, targets, helpers, target)
		binding, e := sessionBinding("naxa-demo-rts-v1", metadata)
		if e != nil {
			return nil, e
		}
		plan := repair.Plan{Helpers: helpers, Target: target, Required: 2}
		copy(plan.Binding[:], binding)
		inbox := map[party.ID][]repair.DeltaPacket{}
		for _, id := range helpers {
			packets, e := repair.Part1(plan, id, h.configs[id].PrivateShare)
			if e != nil {
				return nil, e
			}
			for _, p := range packets {
				inbox[p.To] = append(inbox[p.To], p)
			}
		}
		sigmas := []repair.SigmaPacket{}
		for _, id := range helpers {
			s, e := repair.Part2(plan, id, inbox[id])
			if e != nil {
				return nil, e
			}
			sigmas = append(sigmas, s)
		}
		share, e := repair.Part3(plan, sigmas, pointCopy(y))
		if e != nil {
			return nil, e
		}
		next.configs[target] = &frost.Config{ID: target, Threshold: 1, PrivateShare: share, PublicKey: pointCopy(h.configs[helpers[0]].PublicKey), ChainKey: bytes.Clone(f.root.ChainCode[:])}
		pub[target] = y
		if hooks.afterTarget != nil {
			if e := hooks.afterTarget(index+1, next); e != nil {
				return nil, e
			}
		}
	}
	for _, id := range targets {
		c := next.configs[id]
		c.VerificationShares = party.NewPointMap(pub)
		next.configs[id] = cloneConfig(c)
	}
	if e := ValidateReshareResult(ctx, f, next, targets); e != nil {
		return nil, e
	}
	return next, nil
}

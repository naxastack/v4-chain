package noderuntime

import (
	"context"
	"errors"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
)

var ErrRegistryMigrationRequired = errors.New("registry storage format changed; stop node and migrate observer state explicitly")

type registryQueryV2 interface {
	registry.SourceV2
	ConfiguredV2(context.Context) (bool, error)
}
type registryFrame struct {
	legacy *registry.Index
	v2     *rw.RegistrySnapshotRefV2
}

func (f registryFrame) page() (registry.Page, error) {
	if f.v2 != nil {
		ref, e := registry.RefFromWire(*f.v2)
		if e != nil {
			return registry.Page{}, e
		}
		return registry.PageFromV2(ref), nil
	}
	if f.legacy == nil {
		return registry.Page{}, registry.ErrSnapshot
	}
	return f.legacy.SnapshotPage()
}
func (f registryFrame) height() uint64 {
	if f.v2 != nil {
		return f.v2.NaxaHeight
	}
	return f.legacy.Ref.Height
}
func (f registryFrame) version() uint64 {
	if f.v2 != nil {
		return 0
	}
	return f.legacy.Ref.Version
}
func (r *Runtime) loadFrame(ctx context.Context) (registryFrame, error) {
	if r.registryQuery != nil {
		configured, e := r.registryQuery.ConfiguredV2(ctx)
		if e != nil {
			return registryFrame{}, e
		}
		if configured {
			ref, e := r.registryQuery.ManifestV2(ctx)
			if e != nil {
				return registryFrame{}, e
			}
			if ref.State.NaxaChainId != r.cfg.ChainID {
				return registryFrame{}, registry.ErrSnapshot
			}
			return registryFrame{v2: &ref}, nil
		}
	}
	index, e := r.load(ctx)
	return registryFrame{legacy: index}, e
}

// SetRegistryAddressCodec is host injection, before Start. The embedded package
// uses the host's existing canonical account encoding instead of importing SDK
// or inventing a Bech32 prefix. Tests may keep the legacy-only constructor port.
func (r *Runtime) SetRegistryAddressCodec(encode func([]byte) (string, error)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.started || r.closed || encode == nil {
		return errors.New("registry address codec must be installed before start")
	}
	if !r.cfg.Enabled {
		return nil
	}
	if r.gateway == nil {
		return errors.New("local registry gateway unavailable")
	}
	r.addressCodec = encode
	r.registryQuery = r.gateway
	return nil
}

func (f registryFrame) format() uint32 {
	if f.v2 != nil {
		return 2
	}
	return 1
}
func (f registryFrame) revision() uint64 {
	if f.v2 != nil {
		return f.v2.State.Revision
	}
	return 0
}

var errRegistryInstallStep = errors.New("registry installation step failed")

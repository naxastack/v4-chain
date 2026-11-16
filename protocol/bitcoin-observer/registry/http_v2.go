package registry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/cosmos/gogoproto/jsonpb"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
)

// SourceV2 serves fixed-height typed references. The owner authenticates the
// local synchronized NAXA endpoint; public digest verification is not authority.
type SourceV2 interface {
	ManifestV2(context.Context) (rw.RegistrySnapshotRefV2, error)
	RevisionsV2(context.Context, rw.RegistrySnapshotRefV2, uint64, uint32) ([]rw.PublicRegistryRevisionV2, uint64, bool, error)
}

func (g *Gateway) synchronized(ctx context.Context) error {
	var status struct {
		Syncing *bool `json:"syncing"`
	}
	if e := g.get(ctx, "/cosmos/base/tendermint/v1beta1/syncing", 0, &status); e != nil {
		return e
	}
	if status.Syncing == nil || *status.Syncing {
		return ErrSnapshot
	}
	return nil
}
func (g *Gateway) ManifestV2(ctx context.Context) (rw.RegistrySnapshotRefV2, error) {
	var ref rw.RegistrySnapshotRefV2
	if e := g.synchronized(ctx); e != nil {
		return ref, e
	}
	var response struct {
		Snapshot json.RawMessage `json:"snapshot"`
	}
	if e := g.get(ctx, "/naxa/btcbridge/v2/registry-manifest", 0, &response); e != nil {
		return ref, e
	}
	if e := jsonpb.Unmarshal(bytes.NewReader(response.Snapshot), &ref); e != nil {
		return ref, e
	}
	return ref, rw.ValidateSnapshot(ref)
}
func snapshotQuery(ref rw.RegistrySnapshotRefV2) (url.Values, error) {
	if e := rw.ValidateSnapshot(ref); e != nil {
		return nil, e
	}
	s, e := (&jsonpb.Marshaler{OrigName: true, EmitDefaults: true}).MarshalToString(&ref)
	if e != nil {
		return nil, e
	}
	var fields map[string]any
	decoder := json.NewDecoder(strings.NewReader(s))
	decoder.UseNumber()
	if e = decoder.Decode(&fields); e != nil {
		return nil, e
	}
	query := url.Values{}
	var flatten func(string, map[string]any) error
	flatten = func(prefix string, values map[string]any) error {
		for k, v := range values {
			key := prefix + "." + k
			switch v := v.(type) {
			case map[string]any:
				if e := flatten(key, v); e != nil {
					return e
				}
			case nil:
				// Proto JSON emits null for unset byte fields; absence is the same wire value.
				continue
			case string:
				query.Set(key, v)
			case bool:
				query.Set(key, strconv.FormatBool(v))
			case json.Number:
				query.Set(key, string(v))
			default:
				return ErrSnapshot
			}
		}
		return nil
	}
	if e = flatten("snapshot", fields); e != nil {
		return nil, e
	}
	return query, nil
}
func (g *Gateway) RevisionsV2(ctx context.Context, ref rw.RegistrySnapshotRefV2, after uint64, limit uint32) ([]rw.PublicRegistryRevisionV2, uint64, bool, error) {
	if limit == 0 || limit > 128 || after > ref.State.Revision {
		return nil, 0, false, ErrSnapshot
	}
	if e := g.synchronized(ctx); e != nil {
		return nil, 0, false, e
	}
	q, e := snapshotQuery(ref)
	if e != nil {
		return nil, 0, false, e
	}
	q.Set("after_revision", fmt.Sprint(after))
	q.Set("limit", fmt.Sprint(limit))
	var response struct {
		Snapshot json.RawMessage   `json:"snapshot"`
		Events   []json.RawMessage `json:"events"`
		Next     string            `json:"next_revision"`
		Complete bool              `json:"complete"`
	}
	if e = g.get(ctx, "/naxa/btcbridge/v2/registry-revisions?"+q.Encode(), ref.NaxaHeight, &response); e != nil {
		return nil, 0, false, e
	}
	var got rw.RegistrySnapshotRefV2
	if e = jsonpb.Unmarshal(bytes.NewReader(response.Snapshot), &got); e != nil {
		return nil, 0, false, e
	}
	a, _ := ref.Marshal()
	b, _ := got.Marshal()
	if !bytes.Equal(a, b) {
		return nil, 0, false, ErrSnapshot
	}
	if response.Next == "" {
		response.Next = "0"
	}
	next, e := strconv.ParseUint(response.Next, 10, 64)
	if e != nil || len(response.Events) > int(limit) || next != after+uint64(len(response.Events)) || next > ref.State.Revision || response.Complete != (next == ref.State.Revision) {
		return nil, 0, false, ErrSnapshot
	}
	events := make([]rw.PublicRegistryRevisionV2, len(response.Events))
	size := 0
	for i, raw := range response.Events {
		if len(raw) > 16<<10 {
			return nil, 0, false, ErrSnapshot
		}
		if e = jsonpb.Unmarshal(bytes.NewReader(raw), &events[i]); e != nil {
			return nil, 0, false, e
		}
		size += events[i].Size()
		if events[i].Size() > 2048 || size > 256<<10 || events[i].Revision != after+uint64(i)+1 {
			return nil, 0, false, ErrSnapshot
		}
	}
	if !response.Complete && len(events) == 0 {
		return nil, 0, false, ErrSnapshot
	}
	return events, next, response.Complete, nil
}

// InstallStep fetches at most one fixed-height page. A caller retains id and
// reference until complete; subsequent ticks resume the persisted cursor.
func (d *RegistryDB) InstallStep(ctx context.Context, source SourceV2, id string, ref rw.RegistrySnapshotRefV2) (bool, error) {
	if source == nil {
		return false, ErrSnapshot
	}
	hash, e := localRef(ref).ContentViewID()
	if e != nil || fmt.Sprintf("%x", hash) != id {
		return false, ErrSnapshot
	}
	after, complete, e := d.Progress(ctx, id)
	if e != nil || complete {
		return complete, e
	}
	if after == ref.State.Revision {
		return true, d.Activate(ctx, id)
	}
	events, next, done, e := source.RevisionsV2(ctx, ref, after, 128)
	if e != nil {
		return false, e
	}
	if next != after+uint64(len(events)) || done != (next == ref.State.Revision) {
		return false, ErrSnapshot
	}
	if e = d.ApplyPage(ctx, id, events); e != nil {
		return false, e
	}
	if done {
		return true, d.Activate(ctx, id)
	}
	return false, nil
}

// ConfiguredV2 selects the explicit on-chain format. A failed policy query must
// not be interpreted as permission to fall back to a legacy registry.
func (g *Gateway) ConfiguredV2(ctx context.Context) (bool, error) {
	if e := g.synchronized(ctx); e != nil {
		return false, e
	}
	var response struct {
		Configured bool `json:"configured"`
	}
	if e := g.get(ctx, "/naxa/btcbridge/v2/tss-address-policy", 0, &response); e != nil {
		return false, e
	}
	return response.Configured, nil
}

// Package ledgeraudit independently recomputes public isolated ledger totals.
// It has no SDK, database, network, signing, or ledger mutation capability.
package ledgeraudit

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"

	"github.com/btcsuite/btcd/chaincfg"
)

const MaxBytes = 128 << 20
const MaxLine = 1 << 20
const MaxRows = 100000

type Header struct {
	Version                   uint32
	ChainID                   string
	Height                    uint64
	AppHash                   string
	Network, Genesis, TipHash string
	TipHeight, Depth          uint32
	Denom, Escrow, Pool       string
	Assets                    map[uint32]string
}
type Balance struct{ Address, Denom, Amount string }
type Position struct {
	Owner                  string
	Number, AssetID        uint32
	Pool, Amount, Reserved string
}
type record struct {
	Kind   string
	Key    []byte          `json:",omitempty"`
	Value  json.RawMessage `json:",omitempty"`
	Count  uint64          `json:",omitempty"`
	Digest string          `json:",omitempty"`
}

func validHeader(h Header) bool {
	a, e := hex.DecodeString(h.AppHash)
	tip, te := hex.DecodeString(h.TipHash)
	return h.Version == 1 && h.ChainID != "" && len(h.ChainID) <= 128 && h.Height > 0 && e == nil && len(a) == 32 && te == nil && len(tip) == 32 && h.Network == "regtest" && h.Genesis == chaincfg.RegressionNetParams.GenesisHash.String() && h.Depth == 2 && h.Denom == "naxabtc" && h.Escrow != "" && h.Assets[2] == h.Denom
}
func decode(raw []byte, dst any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(dst); e != nil {
		return e
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("trailing JSON")
	}
	return nil
}

type Writer struct {
	w           io.Writer
	h           hash.Hash
	count, size uint64
	seen        map[string]bool
	closed      bool
	fault       error
}

func NewWriter(w io.Writer, h Header) (*Writer, error) {
	if w == nil || !validHeader(h) {
		return nil, errors.New("invalid audit domain")
	}
	a := &Writer{w: w, h: sha256.New(), seen: map[string]bool{}}
	b, e := json.Marshal(h)
	if e != nil {
		return nil, e
	}
	if e = a.line(record{Kind: "header", Value: b}, true); e != nil {
		return nil, e
	}
	return a, nil
}
func (a *Writer) line(r record, hashed bool) error {
	if a.closed || a.fault != nil {
		return errors.New("audit writer closed or failed")
	}
	b, e := json.Marshal(r)
	if e != nil {
		return e
	}
	b = append(b, '\n')
	if len(b) > MaxLine || a.size+uint64(len(b)) > MaxBytes {
		return errors.New("audit byte budget exceeded")
	}
	n, e := a.w.Write(b)
	if e == nil && n != len(b) {
		e = io.ErrShortWrite
	}
	if e != nil {
		a.fault = e
		return e
	}
	a.size += uint64(len(b))
	if hashed {
		_, _ = a.h.Write(b)
	}
	return nil
}
func (a *Writer) Add(kind string, key []byte, value any) error {
	if kind != "bridge" && kind != "bank" && kind != "position" && kind != "supply" {
		return errors.New("unsupported audit kind")
	}
	id := kind + "/" + string(key)
	if len(key) == 0 || a.count >= MaxRows || a.seen[id] {
		return errors.New("duplicate or excessive audit rows")
	}
	if kind == "bridge" {
		if raw, ok := value.(json.RawMessage); ok {
			value = []byte(raw)
		}
	}
	b, e := json.Marshal(value)
	if e != nil {
		return e
	}
	if e = a.line(record{Kind: kind, Key: key, Value: b}, true); e != nil {
		return e
	}
	a.seen[id] = true
	a.count++
	return nil
}
func (a *Writer) Finish() error {
	if e := a.line(record{Kind: "footer", Count: a.count, Digest: hex.EncodeToString(a.h.Sum(nil))}, false); e != nil {
		return e
	}
	a.closed = true
	return nil
}

type image struct {
	header Header
	rows   map[string]record
}

func read(r io.Reader) (image, error) {
	out := image{rows: map[string]record{}}
	s := bufio.NewScanner(io.LimitReader(r, MaxBytes+1))
	s.Buffer(make([]byte, 4096), MaxLine)
	digest := sha256.New()
	line := 0
	size := 0
	footer := false
	for s.Scan() {
		b := s.Bytes()
		size += len(b) + 1
		if size > MaxBytes {
			return out, errors.New("audit byte budget exceeded")
		}
		var row record
		if e := decode(b, &row); e != nil {
			return out, e
		}
		if footer {
			return out, errors.New("data after audit footer")
		}
		if row.Kind == "footer" {
			if line == 0 || row.Count != uint64(len(out.rows)) || row.Digest != hex.EncodeToString(digest.Sum(nil)) || len(row.Key) != 0 || len(row.Value) != 0 {
				return out, errors.New("invalid audit footer")
			}
			footer = true
			continue
		}
		_, _ = digest.Write(b)
		_, _ = digest.Write([]byte{'\n'})
		if line == 0 {
			if row.Kind != "header" || len(row.Key) != 0 || decode(row.Value, &out.header) != nil || !validHeader(out.header) {
				return out, errors.New("invalid audit header")
			}
		} else {
			if row.Kind != "bridge" && row.Kind != "bank" && row.Kind != "position" && row.Kind != "supply" {
				return out, errors.New("invalid audit entry")
			}
			id := row.Kind + "/" + string(row.Key)
			if len(row.Key) == 0 || len(row.Value) == 0 || len(out.rows) >= MaxRows {
				return out, errors.New("audit entry budget")
			}
			if _, ok := out.rows[id]; ok {
				return out, fmt.Errorf("duplicate audit entry %x", row.Key)
			}
			row.Key = bytes.Clone(row.Key)
			row.Value = bytes.Clone(row.Value)
			if row.Kind == "bridge" {
				var raw []byte
				if decode(row.Value, &raw) != nil || len(raw) == 0 {
					return out, errors.New("invalid raw bridge bytes")
				}
				row.Value = raw
			}
			out.rows[id] = row
		}
		if row.Count != 0 || row.Digest != "" {
			return out, errors.New("unexpected audit footer fields")
		}
		line++
	}
	if e := s.Err(); e != nil {
		return out, e
	}
	if !footer {
		return out, errors.New("missing audit footer")
	}
	return out, nil
}

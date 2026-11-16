package noderuntime

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/dydxprotocol/v4-chain/bitcoin-observer/statemigration"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

var ErrBindingUncertain = errors.New("observer binding publication uncertain; inspect completed target, do not reset source")

type observerBinding struct {
	Format                                    uint32
	Source, Target, QuotaRoot, Chain, Account string
	Config                                    store.Config
	SourceStamp                               [32]byte
}

func bindingPath(root, source string) string {
	hash := sha256.Sum256(append([]byte("naxa/observer/binding/v2\x00"), []byte(source)...))
	return filepath.Join(root, "observer-binding-v2-"+hex.EncodeToString(hash[:])+".json")
}
func validateBinding(b observerBinding) error {
	if b.Format != 2 || b.Chain == "" || len(b.Chain) > 128 || b.Account == "" || len(b.Account) > 128 || b.Source == b.Target || b.SourceStamp == ([32]byte{}) || b.Config.Domain == ([32]byte{}) {
		return statemigration.ErrState
	}
	for _, p := range []string{b.Source, b.Target, b.QuotaRoot} {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p {
			return statemigration.ErrState
		}
	}
	if filepath.Dir(b.Source) != b.QuotaRoot || filepath.Dir(b.Target) != b.QuotaRoot {
		return statemigration.ErrState
	}
	return nil
}
func readBinding(path string) (observerBinding, error) {
	var b observerBinding
	info, e := os.Lstat(path)
	if e != nil {
		return b, e
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 16<<10 {
		return b, statemigration.ErrState
	}
	file, e := os.Open(path)
	if e != nil {
		return b, e
	}
	defer file.Close()
	raw, e := io.ReadAll(io.LimitReader(file, 16<<10+1))
	if e != nil || len(raw) > 16<<10 {
		return b, statemigration.ErrState
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if e = decoder.Decode(&b); e != nil {
		return b, statemigration.ErrState
	}
	if decoder.Decode(new(any)) != io.EOF {
		return b, statemigration.ErrState
	}
	return b, validateBinding(b)
}
func publishObserverBinding(b observerBinding) error {
	if e := validateBinding(b); e != nil {
		return e
	}
	path := bindingPath(b.QuotaRoot, b.Source)
	old, e := readBinding(path)
	if e == nil {
		if old != b {
			return statemigration.ErrState
		}
		return syncBindingParent(b.QuotaRoot)
	}
	if !os.IsNotExist(e) {
		return e
	}
	body, e := json.Marshal(b)
	if e != nil || len(body) > 16<<10 {
		return statemigration.ErrState
	}
	file, e := os.CreateTemp(b.QuotaRoot, ".observer-binding-*.tmp")
	if e != nil {
		return e
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	if _, e = file.Write(body); e != nil {
		file.Close()
		return e
	}
	if e = file.Sync(); e != nil {
		file.Close()
		return e
	}
	if e = file.Close(); e != nil {
		return e
	}
	if e = os.Rename(temporary, path); e != nil {
		return e
	}
	dir, e := os.Open(b.QuotaRoot)
	if e != nil {
		return errors.Join(ErrBindingUncertain, e)
	}
	defer dir.Close()
	if e = dir.Sync(); e != nil {
		return errors.Join(ErrBindingUncertain, e)
	}
	return nil
}
func resolveObserverDBPath(c Config, original string, want store.Config) (string, *[32]byte, error) {
	b, e := readBinding(bindingPath(c.QuotaRoot, original))
	if os.IsNotExist(e) {
		return original, nil, nil
	}
	if e != nil {
		return "", nil, e
	}
	if b.Source != original || b.QuotaRoot != c.QuotaRoot || b.Chain != c.ChainID || b.Account != c.Account || b.Config != want {
		return "", nil, statemigration.ErrState
	}
	for _, p := range []string{b.QuotaRoot, b.Target} {
		resolved, e := filepath.EvalSymlinks(p)
		if e != nil || resolved != p {
			return "", nil, statemigration.ErrState
		}
		info, e := os.Stat(p)
		if e != nil || !info.IsDir() {
			return "", nil, statemigration.ErrState
		}
	}
	id := b.SourceStamp
	return b.Target, &id, nil
}

func syncBindingParent(root string) error {
	dir, e := os.Open(root)
	if e != nil {
		return errors.Join(ErrBindingUncertain, e)
	}
	defer dir.Close()
	if e = dir.Sync(); e != nil {
		return errors.Join(ErrBindingUncertain, e)
	}
	return nil
}

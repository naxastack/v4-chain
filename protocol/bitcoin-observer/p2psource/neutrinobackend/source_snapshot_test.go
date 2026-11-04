package neutrinobackend

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOwnedSnapshotIntegrity(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "third_party", "neutrino"))
	if err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil || real != root {
		t.Fatal("external/symlink source refused", real, err)
	}
	expected := make(map[string]string)
	readManifest := func(name string, want int) {
		f, e := os.Open(filepath.Join(root, name))
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		scanner := bufio.NewScanner(f)
		count := 0
		for scanner.Scan() {
			fields := strings.Fields(scanner.Text())
			if len(fields) != 2 {
				t.Fatal("invalid manifest line", name)
			}
			digest, e := hex.DecodeString(fields[0])
			if e != nil || len(digest) != 32 {
				t.Fatal("invalid source digest")
			}
			path := strings.TrimPrefix(fields[1], "./")
			if filepath.IsAbs(path) || strings.Contains(path, "..") || filepath.ToSlash(filepath.Clean(path)) != path {
				t.Fatal("unsafe source path", path)
			}
			expected[path] = fields[0]
			count++
		}
		if e = scanner.Err(); e != nil {
			t.Fatal(e)
		}
		if count != want {
			t.Fatal("manifest count", name, count, want)
		}
	}
	readManifest("UPSTREAM.sha256", 93)
	readManifest("PATCHED.sha256", 7)
	metadata := map[string]bool{"UPSTREAM.sha256": true, "PATCHED.sha256": true, "UPSTREAM.md": true}
	seen := 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.Type()&os.ModeSymlink != 0 {
			t.Fatalf("symlink in owned source: %s", path)
		}
		if d.IsDir() {
			return nil
		}
		rel, e := filepath.Rel(root, path)
		if e != nil {
			return e
		}
		rel = filepath.ToSlash(rel)
		if metadata[rel] {
			return nil
		}
		want, ok := expected[rel]
		if !ok {
			t.Fatalf("unreviewed source file: %s", rel)
		}
		data, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		got := sha256.Sum256(data)
		if hex.EncodeToString(got[:]) != want {
			t.Fatalf("source drift: %s", rel)
		}
		seen++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen != len(expected) {
		t.Fatal("source files missing", seen, len(expected))
	}
}

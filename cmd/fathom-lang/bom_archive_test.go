package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestArchiveJoinedTarsAreRefused(t *testing.T) {
	one := func(name string) []byte {
		var b bytes.Buffer
		w := tar.NewWriter(&b)
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: 2}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("a\n")); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	zip := func(src []byte) []byte {
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		_, _ = w.Write(src)
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	padded := append(one("a.md"), make([]byte, 8192)...)
	for name, c := range map[string]struct {
		src     []byte
		refused bool
	}{
		"one":         {one("a.md"), false},
		"padded":      {padded, false},
		"joined":      {append(one("a.md"), one("b.md")...), true},
		"joined-gzip": {append(zip(one("a.md")), zip(one("b.md"))...), true},
		"gzip-joined": {zip(append(one("a.md"), one("b.md")...)), true},
	} {
		at := filepath.Join(t.TempDir(), "t.tar")
		if err := os.WriteFile(at, c.src, 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := openTarball(at, 1<<20)
		if got := err != nil && strings.Contains(err.Error(), "data-after-end"); got != c.refused || !c.refused && err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A device is not a regular file, so it takes the path a pipe takes.
func TestArchiveNotARegularFile(t *testing.T) {
	if _, err := openTarball(os.DevNull, 1<<20); err == nil || !strings.Contains(err.Error(), "malformed") {
		t.Errorf("%v", err)
	}
}

func TestSBOMByteOrderMarkChangesNoStop(t *testing.T) {
	bom := func(mark string) string {
		dir := t.TempDir()
		for name, src := range map[string]string{
			"package.json": `{"name":"a","dependencies":{"x":"1.0.0"}}`,
			"a.js":         "import x from 'x'\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(mark+src), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		var out bytes.Buffer
		if err := cmdSBOM(t.Context(), []string{"-root", dir}, &out); err != nil {
			t.Errorf("%q: %v", mark, err)
		}
		// The provenance property holds the digests of the raw bytes, so it differs.
		var kept []string
		for _, line := range strings.Split(out.String(), "\n") {
			if !strings.Contains(line, "sha256") && !strings.Contains(line, "serialNumber") {
				kept = append(kept, line)
			}
		}
		return strings.Join(kept, "\n")
	}
	if want, got := bom(""), bom("\ufeff"); got != want {
		t.Errorf("with a byte order mark:\n%s\nwithout:\n%s", got, want)
	}
}

func TestGoldenByteOrderMarkHidesNoFrontMatter(t *testing.T) {
	outline := func(mark string) string {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte(mark+"---\ntitle: x\n---\n# H\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		r, err := lang.New()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		got, err := readOne(t.Context(), r, dir, nil, "a.md")
		if err != nil || got.Result == nil {
			t.Fatal(err, got.Error)
		}
		out, err := json.Marshal(got.Result.Symbols)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	if want, got := outline(""), outline("\ufeff"); got != want {
		t.Errorf("with a byte order mark: %s\nwithout: %s", got, want)
	}
}

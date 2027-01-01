package deps_test

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func readFixtureCargoLock(t *testing.T) ([]byte, deps.CargoLockfile) {
	t.Helper()
	src, err := os.ReadFile("testdata/cargolock/project/Cargo.lock")
	if err != nil {
		t.Fatal(err)
	}
	got := deps.ReadCargoLockfile(src)
	if got.Refused != "" || got.LockfileVersion != 4 {
		t.Fatalf("refused %q version %d", got.Refused, got.LockfileVersion)
	}
	return src, got
}

// cargo-metadata.json is `cargo metadata --locked --all-features` over testdata/cargolock/project, cut to name,
// version and source. An unused patch is no package there.
func TestCargoLockAgreesWithCargoMetadata(t *testing.T) {
	_, got := readFixtureCargoLock(t)
	data, err := os.ReadFile("testdata/cargolock/cargo-metadata.json")
	if err != nil {
		t.Fatal(err)
	}
	var native []struct {
		Name, Version string
		Source        *string
	}
	if err := json.Unmarshal(data, &native); err != nil {
		t.Fatal(err)
	}
	var want, mine []string
	for _, p := range native {
		class := "in-tree"
		if p.Source != nil {
			class, _, _ = strings.Cut(*p.Source, "+")
		}
		want = append(want, p.Name+" "+p.Version+" "+class)
	}
	for _, e := range got.Entries {
		if !e.UnusedPatch {
			mine = append(mine, e.Name+" "+e.Version+" "+e.Source)
		}
	}
	if !reflect.DeepEqual(mine, want) {
		t.Errorf("entries\n got %v\nwant %v", mine, want)
	}
}

func TestReadCargoLockEntries(t *testing.T) {
	src, got := readFixtureCargoLock(t)
	unused := 0
	for _, e := range got.Entries {
		text := string(src[e.StartByte:e.EndByte])
		if !strings.HasPrefix(text, "[[") || !strings.Contains(text, `name = "`+e.Name+`"`) || strings.HasSuffix(text, "\n") {
			t.Errorf("%s: range %q", e.Name, text)
		}
		if line := 1 + strings.Count(string(src[:e.StartByte]), "\n"); line != e.Line {
			t.Errorf("%s: line %d, want %d", e.Name, e.Line, line)
		}
		if e.Checksum != (e.Source == "registry") {
			t.Errorf("%s: checksum %v", e.Name, e.Checksum)
		}
		for _, m := range []deps.CargoMark{e.Dev, e.Build, e.Optional} {
			if m != (deps.CargoMark{Value: "unknown", Reason: "not-in-lockfile"}) {
				t.Errorf("%s: mark %v", e.Name, m)
			}
		}
		if e.UnusedPatch {
			unused++
			if e.Name != "itoa" {
				t.Errorf("unused patch %s", e.Name)
			}
		}
	}
	if unused != 1 || len(got.Entries) != 6 {
		t.Errorf("%d entries, %d unused", len(got.Entries), unused)
	}
	v3 := deps.ReadCargoLockfile([]byte(strings.Replace(string(src), "version = 4", "version = 3", 1)))
	if v3.LockfileVersion != 3 || !reflect.DeepEqual(v3.Entries, got.Entries) {
		t.Errorf("version 3: %+v", v3)
	}
}

func TestReadCargoLockUnknowns(t *testing.T) {
	got := deps.ReadCargoLockfile([]byte("version = 4\n[[package]]\nname = \"a b\"\nsource = \"other+x\"\n# tail\n" +
		"[[package]]\nname = \"c\"\nversion = \"one\"\nsource = \"git+https://example.test/c\"\n" +
		"[[package]]\nname = \"d\"\nversion = \"1.0.0+meta\"\nsource = \"sparse+https://example.test/\"\nchecksum = \"\"\n"))
	if got.Refused != "" || len(got.Entries) != 3 {
		t.Fatalf("%+v", got)
	}
	a, c, d := got.Entries[0], got.Entries[1], got.Entries[2]
	if a.Name != "" || a.NameUnknown != "not-a-package-name" || a.VersionUnknown != "not-written" || a.SourceUnknown != "unrecognized" {
		t.Errorf("a: %+v", a)
	}
	if c.VersionUnknown != "not-a-version" || c.SourceUnknown != "unrecognized" || c.Source != "" {
		t.Errorf("c: %+v", c)
	}
	if d.Version != "1.0.0+meta" || d.Source != "registry" || d.Checksum {
		t.Errorf("d: %+v", d)
	}
}

func TestReadCargoLockRefuses(t *testing.T) {
	const entry = "[[package]]\nname = \"a\"\nversion = \"1.0.0\"\n"
	for want, src := range map[string]string{
		"too-large":           strings.Repeat("#", deps.MaxLockfileBytes+1),
		"syntax-error":        "version = 4\n" + entry + "name = \"b\"\n",
		"unsupported-version": "version = 5\n" + entry,
		"no-packages":         "version = 4\n",
		"bad-entry":           "version = 4\npackage = [{name = \"a\"}]\n",
	} {
		got := deps.ReadCargoLockfile([]byte(src))
		if got.Refused != want || got.Entries != nil {
			t.Errorf("%s: %+v", want, got)
		}
	}
	// Versions 1 and 2 write no version key.
	if got := deps.ReadCargoLockfile([]byte(entry)); got.Refused != "unsupported-version" {
		t.Errorf("no version: %+v", got)
	}
}

// Cargo 1.100.1 accepted or refused each spelling in an offline, dependency-free
// package. The lockfile reader must keep the exact spelling, including combining marks.
func TestCargoLockPackageSpellings(t *testing.T) {
	for _, tc := range []struct {
		valid bool
		names []string
	}{
		{true, []string{"café", "e\u0301", "_λ", "日本語-lib", "Διαδρομή", "a२", "ǅeský", "über",
			"Δ\u200d", "Ⅲ", "__", "_", "a-", "r\u0301", "a·b", "คำ"}},
		{false, []string{"δ‐name", "naïve.pkg", "a/b", "🙂", "²", "3d", "0", "-a", "q:",
			"Δ\u202e", "\u0301a", "a b", "a©", "example.io"}},
	} {
		for _, name := range tc.names {
			lock := deps.ReadCargoLockfile([]byte("version = 4\n[[package]]\nname = '" + name + "'\nversion = '1.0.0'\n"))
			if lock.Refused != "" || len(lock.Entries) != 1 {
				t.Fatalf("%q: %+v", name, lock)
			}
			e := lock.Entries[0]
			if tc.valid && (e.Name != name || e.NameUnknown != "") {
				t.Errorf("%q was not preserved: %q %q", name, e.Name, e.NameUnknown)
			}
			if !tc.valid && (e.Name != "" || e.NameUnknown != "not-a-package-name") {
				t.Errorf("%q was not refused: %q %q", name, e.Name, e.NameUnknown)
			}
		}
	}
}

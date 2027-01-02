package view_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// nativeLicence is what `cargo metadata` or `npm query` printed for one package.
type nativeLicence struct {
	License     any  `json:"license"`
	Licenses    bool `json:"licenses"`
	LicenseFile bool `json:"license_file"`
}

type licenceSubject struct {
	Ecosystem, Name, Commit string
	Trees                   []struct {
		Root      string
		Manifests map[string]nativeLicence
	}
	Single map[string]nativeLicence
	Locks  map[string]map[string]nativeLicence
}

type licenceCounts struct {
	projects                            map[string]map[string]bool
	manifests, differ                   map[string]int
	inherited, entries, listed, unknown int
	expressions                         map[string]bool
	states                              map[string]int // By ecosystem, manifest or lockfile, and state.
}

func nativeCargoSlash(text string) bool {
	ids := strings.Fields(view.ListedLicenceIDs)
	for _, part := range strings.Split(text, "/") {
		if !slices.ContainsFunc(ids, func(id string) bool { return strings.EqualFold(id, strings.TrimSpace(part)) }) {
			return false
		}
	}
	return true
}

// agree says whether an answer is what the native field states: a listed expression equals it, and every other class
// is one the written field can have.
func (c *licenceCounts) agree(ecosystem string, native nativeLicence, expression, state string) bool {
	text, isText := native.License.(string)
	// Header parsing trims comment closers. A trailing slash in a
	// manifest is an empty component and must survive this check.
	if ecosystem == "cargo" && strings.Contains(text, "/") {
		want := view.LicenceCustom
		if nativeCargoSlash(text) {
			want = view.LicenceLegacyForm
		}
		return expression == "" && state == want
	}
	upper := strings.ToUpper(strings.TrimSpace(text))
	switch state {
	case view.LicenceUnknown:
		// Not an answer, so it must not hide a written field.
		return native.License == nil && !native.Licenses && !native.LicenseFile
	case view.LicenceListed:
		c.listed++
		c.expressions[expression] = true
		return isText && expression != "" && view.ReadLicenceValue(text) == expression
	case view.LicenceCustom:
		return expression == "" && native.License != nil && (!isText || view.ReadLicenceValue(text) == "")
	case view.LicenceByFile:
		return ecosystem == "cargo" && native.License == nil && native.LicenseFile || strings.HasPrefix(upper, "SEE LICENSE IN")
	case view.LicenceLegacyForm:
		if ecosystem == "cargo" {
			return false
		}
		return upper == "UNLICENSED" || !isText && (native.License != nil || native.Licenses)
	case view.LicenceNoneWritten:
		return native.License == nil && !native.Licenses && !native.LicenseFile
	}
	return false
}

func (c *licenceCounts) check(t *testing.T, ecosystem, where string, native nativeLicence, expression, state, reason string) {
	t.Helper()
	c.manifests[ecosystem]++
	c.states[ecosystem+" manifest "+state]++
	if state == view.LicenceUnknown {
		c.unknown++
	}
	if c.agree(ecosystem, native, expression, state) {
		return
	}
	if c.differ[where]++; len(c.differ) <= 20 {
		t.Errorf("%s: read %q %q %q", where, state, expression, reason)
	}
}

func gradeLicences(t *testing.T, record string) licenceCounts {
	t.Helper()
	raw, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	var graded struct{ Subjects []licenceSubject }
	if err := json.Unmarshal(raw, &graded); err != nil || len(graded.Subjects) == 0 {
		t.Fatalf("record: %v", err)
	}
	c := licenceCounts{
		projects: map[string]map[string]bool{}, manifests: map[string]int{}, differ: map[string]int{},
		expressions: map[string]bool{}, states: map[string]int{},
	}
	at := func(path string) string {
		if filepath.IsAbs(path) {
			return path
		}
		return filepath.Join(filepath.Dir(record), path)
	}
	read := func(fsys fs.FS) map[string]*view.ManifestLicence {
		got := view.ReadLicences(context.Background(), fsys, view.TreeOptions{
			MaxEntries: 1 << 20, MaxFiles: 1 << 20, MaxBytes: 4 << 30, Timeout: 10 * time.Minute,
		})
		out := map[string]*view.ManifestLicence{}
		for _, f := range got.Files {
			out[f.Path] = f.Manifest
		}
		return out
	}
	for _, s := range graded.Subjects {
		if c.projects[s.Ecosystem] == nil {
			c.projects[s.Ecosystem] = map[string]bool{}
		}
		c.projects[s.Ecosystem][s.Name] = true
		one := func(where string, got *view.ManifestLicence, native nativeLicence) {
			if got == nil {
				got = &view.ManifestLicence{State: "not-listed"}
			}
			if got.FromPath != "" {
				c.inherited++
			}
			c.check(t, s.Ecosystem, s.Name+" "+where, native, got.Expression, got.State, got.Reason)
		}
		for _, tree := range s.Trees {
			got := read(os.DirFS(at(tree.Root)))
			for _, path := range slices.Sorted(maps.Keys(tree.Manifests)) {
				one(path, got[path], tree.Manifests[path])
			}
		}
		for _, path := range slices.Sorted(maps.Keys(s.Single)) {
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			name := filepath.Base(path)
			one(filepath.Base(filepath.Dir(path)), read(fstest.MapFS{name: {Data: src}})[name], s.Single[path])
		}
		for _, lock := range slices.Sorted(maps.Keys(s.Locks)) {
			src, err := os.ReadFile(filepath.Join(at(s.Trees[0].Root), lock))
			if err != nil {
				t.Fatal(err)
			}
			got := deps.ReadLockfile(src)
			native := s.Locks[lock]
			if got.Refused != "" {
				t.Logf("%s %s: refused %s, %d native entries not graded", s.Name, lock, got.Refused, len(native))
				continue
			}
			if len(got.Entries) != len(native) {
				t.Errorf("%s %s: %d entries, native %d", s.Name, lock, len(got.Entries), len(native))
			}
			for _, e := range got.Entries {
				field, ok := native[e.Path]
				if !ok {
					t.Errorf("%s %s: %q has no native entry", s.Name, lock, e.Path)
					continue
				}
				c.entries++
				c.states[s.Ecosystem+" lockfile "+e.LicenceState]++
				if !c.agree(s.Ecosystem, field, e.Licence, e.LicenceState) {
					if c.differ[lock+e.Path]++; len(c.differ) <= 20 {
						t.Errorf("%s %s: %q read %q %q", s.Name, lock, e.Path, e.LicenceState, e.Licence)
					}
				}
			}
		}
	}
	if len(c.differ) != 0 {
		t.Errorf("%d answers differ", len(c.differ))
	}
	return c
}

// TestManifestLicencesAgreeWithNativeTools compares the readers with what `cargo metadata` and `npm query` recorded on
// hand-written fixtures. With FATHOM_LP2_56E_CORPUS set to the record that record.py wrote, it also grades the pinned
// projects against the bar of the reading.
func TestManifestLicencesAgreeWithNativeTools(t *testing.T) {
	fixtures := gradeLicences(t, "testdata/manifest-licences/native.json")
	if fixtures.manifests["cargo"] != 9 || fixtures.manifests["npm"] != 8 || fixtures.entries != 5 || fixtures.inherited != 4 {
		t.Errorf("fixtures: manifests %v, entries %d, inherited %d", fixtures.manifests, fixtures.entries, fixtures.inherited)
	}

	t.Run("corpus", func(t *testing.T) {
		record := os.Getenv("FATHOM_LP2_56E_CORPUS")
		if record == "" {
			t.Skip("FATHOM_LP2_56E_CORPUS not set")
		}
		c := gradeLicences(t, record)
		t.Logf("projects npm %d cargo %d, manifests %v, inherited %d, lockfile entries %d, listed %d, distinct %d, unknown %d",
			len(c.projects["npm"]), len(c.projects["cargo"]), c.manifests, c.inherited, c.entries, c.listed,
			len(c.expressions), c.unknown)
		t.Log(c.states)
		if len(c.projects["npm"]) < 5 || len(c.projects["cargo"]) < 5 || c.manifests["npm"] < 150 ||
			c.manifests["cargo"] < 150 || c.inherited < 30 || c.entries < 2000 || len(c.expressions) < 10 {
			t.Error("the population is below the bar")
		}
	})
}

func TestNativeCargoLegacyAgreement(t *testing.T) {
	var c licenceCounts
	for text, want := range map[string]string{
		"MIT/Apache-2.0": view.LicenceLegacyForm, "mit / ISC": view.LicenceLegacyForm,
		"MIT/unknown-name": view.LicenceCustom, "MIT//ISC": view.LicenceCustom,
		"MIT OR ISC/Apache-2.0": view.LicenceCustom, "MIT/": view.LicenceCustom,
	} {
		for _, state := range []string{view.LicenceLegacyForm, view.LicenceCustom, view.LicenceListed} {
			if c.agree("cargo", nativeLicence{License: text}, "", state) != (want == state) {
				t.Errorf("%q with %s, want only %s", text, state, want)
			}
		}
	}
}

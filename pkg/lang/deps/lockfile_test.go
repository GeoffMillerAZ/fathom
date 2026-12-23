package deps_test

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func readFixtureLock(t *testing.T) ([]byte, deps.Lockfile) {
	t.Helper()
	src, err := os.ReadFile("testdata/lockfile/project/package-lock.json")
	if err != nil {
		t.Fatal(err)
	}
	got := deps.ReadLockfile(src)
	if got.Refused != "" || got.LockfileVersion != 3 {
		t.Fatalf("refused %q version %d", got.Refused, got.LockfileVersion)
	}
	return src, got
}

// npm-query.json is `npm query '*' --package-lock-only --offline` over testdata/lockfile/project, cut to the fields
// compared. npm reports a link at its target, so links are folded into their targets. The optional and peer sets
// are npm's `.optional` and `.peer` selectors on the same project.
func TestNpmLockfileAgreesWithNpmQuery(t *testing.T) {
	_, got := readFixtureLock(t)
	data, err := os.ReadFile("testdata/lockfile/npm-query.json")
	if err != nil {
		t.Fatal(err)
	}
	type node struct {
		Location string `json:"location"`
		Name     string `json:"name"`
		Version  string `json:"version"`
		Dev      bool   `json:"dev"`
		InBundle bool   `json:"inBundle"`
	}
	var want []node
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	var mine []node
	var links, optional, peer []string
	listed := map[string]bool{}
	for _, e := range got.Entries {
		if e.Link {
			links = append(links, e.Path)
			continue
		}
		listed[e.Path] = true
		mine = append(mine, node{e.Path, e.Name, e.Version, e.Dev, e.Bundled})
		if e.Optional {
			optional = append(optional, e.Path)
		}
		if e.Peer {
			peer = append(peer, e.Path)
		}
	}
	if !reflect.DeepEqual(mine, want) {
		t.Errorf("entries\n got %v\nwant %v", mine, want)
	}
	if !reflect.DeepEqual(optional, []string{"node_modules/maybe"}) || !reflect.DeepEqual(peer, []string{"node_modules/host"}) {
		t.Errorf("optional %v peer %v", optional, peer)
	}
	if len(links) != 3 {
		t.Errorf("links %v", links)
	}
}

func TestReadLockfileEntries(t *testing.T) {
	src, got := readFixtureLock(t)
	var lock struct{ Packages map[string]any }
	if err := json.Unmarshal(src, &lock); err != nil {
		t.Fatal(err)
	}
	if len(got.Entries) != len(lock.Packages) {
		t.Fatalf("%d entries, want %d", len(got.Entries), len(lock.Packages))
	}
	by := map[string]deps.LockEntry{}
	for i, e := range got.Entries {
		by[e.Path] = e
		if i > 0 && got.Entries[i-1].Path >= e.Path {
			t.Errorf("unsorted at %q", e.Path)
		}
		var object any
		if err := json.Unmarshal(src[e.StartByte:e.EndByte], &object); err != nil || !reflect.DeepEqual(object, lock.Packages[e.Path]) {
			t.Errorf("%q: range is not its object: %v", e.Path, err)
		}
		if line := 1 + bytes.Count(src[:e.StartByte], []byte("\n")); line != e.Line {
			t.Errorf("%q: line %d, want %d", e.Path, e.Line, line)
		}
	}
	for path, want := range map[string]string{
		"": "local", "packages/app": "local", "node_modules/@fixture/app": "local", "node_modules/from-dir": "local",
		"node_modules/tool": "registry", "node_modules/from-git": "git", "node_modules/from-archive": "archive",
		"node_modules/bundler/node_modules/inner": "",
	} {
		if by[path].Source != want {
			t.Errorf("%q: source %q, want %q", path, by[path].Source, want)
		}
	}
	if e := by["node_modules/bundler/node_modules/inner"]; e.SourceUnknown != "not-written" || e.Integrity || !e.Bundled {
		t.Errorf("bundled entry %+v", e)
	}
	if e := by["node_modules/renamed"]; e.Name != "actual" || e.InstallName != "renamed" || !e.Integrity {
		t.Errorf("renamed entry %+v", e)
	}
	if e := by["node_modules/@fixture/lib"]; e.Name != "@fixture/lib" || e.Version != "0.2.0" || e.InstallName != "" || !e.Link {
		t.Errorf("link entry %+v", e)
	}
	out, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"example.test", "sha512", "^1.0.0"} {
		if strings.Contains(string(out), value) {
			t.Errorf("output holds %q", value)
		}
	}
	if again, _ := json.Marshal(deps.ReadLockfile(src)); !bytes.Equal(out, again) {
		t.Error("not byte-equal on rerun")
	}
}

func TestReadLockfileUnknowns(t *testing.T) {
	got := deps.ReadLockfile([]byte(`{"lockfileVersion":3,"packages":{` +
		`"node_modules/a":{"version":"not a version","resolved":"weird:thing"},` +
		`"node_modules/b":{"link":true,"resolved":"gone"},` +
		`"node_modules/c":{"name":"two words"}}}`))
	want := []deps.LockEntry{
		{Path: "node_modules/a", Name: "a", VersionUnknown: "not-a-version", SourceUnknown: "unrecognized", LicenceState: "none-written"},
		{Path: "node_modules/b", NameUnknown: "link-target-not-listed", VersionUnknown: "link-target-not-listed", InstallName: "b", Link: true, Source: "local", LicenceState: "unknown", LicenceUnknown: "link-target-not-listed"},
		{Path: "node_modules/c", NameUnknown: "not-a-package-name", InstallName: "c", VersionUnknown: "not-written", SourceUnknown: "not-written", LicenceState: "none-written"},
	}
	for i := range got.Entries {
		got.Entries[i].StartByte, got.Entries[i].EndByte, got.Entries[i].Line = 0, 0, 0
	}
	if !reflect.DeepEqual(got.Entries, want) {
		t.Errorf("got %+v", got.Entries)
	}
}

func TestReadLockfileRefuses(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{`{"lockfileVersion":1,"dependencies":{"a":{"version":"1.0.0"}}}`, deps.LockVersion1},
		{`{"dependencies":{}}`, deps.LockVersion1},
		{`{"lockfileVersion":4,"packages":{}}`, deps.LockUnsupportedVersion},
		{`{"lockfileVersion":"3","packages":{}}`, deps.LockUnsupportedVersion},
		{`{"lockfileVersion":3}`, deps.LockNoPackages},
		{`{"lockfileVersion":3,"packages":{"":{}},}`, deps.LockSyntaxError},
		{`{"lockfileVersion":3,"packages":{}} {}`, deps.LockSyntaxError},
		{`{"lockfileVersion":3,"packages":{"":{},"":{}}}`, deps.LockDuplicateKey},
		{`{"lockfileVersion":3,"packages":{},"packages":{}}`, deps.LockDuplicateKey},
		{`{"lockfileVersion":3,"packages":{"":1}}`, deps.LockBadEntry},
		{`{"lockfileVersion":3,"packages":[]}`, deps.LockBadEntry},
		{`[]`, deps.LockBadEntry},
		{strings.Repeat(" ", deps.MaxLockfileBytes+1), deps.LockTooLarge},
	} {
		got := deps.ReadLockfile([]byte(c.src))
		if got.Refused != c.want || got.Entries != nil {
			t.Errorf("%.60s: refused %q entries %v, want %q", c.src, got.Refused, got.Entries, c.want)
		}
	}
}

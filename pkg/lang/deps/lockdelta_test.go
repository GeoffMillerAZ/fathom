package deps

import (
	"encoding/json"
	"strings"
	"testing"
)

// npmLock writes a version 3 lockfile from install paths and entry objects.
func npmLock(entries ...string) []byte {
	return []byte(`{"lockfileVersion":3,"packages":{"":{"name":"root","version":"1.0.0"}` +
		strings.Join(append([]string{""}, entries...), ",") + `}}`)
}

func npmEntry(at, version, extra string) string {
	return `"` + at + `":{"version":"` + version + `","resolved":"https://r.invalid/x/-/x.tgz","integrity":"sha512-x"` + extra + `}`
}

func deltaText(t *testing.T, d LockfileDelta) string {
	t.Helper()
	out, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestDiffLockfiles(t *testing.T) {
	const head = `{"path":"package-lock.json","format":"npm",`
	const empty = `"added":[],"removed":[],"changed":[],"source_changed":[],"integrity_removed":[],`
	git := `"node_modules/a":{"version":"1.0.0","resolved":"git+ssh://git@h.invalid/a#1"}`
	for _, tc := range []struct {
		name     string
		old, new []byte
		want     string
	}{
		{
			"one old and one new version is a change",
			npmLock(npmEntry("node_modules/a", "1.0.0", "")), npmLock(npmEntry("node_modules/a", "2.0.0", "")),
			head + `"added":[],"removed":[],"changed":[{"name":"a","from":"1.0.0","to":"2.0.0"}],"source_changed":[],"integrity_removed":[],"moved":0}`,
		},
		{
			"any other mix lists each side",
			npmLock(npmEntry("node_modules/a", "1.0.0", ""), npmEntry("node_modules/b/node_modules/a", "2.0.0", "")),
			npmLock(npmEntry("node_modules/a", "3.0.0", "")),
			head + `"added":[{"name":"a","version":"3.0.0"}],"removed":[{"name":"a","version":"1.0.0"},{"name":"a","version":"2.0.0"}],"changed":[],"source_changed":[],"integrity_removed":[],"moved":0}`,
		},
		{
			"a second copy is added",
			npmLock(npmEntry("node_modules/a", "1.0.0", "")),
			npmLock(npmEntry("node_modules/a", "1.0.0", ""), npmEntry("node_modules/b/node_modules/a", "1.0.0", "")),
			head + `"added":[{"name":"a","version":"1.0.0"}],"removed":[],"changed":[],"source_changed":[],"integrity_removed":[],"moved":0}`,
		},
		{
			"a move is counted and is no change",
			npmLock(npmEntry("node_modules/b/node_modules/a", "1.0.0", "")), npmLock(npmEntry("node_modules/a", "1.0.0", "")),
			head + empty + `"moved":1}`,
		},
		{
			"an alias is named by its package",
			npmLock(npmEntry("node_modules/x", "1.0.0", `,"name":"a"`)), npmLock(npmEntry("node_modules/x", "1.0.0", `,"name":"b"`)),
			head + `"added":[{"name":"b","version":"1.0.0"}],"removed":[{"name":"a","version":"1.0.0"}],"changed":[],"source_changed":[],"integrity_removed":[],"moved":0}`,
		},
		{
			"a workspace member is bumped and its link is no package",
			npmLock(`"m":{"name":"m","version":"1.0.0"}`, `"node_modules/m":{"resolved":"m","link":true}`),
			npmLock(`"m":{"name":"m","version":"1.1.0"}`, `"node_modules/m":{"resolved":"m","link":true}`),
			head + `"added":[],"removed":[],"changed":[{"name":"m","from":"1.0.0","to":"1.1.0"}],"source_changed":[],"integrity_removed":[],"moved":0}`,
		},
		{
			"integrity goes away and the version stays",
			npmLock(npmEntry("node_modules/a", "1.0.0", "")),
			npmLock(`"node_modules/a":{"version":"1.0.0","resolved":"https://r.invalid/x/-/x.tgz"}`),
			head + `"added":[],"removed":[],"changed":[],"source_changed":[],"integrity_removed":[{"name":"a","version":"1.0.0"}],"moved":0}`,
		},
		{
			"the source class changes",
			npmLock(npmEntry("node_modules/a", "1.0.0", "")), npmLock(git),
			head + `"added":[],"removed":[],"changed":[],"source_changed":[{"name":"a","version":"1.0.0","from":"registry","to":"git"}],"integrity_removed":[{"name":"a","version":"1.0.0"}],"moved":0}`,
		},
		{
			"an entry that keeps its path is compared when the versions do not pair",
			npmLock(npmEntry("node_modules/a", "2.0.0", ""), npmEntry("node_modules/b/node_modules/a", "1.0.0", "")),
			npmLock(`"node_modules/a":{"version":"3.0.0","resolved":"git+ssh://git@h.invalid/a#1"}`),
			head + `"added":[{"name":"a","version":"3.0.0"}],"removed":[{"name":"a","version":"1.0.0"},{"name":"a","version":"2.0.0"}],"changed":[],` +
				`"source_changed":[{"name":"a","version":"3.0.0","from":"registry","to":"git"}],"integrity_removed":[{"name":"a","version":"3.0.0"}],"moved":0}`,
		},
		{
			"an entry that keeps its path is compared when its new version moved from another path",
			npmLock(npmEntry("node_modules/a", "1.0.0", ""), `"node_modules/b/node_modules/a":{"version":"2.0.0","resolved":"https://r.invalid/x/-/x.tgz","integrity":"y"}`),
			npmLock(`"node_modules/a":{"version":"2.0.0","resolved":"git+ssh://git@h.invalid/a#1"}`),
			head + `"added":[],"removed":[{"name":"a","version":"1.0.0"}],"changed":[],` +
				`"source_changed":[{"name":"a","version":"2.0.0","from":"registry","to":"git"}],"integrity_removed":[{"name":"a","version":"2.0.0"}],"moved":1}`,
		},
		{
			"a new file",
			nil, npmLock(),
			head + `"file":"new","added":[{"name":"root","version":"1.0.0"}],"removed":[],"changed":[],"source_changed":[],"integrity_removed":[],"moved":0}`,
		},
		{
			"a gone file",
			npmLock(), nil,
			head + `"file":"gone","added":[],"removed":[{"name":"root","version":"1.0.0"}],"changed":[],"source_changed":[],"integrity_removed":[],"moved":0}`,
		},
		{
			"a refused side has no rows",
			[]byte(`{"lockfileVersion":1}`), npmLock(),
			head + `"unknown":"version-1","unknown_side":"old"}`,
		},
		{
			"both sides refused",
			[]byte(`{`), []byte{},
			head + `"unknown":"syntax-error","unknown_side":"both"}`,
		},
		{
			"a new file that is refused",
			nil, []byte(`{`),
			head + `"file":"new","unknown":"syntax-error","unknown_side":"new"}`,
		},
		{
			"a version that is not one is named by position and never printed",
			npmLock(), npmLock("\n" + npmEntry("node_modules/a", "SECRET", "")),
			head + empty + `"uncompared":[{"side":"new","line":2,"reason":"not-a-version"}],"moved":0}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := deltaText(t, DiffLockfiles("package-lock.json", tc.old, tc.new))
			if got != tc.want {
				t.Errorf("\n got %s\nwant %s", got, tc.want)
			}
		})
	}
}

func TestDiffLockfilesMissingVersionDoesNotInventChange(t *testing.T) {
	known := npmLock(npmEntry("node_modules/a", "1.0.0", ""))
	missing := npmLock(`"node_modules/a":{}`)
	for _, sides := range [][2][]byte{{known, missing}, {missing, known}} {
		got := DiffLockfiles("package-lock.json", sides[0], sides[1])
		if len(got.Added)+len(got.Removed)+len(got.Changed) != 0 || len(got.Uncompared) != 1 {
			t.Errorf("missing version invented a change: %+v", got)
		}
	}
}

func TestDiffLockfilesCargo(t *testing.T) {
	lock := func(packages ...string) []byte {
		return []byte("version = 4\n\n[[package]]\nname = \"root\"\nversion = \"0.1.0\"\n" + strings.Join(packages, ""))
	}
	pkg := func(version, source, checksum string) string {
		out := "\n[[package]]\nname = \"a\"\nversion = \"" + version + "\"\nsource = \"" + source + "\"\n"
		if checksum != "" {
			out += "checksum = \"" + checksum + "\"\n"
		}
		return out
	}
	const registry, git = "registry+https://r.invalid/i", "git+https://h.invalid/a#1"
	got := deltaText(t, DiffLockfiles("sub/Cargo.lock", lock(pkg("1.0.0", registry, "x")), lock(pkg("1.1.0", git, ""))))
	want := `{"path":"sub/Cargo.lock","format":"cargo","added":[],"removed":[],"changed":[{"name":"a","from":"1.0.0","to":"1.1.0"}],` +
		`"source_changed":[{"name":"a","version":"1.1.0","from":"registry","to":"git"}],"integrity_removed":[{"name":"a","version":"1.1.0"}],"moved":0}`
	if got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
	// Two copies of one name and version differ only by source. Order in the file does not matter.
	old := lock(pkg("1.0.0", registry, "x"), pkg("1.0.0", git, ""))
	got = deltaText(t, DiffLockfiles("Cargo.lock", old, lock(pkg("1.0.0", git, ""), pkg("1.0.0", registry, "x"))))
	if want = `{"path":"Cargo.lock","format":"cargo","added":[],"removed":[],"changed":[],"source_changed":[],"integrity_removed":[],"moved":0}`; got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
}

func TestDiffLockfilesFormat(t *testing.T) {
	for name, want := range map[string]string{
		"Cargo.lock": "cargo", "a/package-lock.json": "npm", "npm-shrinkwrap.json": "npm",
		"cargo.lock": "", "a/.package-lock.json": "", "yarn.lock": "",
	} {
		if got := LockfileFormat(name); got != want {
			t.Errorf("LockfileFormat(%q) = %q, want %q", name, got, want)
		}
	}
}

// An unwritten version cannot prove a version change. A file that appears
// or disappears does establish which named packages it added or removed.
func TestDiffLockfilesUnversionedPackageInNewOrGoneFile(t *testing.T) {
	for _, tc := range []struct {
		path, text string
	}{
		{"package-lock.json", `{"lockfileVersion":3,"packages":{"":{"name":"dashboard"}}}`},
		{"Cargo.lock", "version = 4\n[[package]]\nname = 'dashboard'\n"},
	} {
		src := []byte(tc.text)
		newFile := DiffLockfiles(tc.path, nil, src)
		gone := DiffLockfiles(tc.path, src, nil)
		want := LockPackage{Name: "dashboard", VersionUnknown: "not-written"}
		for _, rows := range [][]LockPackage{newFile.Added, gone.Removed} {
			if len(rows) != 1 || rows[0] != want {
				t.Errorf("%s: got %+v, want %+v", tc.path, rows, want)
			}
		}
		for _, d := range []LockfileDelta{newFile, gone} {
			if len(d.Changed) != 0 || len(d.Uncompared) != 0 || d.Unknown != "" {
				t.Errorf("unexpected uncertainty or version change: %+v", d)
			}
		}
	}
	// A written but invalid version is still a refusal, even on a new file.
	d := DiffLockfiles("package-lock.json", nil, npmLock(npmEntry("node_modules/a", "bad", "")))
	if len(d.Uncompared) != 1 || d.Uncompared[0].Reason != "not-a-version" || len(d.Added) != 1 || d.Added[0].Name != "root" {
		t.Errorf("bad version: %+v", d)
	}
}

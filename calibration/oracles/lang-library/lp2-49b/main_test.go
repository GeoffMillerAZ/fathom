package main

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestClassifyRejectsOtherNameAndVersion(t *testing.T) {
	for _, c := range []struct {
		url    string
		native []string
		want   string
	}{
		{"pkg:cargo/a@1.0.0", []string{"a@1.0.0"}, agree},
		{"pkg:cargo/a@1.0.0", []string{"a@1.0.1"}, disagree},
		{"pkg:cargo/a@1.0.0", []string{"b@1.0.0"}, disagree},
		{"pkg:cargo/a@1.0.0", []string{"a@1.0.0", "a@2.0.0"}, disagree},
		{"pkg:cargo/a@1.0.0", []string{}, disagree},
		{"pkg:cargo/a@1.0.0", nil, unread},
		{"pkg:golang/example.com/m@v1.0.0%2Bincompatible#p", []string{"example.com/m@v1.0.0+incompatible"}, agree},
		{"pkg:golang/example.com/M@v1.0.0", []string{"example.com/m@v1.0.0"}, disagree},
		{"pkg:npm/%40s/name@1.0.0#sub", []string{"@s/Name@1.0.0"}, agree},
	} {
		if got := classify(c.url, c.native); got != c.want {
			t.Errorf("classify(%q, %v) = %s, want %s", c.url, c.native, got, c.want)
		}
	}
}

func TestGradePackageIdentity(t *testing.T) {
	packed, err := os.Open("record.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer packed.Close()
	z, err := gzip.NewReader(packed)
	if err != nil {
		t.Fatal(err)
	}
	var rec record
	if err := json.NewDecoder(z).Decode(&rec); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("subjects.json")
	if err != nil {
		t.Fatal(err)
	}
	var subjects []subject
	if err := json.Unmarshal(data, &subjects); err != nil {
		t.Fatal(err)
	}
	// An ecosystem below the bar has no URL from the reader now, so the recorded
	// one stands for it. Every other URL is read again and graded as read.
	_, _, unmet := grade(rec)
	for i, r := range rec.Reads {
		if !slices.ContainsFunc(subjects, func(x subject) bool { return x.Name == r.Subject }) {
			t.Errorf("read of an unpinned subject %s", r.Subject)
		}
		eco, _, _ := strings.Cut(r.To, ":")
		url, withheld := deps.ReadPackageURL(r.To, r.Version)
		if slices.Contains(unmet, eco) {
			if url != "" || withheld != "ecosystem-unmeasured" {
				t.Errorf("%s %s: reader prints %q, %q for an unmeasured ecosystem", r.To, r.Version, url, withheld)
			}
			continue
		}
		if url != r.URL {
			t.Errorf("%s %s %s@%s: reader prints %q, record holds %q", r.Subject, r.File, r.To, r.Version, url, r.URL)
		}
		rec.Reads[i].URL = url
	}
	verdict, table, unmet := grade(rec)
	reading, err := os.ReadFile("../../../../docs/bench/readings/library-platform/lp2-49b-package-identity.md")
	if err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(string(reading), "\n")
	if want := "LP2-49b verdict: " + verdict; first != want {
		t.Errorf("reading starts %q, the record grades %q", first, want)
	}
	for _, eco := range unmet {
		if !strings.Contains(string(reading), "`"+eco+"` is `ecosystem-unmeasured`") {
			t.Errorf("reading does not name %s as unmeasured", eco)
		}
	}
	if !strings.Contains(string(reading), table) {
		t.Errorf("reading does not hold the graded tables:\n%s", table)
	}
	if verdict != "PASS" {
		t.Errorf("verdict %s\n%s", verdict, table)
	}
}

func nativeTree(t *testing.T, manifests ...string) *natives {
	t.Helper()
	n := &natives{root: t.TempDir(), loaded: map[string]*loaded{}}
	for _, name := range manifests {
		file := filepath.Join(n.root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return n
}

func TestNpmAnswerUsesNearestListedInstall(t *testing.T) {
	const child = "node_modules/parent/node_modules/child"
	n := nativeTree(t, "package-lock.json", "package.json", child+"/package.json")
	dir := func(name string) string { return filepath.Join(n.root, name) }
	owner := &npmNode{Path: dir(child)}
	parent := &npmNode{Path: dir("node_modules/parent"), Dependencies: map[string]*npmNode{
		"child":  owner,
		"dep":    {Path: dir("node_modules/parent/node_modules/dep"), Version: "2.0.0"},
		"@s/lib": {Path: dir("node_modules/parent/node_modules/@s/lib"), Name: "@s/lib", Version: "3.0.0"},
	}}
	root := &npmNode{Path: n.root, Dependencies: map[string]*npmNode{
		"parent":    parent,
		"dep":       {Path: dir("node_modules/dep"), Version: "1.0.0"},
		"shared":    {Path: dir("node_modules/shared"), Version: "4.0.0"},
		"unrelated": {Path: dir("node_modules/other/node_modules/unrelated"), Version: "9.0.0"},
	}}
	n.loaded["npm ."] = &loaded{npm: root}
	for _, tc := range []struct{ file, to, want string }{
		{"index.js", "npm:dep", "dep@1.0.0"},
		{child + "/lib/index.js", "npm:dep/sub", "dep@2.0.0"},
		{child + "/index.js", "npm:@s/lib/sub", "@s/lib@3.0.0"},
		{child + "/index.js", "npm:shared", "shared@4.0.0"},
		{child + "/index.js", "npm:unrelated", ""},
	} {
		s := site{File: tc.file, To: tc.to}
		n.answer(&s)
		if s.Native == nil || strings.Join(s.Native, ",") != tc.want || s.Reason != "" {
			t.Errorf("%s %s: got %v (%s), want %q", tc.file, tc.to, s.Native, s.Reason, tc.want)
		}
	}
	// A physical install missing from the listing can shadow the listed parent.
	if err := os.MkdirAll(dir(child+"/node_modules/dep"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := site{File: child + "/index.js", To: "npm:dep"}
	n.answer(&s)
	if s.Native != nil || s.Reason != "dependency-not-listed" {
		t.Errorf("unlisted shadow: %+v", s)
	}
}

func TestNpmAnswerUsesLinkedWorkspace(t *testing.T) {
	n := nativeTree(t, "package-lock.json", "package.json", "apps/a/package.json", "apps/b/package.json", "node_modules/.keep")
	alias := filepath.Join(n.root, "node_modules", "a")
	if err := os.Symlink("../apps/a", alias); err != nil {
		t.Skipf("workspace link unavailable: %v", err)
	}
	n.loaded["npm ."] = &loaded{npm: &npmNode{Path: n.root, Dependencies: map[string]*npmNode{
		"a": {Path: alias, Resolved: "file:../apps/a", Dependencies: map[string]*npmNode{
			"dep": {Version: "2.0.0"},
		}},
		"dep": {Version: "1.0.0"},
	}}}
	s := site{File: "apps/a/index.js", To: "npm:dep"}
	n.answer(&s)
	if !slices.Equal(s.Native, []string{"dep@2.0.0"}) {
		t.Errorf("linked workspace: %+v", s)
	}
	s = site{File: "apps/b/index.js", To: "npm:dep"}
	n.answer(&s)
	if s.Native != nil || s.Reason != "package-not-listed" {
		t.Errorf("unlisted workspace: %+v", s)
	}
}

func TestGoAnswerUsesImportingModule(t *testing.T) {
	n := nativeTree(t, "a/go.mod", "b/go.mod")
	for _, dir := range []string{"a", "b"} {
		version := "v1.0.0"
		if dir == "b" {
			version = "v1.2.0"
		}
		var dep goPackage
		if err := json.Unmarshal([]byte(`{"Module":{"Path":"example.org/lib","Version":"`+version+`"}}`), &dep); err != nil {
			t.Fatal(err)
		}
		n.loaded["go "+dir] = &loaded{goList: []goListing{{
			byPath: map[string]goPackage{"example.org/lib/pkg": dep},
			byDir:  map[string][]goPackage{filepath.Join(n.root, dir): {{GoFiles: []string{"app.go"}, Imports: []string{"example.org/lib/pkg"}}}},
		}}}
		s := site{File: dir + "/app.go", To: "go:example.org/lib+example.org/lib/pkg"}
		n.answer(&s)
		if !slices.Equal(s.Native, []string{"example.org/lib@" + version}) {
			t.Errorf("%s: got %+v", dir, s)
		}
	}
}

func TestCargoAnswerUsesImportingCrate(t *testing.T) {
	n := nativeTree(t, "a/Cargo.toml", "b/Cargo.toml")
	var meta cargoMeta
	if err := json.Unmarshal([]byte(`{
		"packages":[{"id":"a"},{"id":"b"},
			{"id":"one","name":"lib","version":"1.0.0"},{"id":"two","name":"lib","version":"2.0.0"}],
		"resolve":{"nodes":[{"id":"a","deps":[{"pkg":"one"}]},{"id":"b","deps":[{"pkg":"two"}]}]}
	}`), &meta); err != nil {
		t.Fatal(err)
	}
	for i, dir := range []string{"a", "b"} {
		meta.Packages[i].ManifestPath = filepath.Join(n.root, dir, "Cargo.toml")
		n.loaded["cargo "+dir] = &loaded{meta: meta}
	}
	for _, tc := range []struct{ dir, want string }{{"a", "lib@1.0.0"}, {"b", "lib@2.0.0"}} {
		s := site{File: tc.dir + "/src/main.rs", To: "cargo:lib", URL: "pkg:cargo/lib@1.0.0"}
		n.answer(&s)
		if !slices.Equal(s.Native, []string{tc.want}) {
			t.Errorf("%s: got %+v", tc.dir, s)
		}
	}
}

// TestReplayNpmPackageIdentity reruns the npm cohort without replacing
// the original cross-ecosystem record. npm writes only to disposable copies.
func TestReplayNpmPackageIdentity(t *testing.T) {
	roots, reader := os.Getenv("FATHOM_LP249B_NPM_SUBJECTS"), os.Getenv("FATHOM_LP249B_READER")
	if roots == "" || reader == "" {
		t.Skip("set FATHOM_LP249B_NPM_SUBJECTS and FATHOM_LP249B_READER for the native replay")
	}
	version, err := output("", nil, "npm", "--version")
	if err != nil || strings.TrimSpace(string(version)) != "11.19.0" {
		t.Fatalf("need npm 11.19.0, got %q: %v", version, err)
	}
	body, err := os.ReadFile("subjects.json")
	if err != nil {
		t.Fatal(err)
	}
	var pins []subject
	if err := json.Unmarshal(body, &pins); err != nil {
		t.Fatal(err)
	}
	cohort := []string{"axios", "cli", "hugo", "nest", "pdfjs", "prometheus", "stylelint"}
	var answers []site
	var rec record
	for _, name := range cohort {
		at := slices.IndexFunc(pins, func(p subject) bool { return p.Name == name })
		dir := filepath.Join(roots, name)
		head, err := output(dir, nil, "git", "rev-parse", "HEAD")
		if err != nil || at < 0 || strings.TrimSpace(string(head)) != pins[at].Revision {
			t.Fatalf("%s: wrong or missing pin: %q %v", name, head, err)
		}
		if dirty, err := output(dir, nil, "git", "status", "--porcelain", "--ignored"); err != nil || len(dirty) != 0 {
			t.Fatalf("%s: checkout not clean: %v", name, err)
		}
		sites, shares, err := readSubject(reader, dir, name)
		if err != nil {
			t.Fatal(err)
		}
		for _, share := range shares {
			if share.To == "npm" {
				rec.Shares = append(rec.Shares, share)
			}
		}
		dest := filepath.Join(t.TempDir(), name)
		if _, err := output("", nil, "cp", "-R", dir, dest); err != nil {
			t.Fatal(err)
		}
		dest, err = filepath.EvalSymlinks(dest)
		if err != nil {
			t.Fatal(err)
		}
		n := natives{root: dest, loaded: map[string]*loaded{}}
		counts := map[string]int{}
		for _, s := range sites {
			if !strings.HasPrefix(s.To, "npm:") {
				continue
			}
			n.answer(&s)
			result := classify(s.URL, s.Native)
			if result == disagree {
				t.Errorf("%s %s:%d: %s, npm %v", name, s.File, s.Line, s.URL, s.Native)
			}
			if result == unread {
				counts["unread/"+s.Reason]++
			} else {
				counts[result]++
			}
			answers = append(answers, s)
		}
		t.Logf("%s: %v", name, counts)
	}
	rec.add(answers)
	_, table, unmet := grade(rec)
	for _, line := range strings.Split(table, "\n") {
		if strings.HasPrefix(line, "| npm |") {
			t.Log(line)
		}
	}
	if slices.Contains(unmet, "npm") {
		t.Error("npm did not meet LP2-49b")
	}
}

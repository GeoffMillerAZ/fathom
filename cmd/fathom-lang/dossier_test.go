package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

type dossierTestDoc struct {
	Provenance provenance `json:"provenance"`
	Sections   []struct {
		Name    string `json:"name"`
		Unknown string `json:"unknown"`
		Read    []string
		Skipped []struct{ Path, Reason string }
		NA      []string        `json:"not_applicable"`
		Report  json.RawMessage `json:"report"`
	} `json:"sections"`
}

func dossierTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{
		"a.go": "package a\n\nimport \"fmt\"\n\nvar _ = fmt.Sprint\n", "Dockerfile": "FROM alpine:3.20\n",
		"bin.dat": "\x00\x01\x02", "notes.xyz": "x\n", "sub/b.py": "import os\n",
	} {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("a.go", filepath.Join(root, "link.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "module"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func dossierOf(t *testing.T, root string) (dossierTestDoc, string) {
	t.Helper()
	out, errw, _ := runCmd(t, "dossier", "-root", root)
	var doc dossierTestDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("%v: %s %s", err, out, errw)
	}
	return doc, out
}

func TestDossierSectionsAreTheVerbsOutput(t *testing.T) {
	root := dossierTree(t)
	doc, out := dossierOf(t, root)
	if err := validator(t, "dossier")([]byte(out)); err != nil {
		t.Error(err)
	}
	all := []string{"Dockerfile", "a.go", "bin.dat", "link.go", "module", "notes.xyz", "sub/b.py"}
	names := []string{}
	for _, s := range doc.Sections {
		names = append(names, s.Name)
		got := append(slices.Clone(s.Read), s.NA...)
		for _, skip := range s.Skipped {
			got = append(got, skip.Path)
		}
		slices.Sort(got)
		if !slices.Equal(got, all) || s.Unknown != "" {
			t.Errorf("%s counts %v, unknown %q", s.Name, got, s.Unknown)
		}
		if s.Name == "components" { // no verb of its own
			continue
		}
		args := []string{s.Name, "-root", root}
		if s.Name == "check" {
			args = append(args, "--", "Dockerfile", "a.go", "bin.dat", "notes.xyz", "sub/b.py")
		}
		own, _, _ := runCmd(t, args...)
		if own != string(s.Report)+"\n" {
			t.Errorf("%s section differs from its verb:\n%s\n%s", s.Name, s.Report, own)
		}
	}
	if want := []string{"facts", "sbom", "inventory", "check", "cycles", "components"}; !slices.Equal(names, want) {
		t.Errorf("sections %v", names)
	}
	if bytes.Contains([]byte(out), []byte(root)) {
		t.Error("the document names a path of the machine")
	}
}

// The lists of each section for dossierTree. A file in neither list is read.
func TestDossierSectionsSayWhatEachReaderDid(t *testing.T) {
	doc, _ := dossierOf(t, dossierTree(t))
	got := map[string]string{}
	for _, s := range doc.Sections {
		skipped := []string{}
		for _, skip := range s.Skipped {
			skipped = append(skipped, skip.Path+"="+skip.Reason)
		}
		got[s.Name] = fmt.Sprintf("read=%v skipped=%v na=%v", s.Read, skipped, s.NA)
	}
	const links = "link.go=symlink module=empty-directory"
	// inventory, sbom and facts read the same files; notes.xyz has no reader.
	const tree = "read=[Dockerfile a.go sub/b.py] skipped=[bin.dat=binary " + links + "] na=[notes.xyz]"
	for name, want := range map[string]string{
		"facts": tree, "sbom": tree, "inventory": tree,
		"check": "read=[a.go sub/b.py] skipped=[Dockerfile=not-checked bin.dat=not-checked " + links +
			" notes.xyz=not-checked] na=[]",
		"cycles":     "read=[Dockerfile a.go sub/b.py] skipped=[" + links + "] na=[bin.dat notes.xyz]",
		"components": "read=[a.go] skipped=[" + links + "] na=[Dockerfile bin.dat notes.xyz sub/b.py]",
	} {
		if got[name] != want {
			t.Errorf("%s: %s, want %s", name, got[name], want)
		}
	}
}

// A directory walk yields sub/b.py before sub.go. A file listing does not.
func TestDossierChecksPathsInByteOrder(t *testing.T) {
	root := dossierTree(t)
	if err := os.WriteFile(filepath.Join(root, "sub.go"), []byte("package sub\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, _ := dossierOf(t, root)
	own, _, _ := runCmd(t, "check", "-root", root, "--", "Dockerfile", "a.go", "bin.dat", "notes.xyz", "sub.go", "sub/b.py")
	if got := string(doc.Sections[3].Report) + "\n"; got != own {
		t.Errorf("check section differs from its verb:\n%s\n%s", got, own)
	}
}

func TestDossierMatchesTheRootOnlyAsAPath(t *testing.T) {
	for value, want := range map[string]bool{
		"lib/src/a.go": false, "a/src": false, "/srcs/a.go": false, "x/y/src/a.go": false, "src/a.go": false,
		"/src": true, "/src/a.go": true, "open /src/a.go: permission denied": true,
		`{"path":"/src/a.go"}`: true, "file:/src": true,
	} {
		report, err := json.Marshal(map[string]string{"v": value})
		if err != nil {
			t.Fatal(err)
		}
		if got := namesMachinePath(report, "/src"); got != want {
			t.Errorf("%q: %v", value, got)
		}
	}
}

func TestDossierWithholdsACredentialShapedPath(t *testing.T) {
	root := dossierTree(t)
	name := "ghp_" + strings.Repeat("a", 36)
	if err := os.WriteFile(filepath.Join(root, name+".bin"), []byte{0, 1}, 0o644); err != nil {
		t.Fatal(err)
	}
	doc, out := dossierOf(t, root)
	if err := validator(t, "dossier")([]byte(out)); err != nil {
		t.Error(err)
	}
	for _, s := range doc.Sections {
		lists := append(slices.Clone(s.Read), s.NA...)
		withheld := 0
		for _, skip := range s.Skipped {
			lists = append(lists, skip.Path)
			if skip.Reason == "path-withheld" && skip.Path == "" {
				withheld++
			}
		}
		if withheld != 1 || len(lists) != 8 || strings.Contains(strings.Join(lists, " "), name) {
			t.Errorf("%s: %d withheld in %d paths", s.Name, withheld, len(lists))
		}
	}
}

func TestDossierIsTheSameElsewhereAndChangesWithAFile(t *testing.T) {
	root := dossierTree(t)
	before := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(before)
	_, one := dossierOf(t, root)
	runtime.GOMAXPROCS(4)
	doc, four := dossierOf(t, dossierTree(t))
	if one != four {
		t.Errorf("documents differ:\n%s\n%s", one, four)
	}
	if err := os.Remove(filepath.Join(root, "sub", "b.py")); err != nil {
		t.Fatal(err)
	}
	less, out := dossierOf(t, root)
	if less.Provenance.Trees[0].TreeDigest == doc.Provenance.Trees[0].TreeDigest || out == one {
		t.Error("removing a file left the tree digest or the document")
	}
}

func TestDossierComponentsMatchTheirSchema(t *testing.T) {
	root := dossierTree(t)
	for name, body := range map[string]string{
		"go.mod": "module example.com/demo\n", "cmd/x/main.go": "package main\n\nfunc main() {}\n",
		"package.json": "{}\n", "compose.yaml": "services:\n  web:\n    image: busybox\n",
	} {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	doc, out := dossierOf(t, root)
	report := doc.Sections[len(doc.Sections)-1].Report
	if err := validator(t, "dossier")([]byte(out)); err != nil {
		t.Error(err)
	}
	for _, kind := range []string{`"go-main","name":"x"`, `"npm","name":""`, `"compose-service","name":"web"`} {
		if !bytes.Contains(report, []byte(`"kind":`+kind)) {
			t.Errorf("no %s in %s", kind, report)
		}
	}
}

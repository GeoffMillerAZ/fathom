package deps_test

import (
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestNeedsExposureListsCheckEntries(t *testing.T) {
	const module = "module example.com/exposure\n\ngo 1.27\n"
	const nested = "module example.com/nested\n\ngo 1.27\n"
	const source = "package p\n"
	tree := fstest.MapFS{
		"go.mod":                {Data: []byte(module)},
		"main.go":               {Data: []byte("package root\nimport _ \"example.com/exposure/lib/p\"\n")},
		"lib/p/p.go":            {Data: []byte(source)},
		"lib/declared/a":        {Data: []byte("aa")},
		"lib/declared/b":        {Data: []byte("bbb")},
		"lib/declared/c":        {Data: []byte("cccc")},
		"lib/testdata/pipe":     {Mode: fs.ModeNamedPipe, Data: []byte("not regular file bytes")},
		"lib/testdata/plain":    {Data: []byte("aa")},
		"lib/testdata/link":     {Mode: fs.ModeSymlink, Data: []byte("../declared/a")},
		"lib/testdata/dangling": {Mode: fs.ModeSymlink, Data: []byte("absent")},
		"lib/.hidden/plain":     {Data: []byte("aa")},
		"lib/_hidden/plain":     {Data: []byte("aa")},
		"lib/nested/go.mod":     {Data: []byte(nested)},
	}
	options := deps.NeedsOptions{
		Provider: "lib",
		Check:    true,
		Exposure: true,
		Declared: []byte("lib/declared/a\tfiles\nlib/declared/b\tfiles\nlib/declared/c\tfiles \n"),
	}
	report, err := deps.Needs(t.Context(), tree, options)
	if err != nil {
		t.Fatal(err)
	}
	if report.Check == nil || report.Check.Verdict != deps.NeedsFail || report.Check.Counts.Unexplained != 6 {
		t.Fatalf("check should mark the dangling link and five files unexplained: %+v", report.Check)
	}
	exposure := report.Exposure
	if exposure == nil || exposure.Totals == nil || exposure.Withheld != "" {
		t.Fatalf("missing exposure: %+v", exposure)
	}
	wantBytes := int64(len(source) + len(nested) + 15)
	if totals := exposure.Totals; totals.Files != 9 || totals.Symlinks != 2 || totals.Bytes != wantBytes {
		t.Errorf("totals = %+v, want 9 files, 2 symlinks and %d bytes", totals, wantBytes)
	}
	var paths []string
	for _, dir := range exposure.Directories {
		paths = append(paths, dir.Directory)
		if dir.Directory != "lib/testdata" {
			continue
		}
		if dir.Files != 2 || dir.Bytes != 2 || dir.Symlinks != 2 || len(dir.ByProof) != 1 ||
			dir.ByProof[0].Proof != "unexplained" || dir.ByProof[0].Files != 2 {
			t.Errorf("testdata includes two files and two symlinks: %+v", dir)
		}
	}
	wantPaths := []string{"lib/nested", "lib/p", "lib/declared", "lib/.hidden", "lib/_hidden", "lib/testdata"}
	if !slices.Equal(paths, wantPaths) {
		t.Errorf("directories = %v, want %v", paths, wantPaths)
	}
	if reasons := exposure.DeclaredByReason; len(reasons) != 2 ||
		reasons[0].Reason != "files" || reasons[0].Files != 2 || reasons[0].Bytes != 5 ||
		reasons[1].Reason != "files " || reasons[1].Files != 1 || reasons[1].Bytes != 4 {
		t.Errorf("byte-distinct declaration reasons: %+v", reasons)
	}
}

func TestNeedsExposureChoosesShortestChainByPath(t *testing.T) {
	tree := fstest.MapFS{
		"go.mod":               {Data: []byte("module example.com/exposure\n\ngo 1.27\n")},
		"a.go":                 {Data: []byte("package root\nimport _ \"embed\"\n//go:embed lib/assets/z.txt\nvar z string\n")},
		"b.go":                 {Data: []byte("package root\nimport _ \"embed\"\n//go:embed lib/assets/a.txt\nvar a string\n")},
		"c.go":                 {Data: []byte("package root\nimport _ \"example.com/exposure/lib/assets\"\n")},
		"lib/assets/0.txt":     {Data: []byte("0")},
		"lib/assets/a.txt":     {Data: []byte("a")},
		"lib/assets/z.txt":     {Data: []byte("z")},
		"lib/assets/source.go": {Data: []byte("package assets\nimport _ \"embed\"\n//go:embed 0.txt\nvar zero string\n")},
	}
	report, err := deps.Needs(t.Context(), tree, deps.NeedsOptions{Provider: "lib", Check: true, Exposure: true})
	if err != nil {
		t.Fatal(err)
	}
	if report.Check == nil || report.Check.Verdict != deps.NeedsPass ||
		report.Exposure == nil || len(report.Exposure.Directories) != 1 {
		t.Fatalf("expected one proven directory: %+v", report)
	}
	dir := report.Exposure.Directories[0]
	// a.txt wins over z.txt by path. 0.txt sorts before both, but its chain
	// has two steps, so it cannot decide the directory's first file.
	if dir.ChainStart != "b.go" || dir.ChainLength != 1 {
		t.Errorf("shortest chain should be the one-step proof for a.txt from b.go: %+v", dir)
	}
}

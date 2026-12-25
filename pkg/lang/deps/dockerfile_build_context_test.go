package deps_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func readBuildContext(t *testing.T, files fstest.MapFS, dir, dockerfile string) deps.BuildContext {
	t.Helper()
	reader, err := deps.New(deps.TrustUnmeasured("dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := reader.ReadBuildContext(context.Background(), files, dir, dockerfile)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestReadBuildContext(t *testing.T) {
	text := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	app := func(extra fstest.MapFS) fstest.MapFS {
		files := fstest.MapFS{
			"build/Dockerfile":  text("FROM scratch\nCOPY /a.txt ../src /d/\nRUN --mount=type=bind,source=a.txt,target=/a true\n"),
			"svc/a.txt":         {},
			"svc/src/keep.go":   {},
			"svc/src/skip.log":  {},
			"svc/.dockerignore": text("**/*.log\n"),
		}
		for name, file := range extra {
			files[name] = file
		}
		return files
	}
	t.Run("context sources and its ignore file", func(t *testing.T) {
		got := readBuildContext(t, app(nil), "svc", "build/Dockerfile")
		assertDockerTargets(t, got.File, []string{"svc/.dockerignore", "svc/a.txt", "svc/src/keep.go"}, nil)
		if got.Context != "svc" || got.IgnoreFile != "svc/.dockerignore" {
			t.Errorf("context %q, ignore file %q", got.Context, got.IgnoreFile)
		}
	})
	t.Run("the Dockerfile's ignore file wins, even empty", func(t *testing.T) {
		got := readBuildContext(t, app(fstest.MapFS{"build/Dockerfile.dockerignore": text("")}), "svc", "build/Dockerfile")
		assertDockerTargets(t, got.File, []string{"build/Dockerfile.dockerignore", "svc/a.txt", "svc/src/keep.go", "svc/src/skip.log"}, nil)
		if got.IgnoreFile != "build/Dockerfile.dockerignore" {
			t.Errorf("ignore file %q", got.IgnoreFile)
		}
	})
	t.Run("unreadable ignore file", func(t *testing.T) {
		got := readBuildContext(t, app(fstest.MapFS{"svc/.dockerignore": {Mode: fs.ModeSymlink, Data: []byte("x")}}), "svc", "build/Dockerfile")
		if got.IgnoreFile != "" || len(got.File.Edges) != 0 {
			t.Errorf("ignore file %q, edges %+v", got.IgnoreFile, got.File.Edges)
		}
		assertDockerTargets(t, got.File, nil, []deps.UnknownCode{deps.UnknownMissingConfig})
		lines := map[int]bool{}
		for _, u := range got.File.Unknowns {
			lines[u.Line] = true
		}
		if !lines[2] || !lines[3] {
			t.Errorf("a source was dropped: %+v", got.File.Unknowns)
		}
	})
	t.Run("variable, symlink and missing sources", func(t *testing.T) {
		files := app(fstest.MapFS{
			"svc/Dockerfile": text("FROM scratch\nCOPY ${DIR} /d\nCOPY out /d\nCOPY absent /d\n"),
			"svc/out":        {Mode: fs.ModeSymlink, Data: []byte("../build")},
		})
		got := readBuildContext(t, files, "svc", "svc/Dockerfile")
		assertDockerTargets(t, got.File, []string{"svc/.dockerignore"},
			[]deps.UnknownCode{deps.UnknownComputedPath, deps.UnknownMissingConfig, deps.UnknownUnsupportedConstruct})
	})
	t.Run("root context of a nested Dockerfile", func(t *testing.T) {
		got := readBuildContext(t, app(nil), ".", "build/Dockerfile")
		assertDockerTargets(t, got.File, nil, []deps.UnknownCode{deps.UnknownMissingConfig})
	})
	t.Run("every source past the read limit says so", func(t *testing.T) {
		files := app(fstest.MapFS{"big/Dockerfile": text("FROM scratch\nCOPY . /a\nCOPY f0 /b\n")})
		for i := range 65600 {
			files[fmt.Sprintf("big/f%d", i)] = &fstest.MapFile{}
		}
		got := readBuildContext(t, files, "big", "big/Dockerfile")
		assertDockerTargets(t, got.File, nil, []deps.UnknownCode{deps.UnknownReadLimit})
		if len(got.File.Unknowns) != 3 { // two sources and the unmeasured reader
			t.Errorf("unknowns %+v", got.File.Unknowns)
		}
	})
	t.Run("context that is not a tree directory", func(t *testing.T) {
		reader, err := deps.New()
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{"..", "/svc", "absent", "svc/a.txt"} {
			if _, err := reader.ReadBuildContext(context.Background(), app(nil), dir, "build/Dockerfile"); !errors.Is(err, deps.ErrInput) {
				t.Errorf("%q: err %v", dir, err)
			}
		}
	})
	t.Run("rerun is equal and the default read is unchanged", func(t *testing.T) {
		first := readBuildContext(t, app(nil), "svc", "build/Dockerfile")
		if again := readBuildContext(t, app(nil), "svc", "build/Dockerfile"); !reflect.DeepEqual(first, again) {
			t.Errorf("rerun differs: %+v %+v", first, again)
		}
		plain := readDockerFixture(t, "build/Dockerfile", "FROM scratch\nCOPY a.txt /d\n", app(nil))
		assertDockerTargets(t, plain, nil, []deps.UnknownCode{deps.UnknownMissingConfig})
	})
}

// The record holds BuildKit's own answer for every local source of each
// Compose build in the pinned projects. See the lp2-46a record script. One
// project of the reading is left out for its license, so the floor for ignored
// members is 9 here and 10 in the reading.
func TestBuildContextAgreesWithBuildKitRecord(t *testing.T) {
	data, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-46a/record.json")
	if err != nil {
		t.Fatal(err)
	}
	var record struct {
		Subjects []struct {
			Subject  string
			Files    []string
			Symlinks []string
			Cases    []struct {
				Context    string
				Dockerfile string
				Text       string
				IgnoreFile string `json:"ignore_file"`
				IgnoreText string `json:"ignore_text"`
				Sources    []struct {
					Line    int
					Source  string
					Shape   string
					Ignored int
					Gap     string
					Files   []string
				}
			}
		}
	}
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	type key struct {
		line int
		raw  string
	}
	var native, resolved, nonRoot, shaped, ignored int
	for _, subject := range record.Subjects {
		files := fstest.MapFS{}
		for _, name := range subject.Files {
			files[name] = &fstest.MapFile{}
		}
		for _, name := range subject.Symlinks {
			files[name] = &fstest.MapFile{Mode: fs.ModeSymlink}
		}
		for _, c := range subject.Cases {
			files[c.Dockerfile] = &fstest.MapFile{Data: []byte(c.Text)}
			if c.IgnoreFile != "" {
				files[c.IgnoreFile] = &fstest.MapFile{Data: []byte(c.IgnoreText)}
			}
			got := readBuildContext(t, files, c.Context, c.Dockerfile)
			name := subject.Subject + " " + c.Dockerfile + " in " + c.Context
			if got.IgnoreFile != c.IgnoreFile {
				t.Errorf("%s: ignore file %q, native %q", name, got.IgnoreFile, c.IgnoreFile)
			}
			sets, unknown, written := map[key][]string{}, map[key]bool{}, map[key]bool{}
			for _, e := range got.File.Edges {
				if e.Kind == deps.KindBuildInput && e.Resolution != deps.ResolvedExternal {
					k := key{e.Line, e.Raw}
					sets[k], written[k] = append(sets[k], e.To), true
				}
			}
			for _, u := range got.File.Unknowns {
				k := key{u.Line, u.Raw}
				unknown[k], written[k] = true, true
			}
			// The reader masks some operands. Sources of one line that share
			// the mask are compared as one union.
			want, broken := map[key][]string{}, map[key]bool{}
			members := map[key]int{}
			for _, s := range c.Sources {
				k := key{s.Line, s.Source}
				if !written[k] {
					k.raw = "***"
				}
				if !written[k] {
					t.Errorf("%s line %d: a source was dropped", name, s.Line)
				}
				// A variable source counts against the resolved share.
				if s.Gap != "" && s.Gap != "computed-source" {
					broken[k] = true
					continue
				}
				native++
				members[k]++
				want[k] = append(want[k], s.Files...)
				if s.Gap != "" {
					broken[k] = true
				}
				if c.Context != "." {
					nonRoot++
				}
				if s.Shape != "file" {
					shaped++
				}
				if s.Ignored > 0 {
					ignored++
				}
			}
			for k, set := range sets {
				if unknown[k] || unknown[key{k.line, ""}] {
					continue
				}
				expected := want[k]
				slices.Sort(expected)
				slices.Sort(set)
				if broken[k] || !slices.Equal(slices.Compact(set), slices.Compact(expected)) {
					t.Errorf("%s line %d: resolved set of %d differs from native %d", name, k.line, len(set), len(expected))
					continue
				}
				resolved += members[k]
			}
			delete(files, c.Dockerfile)
			if slices.Contains(subject.Files, c.Dockerfile) {
				files[c.Dockerfile] = &fstest.MapFile{}
			}
		}
	}
	t.Logf("native %d, resolved %d, non-root %d, directory or glob %d, with ignored member %d",
		native, resolved, nonRoot, shaped, ignored)
	if native < 100 || nonRoot < 30 || shaped < 20 || ignored < 9 || len(record.Subjects) < 3 {
		t.Error("the record is below the sample bar")
	}
	if resolved*5 < native*4 {
		t.Errorf("resolved %d of %d native sources, below 0.80", resolved, native)
	}
}

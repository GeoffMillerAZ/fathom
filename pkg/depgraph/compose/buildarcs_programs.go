package compose

import (
	"cmp"
	"context"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// EnvPrograms reads the images the tree builds and the containers that run them,
// for view.JoinEnvKeys. An image comes from a Compose build, a Skaffold
// artifact or a Dockerfile at the root. A workflow builds none here, it only
// runs them. A name match of an image is a candidate. Provisional.
func EnvPrograms(ctx context.Context, fsys fs.FS, results []view.FileResult, reader *deps.Reader) view.EnvPrograms {
	var out view.EnvPrograms
	builds := append(readBuilds(ctx, fsys, results, reader), readSkaffoldBuilds(ctx, fsys, results, reader)...)
	declared := map[string]bool{}
	images := map[view.LinkEnd]int{}
	var inputs [][]deps.Edge
	add := func(dockerfile string, build *Build) int {
		image := view.EnvProgram{Dockerfile: dockerfile, Runs: []view.EnvRun{{Path: dockerfile}}}
		var edges []deps.Edge
		if build != nil && build.Reason == "" {
			src, err := fs.ReadFile(fsys, dockerfile)
			image.Complete = err == nil && contextRead(readInstructions(src), build.Read.File)
			for _, e := range build.Read.File.Edges {
				if e.Kind == deps.KindBuildInput && e.Resolution == deps.ResolvedFile &&
					!slices.Contains(strings.Split(e.To, "/"), ".git") {
					edges = append(edges, e)
				}
			}
		}
		out.Images, inputs = append(out.Images, image), append(inputs, edges)
		return len(out.Images) - 1
	}
	for i := range builds {
		b := &builds[i]
		if b.Dockerfile == "" || b.Service == "" {
			continue
		}
		declared[b.Dockerfile] = true
		at := add(b.Dockerfile, b)
		images[view.LinkEnd{Path: b.Compose, Key: b.Service}] = at
		if base := path.Base(b.Compose); base != "skaffold.yaml" && base != "skaffold.yml" {
			out.Images[at].Runs = append(out.Images[at].Runs, view.EnvRun{Path: b.Compose, Owner: b.Service})
		}
	}
	// A Dockerfile no build declares has a known context only at the root.
	for _, fr := range results {
		if fr.Result.Dialect != "dockerfile" || declared[fr.Path] {
			continue
		}
		var build *Build
		if path.Dir(fr.Path) == "." {
			build = &Build{Dockerfile: fr.Path}
			build.readContext(ctx, fsys, ".", reader)
		}
		add(fr.Path, build)
	}
	containers := map[string]map[int]string{}
	for _, l := range view.TreeLinks(results) {
		if l.Family != "container-image" || l.Edge != "runs" {
			continue
		}
		run := view.EnvRun{Path: l.From.Path, Owner: l.From.Key}
		if kubernetesFile(results, l.From.Path) {
			if containers[run.Path] == nil {
				containers[run.Path] = containerNames(fsys, run.Path)
			}
			run.Container = containers[run.Path][l.Line]
			if run.Container == "" {
				out.Unbuilt = append(out.Unbuilt, run)
				continue
			}
		}
		at, ok := -1, false
		if l.To != nil && l.Status == "candidate" {
			at, ok = images[*l.To]
		}
		if !ok {
			out.Unbuilt = append(out.Unbuilt, run)
			continue
		}
		out.Images[at].Runs = append(out.Images[at].Runs, run)
	}
	holdPrograms(ctx, fsys, reader, &out, inputs)
	return out
}

func kubernetesFile(results []view.FileResult, name string) bool {
	return slices.ContainsFunc(results, func(fr view.FileResult) bool {
		return fr.Path == name && fr.Result.Dialect == "kubernetes"
	})
}

// containerNames maps the line of each image field to the name beside it.
func containerNames(fsys fs.FS, name string) map[int]string {
	out := map[int]string{}
	src, err := fs.ReadFile(fsys, name)
	if err != nil {
		return out
	}
	var walk func(*yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.MappingNode {
			var container string
			line := 0
			for i := 0; i+1 < len(n.Content); i += 2 {
				switch n.Content[i].Value {
				case "name":
					container = n.Content[i+1].Value
				case "image":
					line = n.Content[i].Line
				}
			}
			if line != 0 {
				out[line] = container
			}
		}
		for _, child := range n.Content {
			walk(child)
		}
	}
	dec := yaml.NewDecoder(strings.NewReader(string(src)))
	for {
		var doc yaml.Node
		if dec.Decode(&doc) != nil {
			return out
		}
		walk(&doc)
	}
}

// instruction is one Dockerfile instruction with its continued lines joined.
type instruction struct {
	line, end  int
	name, args string
}

func readInstructions(src []byte) []instruction {
	var out []instruction
	open := false
	for i, text := range strings.Split(string(src), "\n") {
		text = strings.TrimSpace(text)
		if strings.HasPrefix(text, "#") || text == "" {
			continue
		}
		more := strings.HasSuffix(text, "\\")
		text = strings.TrimSuffix(text, "\\")
		if open {
			last := &out[len(out)-1]
			last.args, last.end = last.args+" "+text, i+1
		} else {
			name, args, _ := strings.Cut(text, " ")
			out = append(out, instruction{line: i + 1, end: i + 1, name: strings.ToUpper(name), args: args})
		}
		open = more
	}
	return out
}

// contextRead reports whether every source the Dockerfile takes from its context
// was listed. Other unknowns of the read do not change the file list.
func contextRead(steps []instruction, file deps.FileDeps) bool {
	return !slices.ContainsFunc(file.Unknowns, func(u deps.Unknown) bool {
		if u.Code == deps.UnknownReadLimit || u.Code == deps.UnknownParseError {
			return true
		}
		return slices.ContainsFunc(steps, func(s instruction) bool {
			takes := (s.name == "COPY" || s.name == "ADD") && !strings.Contains(s.args, "--from=") ||
				s.name == "RUN" && strings.Contains(s.args, "--mount=")
			return takes && u.Line >= s.line && u.Line <= s.end
		})
	})
}

var (
	goBuildStep = regexp.MustCompile(`\bgo\s+(build|install)\b([^;&|<>]*)`)
	changesDir  = regexp.MustCompile(`(^|[;&|(]\s*)cd\s`)
	shellWords  = regexp.MustCompile(`(?:[^\s"']+|"[^"]*"|'[^']*')+`)
	mainPackage = regexp.MustCompile(`(?m)^package main\b`)
)

// goTarget returns the one package a Dockerfile builds, relative to its context.
func goTarget(steps []instruction) (string, bool) {
	target, found := "", 0
	for _, s := range steps {
		if s.name != "RUN" {
			continue
		}
		for _, m := range goBuildStep.FindAllStringSubmatch(s.args, -1) {
			if changesDir.MatchString(s.args) {
				return "", false
			}
			var named []string
			words := shellWords.FindAllString(m[2], -1)
			for i := 0; i < len(words); i++ {
				switch word := words[i]; {
				case slices.Contains([]string{"-o", "-ldflags", "-tags", "-mod", "-gcflags", "-asmflags", "-buildmode", "-p", "-pgo", "-installsuffix"}, word):
					i++
				case strings.HasPrefix(word, "-"):
				default:
					if unquoted, err := strconv.Unquote(word); err == nil {
						word = unquoted
					}
					named = append(named, word)
				}
			}
			if len(named) == 0 {
				named = []string{"."}
			}
			if len(named) != 1 || strings.ContainsAny(named[0], "$*") || strings.Contains(named[0], "...") {
				return "", false
			}
			target, found = named[0], found+1
		}
	}
	return target, found == 1
}

func testPath(name string) bool {
	base := path.Base(name)
	if strings.HasSuffix(base, "_test.go") || strings.HasSuffix(base, "_test.py") || base == "conftest.py" ||
		strings.HasPrefix(base, "test_") && path.Ext(base) == ".py" || strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") {
		return true
	}
	return slices.ContainsFunc(strings.Split(path.Dir(name), "/"), func(part string) bool {
		return slices.Contains([]string{"test", "tests", "__tests__", "__mocks__", "testdata", "fixtures", "e2e"}, part)
	})
}

var importDialects = map[string]string{
	".go": "go", ".py": "python", ".js": "javascript", ".jsx": "javascript", ".mjs": "javascript", ".cjs": "javascript",
	".ts": "typescript", ".tsx": "typescript", ".mts": "typescript", ".cts": "typescript",
}

// holdPrograms fills the files of each image: what it copies, less test files
// and files only a test imports, narrowed to one Go main package when the
// Dockerfile builds one.
func holdPrograms(ctx context.Context, fsys fs.FS, reader *deps.Reader, programs *view.EnvPrograms, inputs [][]deps.Edge) {
	all := map[string]bool{}
	for _, edges := range inputs {
		for _, e := range edges {
			all[e.To] = true
		}
	}
	var sources []deps.Input
	for _, name := range slices.Sorted(maps.Keys(all)) {
		if dialect := importDialects[path.Ext(name)]; dialect != "" {
			sources = append(sources, deps.Input{Path: name, Dialect: dialect})
		}
	}
	read := map[string]deps.FileDeps{}
	if len(sources) != 0 {
		// A file that is not read has no imports here and cannot narrow.
		files, _ := reader.ReadFiles(ctx, fsys, sources)
		for _, file := range files {
			read[file.Path] = file
		}
	}
	packages := map[string][]string{}
	for _, s := range sources {
		if s.Dialect == "go" && !testPath(s.Path) {
			packages[path.Dir(s.Path)] = append(packages[path.Dir(s.Path)], s.Path)
		}
	}
	test := testOnly(sources, read, packages)
	for i := range programs.Images {
		image := &programs.Images[i]
		held := map[string]bool{}
		for _, e := range inputs[i] {
			if !test[e.To] {
				held[e.To] = true
			}
		}
		narrowGo(fsys, image.Dockerfile, inputs[i], held, read, packages)
		image.Files = slices.Sorted(maps.Keys(held))
		slices.SortFunc(image.Runs, func(a, b view.EnvRun) int {
			return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Owner, b.Owner), cmp.Compare(a.Container, b.Container))
		})
	}
}

// testOnly lists the test files and the files that only they import.
func testOnly(sources []deps.Input, read map[string]deps.FileDeps, packages map[string][]string) map[string]bool {
	test := map[string]bool{}
	for _, s := range sources {
		test[s.Path] = testPath(s.Path)
	}
	for changed := true; changed; {
		changed = false
		byTest, byProgram := map[string]bool{}, map[string]bool{}
		for _, s := range sources {
			for _, e := range read[s.Path].Edges {
				if e.Kind != deps.KindImport {
					continue
				}
				targets := []string{e.To}
				if e.Resolution == deps.ResolvedDirectory {
					targets = packages[e.To]
				} else if e.Resolution != deps.ResolvedFile {
					continue
				}
				for _, to := range targets {
					if test[s.Path] {
						byTest[to] = true
					} else {
						byProgram[to] = true
					}
				}
			}
		}
		for name := range byTest {
			if !byProgram[name] && !test[name] {
				test[name], changed = true, true
			}
		}
	}
	return test
}

// narrowGo keeps of the Go files only the packages the built main package
// imports. It leaves the files alone when the target or an import is not
// resolved. Other files stay.
func narrowGo(fsys fs.FS, dockerfile string, inputs []deps.Edge, held map[string]bool, read map[string]deps.FileDeps, packages map[string][]string) {
	src, err := fs.ReadFile(fsys, dockerfile)
	if err != nil {
		return
	}
	steps := readInstructions(src)
	target, ok := goTarget(steps)
	if !ok {
		return
	}
	if path.Ext(target) == ".go" {
		target = path.Dir(target)
	}
	// The context is the tree directory that holds the target among the inputs.
	var roots []string
	for dir, files := range packages {
		for _, name := range files {
			if !held[name] {
				continue
			}
			context := strings.TrimSuffix(dir, path.Clean(target))
			if target == "." {
				context = dir
			} else if dir != path.Clean(target) && !strings.HasSuffix(dir, "/"+path.Clean(target)) {
				continue
			}
			source, err := fs.ReadFile(fsys, name)
			if err == nil && mainPackage.Match(source) && underAll(held, context) {
				roots = append(roots, dir)
				break
			}
		}
	}
	if len(roots) != 1 {
		return
	}
	closure := map[string]bool{}
	queue := roots
	for len(queue) != 0 {
		dir := queue[0]
		queue = queue[1:]
		for _, name := range packages[dir] {
			if closure[name] || !held[name] {
				continue
			}
			closure[name] = true
			file, ok := read[name]
			if !ok || slices.ContainsFunc(file.Unknowns, func(u deps.Unknown) bool {
				return u.Code == deps.UnknownUnresolvedAlias || u.Code == deps.UnknownParseError || u.Code == deps.UnknownReadLimit
			}) {
				return
			}
			for _, e := range file.Edges {
				if e.Kind == deps.KindImport && e.Resolution == deps.ResolvedDirectory {
					queue = append(queue, e.To)
				}
			}
		}
	}
	// Another stage may hand any other file to the last one, so all of them stay.
	for name := range held {
		if path.Ext(name) != ".go" {
			closure[name] = true
		}
	}
	maps.DeleteFunc(held, func(name string, _ bool) bool { return !closure[name] })
}

// underAll reports whether every held file is under a directory.
func underAll(held map[string]bool, dir string) bool {
	dir = strings.TrimSuffix(dir, "/")
	if dir == "" || dir == "." {
		return true
	}
	for name := range held {
		if !strings.HasPrefix(name, dir+"/") {
			return false
		}
	}
	return true
}

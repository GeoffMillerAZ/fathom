// Command lp2-49d splits pinned workspace repositories into roots and records
// the pairs of importing root and target package that MatchRootPackages and the
// ecosystem's own tool give.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

type subject struct {
	Name      string `json:"subject"`
	Ecosystem string `json:"ecosystem"`
	Repo      string `json:"repository"`
	Revision  string `json:"revision"`
	// Unseen marks a Go subject that no reading graded before the build tag
	// rule. Go meets its bar on these alone.
	Unseen bool `json:"unseen,omitempty"`
	// Modules limits a large Go workspace to these member directories.
	Modules []string `json:"modules,omitempty"`
}

// result holds the pairs "importing-directory package" of one subject.
type result struct {
	subject
	Roots  int      `json:"roots"`
	Reader []string `json:"reader"`
	Native []string `json:"native"`
	// Unread are reader pairs written only in files the tool builds nowhere.
	Unread  []string       `json:"unread,omitempty"`
	Reasons map[string]int `json:"reasons"`
}

type record struct {
	Tools    map[string]string `json:"tools"`
	Subjects []result          `json:"subjects"`
}

func main() {
	list := flag.String("subjects", "calibration/oracles/lang-library/lp2-49d/subjects.json", "subject list")
	checkouts := flag.String("checkouts", "", "directory of one checkout per subject name")
	scratch := flag.String("scratch", "", "empty directory for the split copies")
	out := flag.String("out", "calibration/oracles/lang-library/lp2-49d/record.json", "record to write")
	flag.Parse()
	if err := run(*list, *checkouts, *scratch, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(list, checkouts, scratch, out string) error {
	data, err := os.ReadFile(list)
	if err != nil {
		return err
	}
	var subjects []subject
	if err := json.Unmarshal(data, &subjects); err != nil {
		return err
	}
	rec := record{Tools: map[string]string{}}
	for tool, args := range map[string][]string{"go": {"env", "GOVERSION"}, "npm": {"--version"}} {
		v, err := output(".", nil, tool, args...)
		if err != nil {
			return err
		}
		rec.Tools[tool] = strings.TrimSpace(string(v))
	}
	for _, s := range subjects {
		r, err := measure(s, filepath.Join(checkouts, s.Name), filepath.Join(scratch, s.Name))
		if err != nil {
			return fmt.Errorf("%s: %w", s.Name, err)
		}
		fmt.Fprintf(os.Stderr, "%s: %d roots, %d reader, %d native\n", s.Name, r.Roots, len(r.Reader), len(r.Native))
		rec.Subjects = append(rec.Subjects, r)
	}
	data, err = json.MarshalIndent(rec, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(out, append(data, '\n'), 0o644)
}

// output runs a tool and returns its standard output. npm ls exits non-zero
// for a tree with problems and still prints it, so output decides.
func output(dir string, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = dir, append(os.Environ(), env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return nil, fmt.Errorf("%s: %w: %s", name, err, stderr.String())
	}
	return out, nil
}

// members are the directories of the workspace packages, slash separated and
// relative to the checkout, each with the name its manifest declares.
func members(dir, ecosystem string) (map[string]string, error) {
	found := map[string]string{}
	if ecosystem == "npm" {
		data, err := output(dir, nil, "npm", "query", ".workspace", "--package-lock-only")
		if err != nil {
			return nil, err
		}
		var nodes []struct{ Name, Location string }
		if err := json.Unmarshal(data, &nodes); err != nil {
			return nil, err
		}
		for _, n := range nodes {
			found[n.Location] = n.Name
		}
		data, err = os.ReadFile(filepath.Join(dir, "package.json"))
		if err != nil {
			return nil, err
		}
		var top struct{ Name string }
		if err := json.Unmarshal(data, &top); err != nil {
			return nil, err
		}
		found["."] = top.Name
		return found, nil
	}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && slices.Contains([]string{".git", "testdata", "vendor", "node_modules"}, d.Name()) {
			return filepath.SkipDir
		}
		if d.Name() != "go.mod" {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, filepath.Dir(p))
		if err != nil {
			return err
		}
		found[filepath.ToSlash(rel)] = modfile.ModulePath(data)
		return nil
	})
	return found, err
}

// split copies one member without the members below it.
func split(ecosystem, from, to, member string, all map[string]string) error {
	top := filepath.Join(from, filepath.FromSlash(member))
	return filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			_, nested := all[filepath.ToSlash(rel)]
			// Neither tool reads a manifest's directory as part of the member
			// above it, so it cannot answer for the imports there.
			manifest := map[string]string{"go": "go.mod", "npm": "package.json"}[ecosystem]
			_, err := os.Stat(filepath.Join(p, manifest))
			outside := err == nil && !nested && p != top
			if d.Name() == ".git" || d.Name() == "node_modules" || nested && p != top || outside {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		in, err := filepath.Rel(top, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, in)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o644)
	})
}

func measure(s subject, checkout, scratch string) (result, error) {
	r := result{subject: s, Reasons: map[string]int{}}
	// The go tool compares GOWORK with its working directory as resolved.
	checkout, err := filepath.EvalSymlinks(checkout)
	if err != nil {
		return r, err
	}
	all, err := members(checkout, s.Ecosystem)
	if err != nil {
		return r, err
	}
	// A root never holds a member below it, listed or not.
	full := maps.Clone(all)
	if len(s.Modules) > 0 {
		maps.DeleteFunc(all, func(dir, _ string) bool { return !slices.Contains(s.Modules, dir) })
		if len(all) != len(s.Modules) {
			return r, fmt.Errorf("%d of %d listed modules exist", len(all), len(s.Modules))
		}
	}
	reader, err := deps.New(deps.TrustUnmeasured("go"))
	if err != nil {
		return r, err
	}
	dirs := map[string]string{} // root name to member directory
	var roots []compose.Root
	for i, member := range slices.Sorted(maps.Keys(all)) {
		name := fmt.Sprintf("r%03d", i)
		to := filepath.Join(scratch, name)
		if err := split(s.Ecosystem, checkout, to, member, full); err != nil {
			return r, err
		}
		repo, err := os.OpenRoot(to)
		if err != nil {
			return r, err
		}
		defer repo.Close()
		tree, g, err := compose.Load(context.Background(), repo, compose.LoadOptions{ReadOptions: compose.ReadOptions{
			Kinds: compose.Kinds{Deps: true}, Reader: reader,
			Limits: compose.Limits{Entries: 1 << 20, Files: 1 << 20, Bytes: 1 << 31, FileBytes: 4 << 20},
		}})
		if err != nil {
			return r, err
		}
		dirs[name] = member
		roots = append(roots, compose.Root{Name: name, FS: repo.FS(), Tree: tree, Graph: g})
	}
	r.Roots = len(roots)
	var pairs map[string]bool
	ignored := map[string]bool{} // "member file"
	if s.Ecosystem == "go" {
		pairs, ignored, err = goNative(checkout, all)
	} else {
		pairs, err = npmNative(checkout, all)
	}
	if err != nil {
		return r, err
	}
	r.Native = slices.Sorted(maps.Keys(pairs))
	read, skipped := map[string]bool{}, map[string]bool{}
	for _, m := range compose.MatchRootPackages(roots) {
		if m.Reason != "" {
			r.Reasons[m.Reason]++
			continue
		}
		pair := dirs[m.Root] + " " + m.Package
		if ignored[dirs[m.Root]+" "+m.File] {
			skipped[pair] = true
		} else {
			read[pair] = true
		}
	}
	maps.DeleteFunc(skipped, func(pair string, _ bool) bool { return read[pair] })
	r.Reader, r.Unread = slices.Sorted(maps.Keys(read)), slices.Sorted(maps.Keys(skipped))
	return r, nil
}

// npmNative reads each workspace's direct dependencies that npm links to
// another workspace member. npm ls lists every workspace at the top, so the
// root's own pairs come from the names its manifest declares. A deduplicated
// entry has no resolved field, and is the member when the versions agree.
func npmNative(checkout string, all map[string]string) (map[string]bool, error) {
	data, err := output(checkout, nil, "npm", "ls", "--workspaces", "--include-workspace-root", "--json", "--package-lock-only")
	if err != nil {
		return nil, err
	}
	type node struct {
		Version, Resolved string
	}
	var tree struct {
		Dependencies map[string]struct {
			node
			Dependencies map[string]node
		}
	}
	if err := json.Unmarshal(data, &tree); err != nil {
		return nil, err
	}
	type member struct{ dir, version string }
	named := map[string]member{}
	var top struct {
		Dependencies, DevDependencies, PeerDependencies, OptionalDependencies map[string]string
	}
	// A member keeps a name the root also declares, since "." sorts first.
	for _, dir := range slices.Sorted(maps.Keys(all)) {
		name := all[dir]
		data, err := os.ReadFile(filepath.Join(checkout, filepath.FromSlash(dir), "package.json"))
		if err != nil {
			return nil, err
		}
		var doc struct{ Version string }
		if err := json.Unmarshal(data, &doc); err != nil {
			return nil, err
		}
		if dir == "." {
			if err := json.Unmarshal(data, &top); err != nil {
				return nil, err
			}
		}
		named[name] = member{dir, doc.Version}
	}
	pairs := map[string]bool{}
	add := func(from, name string, n node) {
		to, ok := named[name]
		linked := strings.HasPrefix(n.Resolved, "file:") || n.Resolved == "" && n.Version == to.version
		if ok && to.dir != from && linked {
			pairs[from+" "+name] = true
		}
	}
	for name, n := range tree.Dependencies {
		for _, declared := range []map[string]string{top.Dependencies, top.DevDependencies, top.PeerDependencies, top.OptionalDependencies} {
			if _, ok := declared[name]; ok {
				add(".", name, n.node)
			}
		}
		if from, ok := named[name]; ok && from.dir != "." {
			for dep, d := range n.Dependencies {
				add(from.dir, dep, d)
			}
		}
	}
	return pairs, nil
}

// goNative writes a workspace file over every module and lists the imports of
// each module's packages, for three systems.
// The second result holds the files that no one of the three systems builds.
func goNative(checkout string, all map[string]string) (map[string]bool, map[string]bool, error) {
	work := []string{"work", "init"}
	for _, dir := range slices.Sorted(maps.Keys(all)) {
		work = append(work, "./"+dir)
	}
	// The checkout gets its own files back, so that a second run splits what
	// the first one split.
	for _, name := range []string{"go.work", "go.work.sum"} {
		file := filepath.Join(checkout, name)
		had, err := os.ReadFile(file)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			defer func() { _ = os.Remove(file) }()
		case err != nil:
			return nil, nil, err
		default:
			defer func() { _ = os.WriteFile(file, had, 0o644) }()
		}
		_ = os.Remove(file)
	}
	env := []string{"GOWORK=" + filepath.Join(checkout, "go.work"), "GOFLAGS=", "GOTOOLCHAIN=auto"}
	if _, err := output(checkout, []string{"GOWORK="}, "go", work...); err != nil {
		return nil, nil, err
	}
	if _, err := os.Stat(filepath.Join(checkout, "go.work")); err != nil {
		return nil, nil, err
	}
	type pkg struct {
		ImportPath, Dir                    string
		IgnoredGoFiles                     []string
		Imports, TestImports, XTestImports []string
		Module                             *struct{ Path string }
		DepOnly                            bool
	}
	pairs, ignores := map[string]bool{}, map[string]map[string]bool{}
	for _, goos := range []string{"darwin", "linux", "windows"} {
		for dir, module := range all {
			data, err := output(filepath.Join(checkout, path.Clean(dir)), append(env, "GOOS="+goos), "go", "list", "-e", "-deps", "-test", "-json", "./...")
			if err != nil {
				return nil, nil, err
			}
			var listed []pkg
			modules := map[string]string{}
			for dec := json.NewDecoder(bytes.NewReader(data)); ; {
				var p pkg
				if err := dec.Decode(&p); errors.Is(err, io.EOF) {
					break
				} else if err != nil {
					return nil, nil, err
				}
				if p.Module != nil {
					modules[p.ImportPath] = p.Module.Path
				}
				listed = append(listed, p)
			}
			for _, p := range listed {
				if p.DepOnly || p.Module == nil || p.Module.Path != module {
					continue
				}
				for _, file := range p.IgnoredGoFiles {
					rel, err := filepath.Rel(filepath.Join(checkout, filepath.FromSlash(dir)), filepath.Join(p.Dir, file))
					if err != nil {
						return nil, nil, err
					}
					key := dir + " " + filepath.ToSlash(rel)
					if ignores[key] == nil {
						ignores[key] = map[string]bool{}
					}
					ignores[key][goos] = true
				}
				for _, imp := range slices.Concat(p.Imports, p.TestImports, p.XTestImports) {
					imp, _, _ = strings.Cut(imp, " ")
					if to := modules[imp]; to != "" && to != module && slices.Contains(slices.Collect(maps.Values(all)), to) {
						pairs[dir+" "+to] = true
					}
				}
			}
		}
	}
	ignored := map[string]bool{}
	for key, systems := range ignores {
		ignored[key] = len(systems) == 3
	}
	return pairs, ignored, nil
}

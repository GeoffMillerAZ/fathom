// Command lp2-49b records, for every package URL the dependency reader emits,
// the name and version the ecosystem's own tool gives at the import site.
package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const (
	agree    = "agree"
	disagree = "disagree"
	unread   = "unread"

	minPairs    = 100
	minSubjects = 3
)

var ecosystems = []string{"go", "npm", "cargo"}

type subject struct {
	Name       string `json:"subject"`
	Repository string `json:"repository"`
	Revision   string `json:"revision"`
}

// site is one URL at one importing package, at its first file and line. Native
// is null when the tool did not read the site, and Reason then says why. An
// empty list means the tool read the package and lists no such dependency.
type site struct {
	Subject string   `json:"subject"`
	File    string   `json:"file"`
	Line    int      `json:"line"`
	To      string   `json:"to"`
	Version string   `json:"version"`
	URL     string   `json:"url"`
	Native  []string `json:"native"`
	Reason  string   `json:"reason,omitempty"`
}

type share struct {
	Subject  string `json:"subject"`
	To       string `json:"ecosystem"`
	External int    `json:"external"`
	WithURL  int    `json:"with_url"`
}

// read is one distinct reader output of a subject beside one native answer. It
// keeps the first position that holds both and counts the sites that do.
type read struct {
	site
	Sites int `json:"sites"`
}

type record struct {
	Tools  map[string]string `json:"tools"`
	Shares []share           `json:"shares"`
	Reads  []read            `json:"reads"`
}

// add folds answered sites into reads.
func (rec *record) add(sites []site) {
	at := map[string]int{}
	for _, s := range sites {
		key := s
		key.File, key.Line = "", 0
		k := line(key)
		i, ok := at[k]
		if !ok {
			i = len(rec.Reads)
			at[k] = i
			rec.Reads = append(rec.Reads, read{site: s})
		}
		rec.Reads[i].Sites++
	}
}

func splitURL(u string) (kind, name, version string) {
	u, _, _ = strings.Cut(strings.TrimPrefix(u, "pkg:"), "#")
	kind, u, _ = strings.Cut(u, "/")
	name, version, _ = strings.Cut(u, "@")
	name, _ = url.PathUnescape(name)
	version, _ = url.PathUnescape(version)
	return kind, name, version
}

// classify compares a URL with the native answers. The npm URL folds the case
// of a name, so npm names compare without case.
func classify(u string, native []string) string {
	if native == nil {
		return unread
	}
	kind, name, version := splitURL(u)
	if len(native) != 1 {
		return disagree
	}
	at := strings.LastIndex(native[0], "@")
	if at < 0 || native[0][at+1:] != version {
		return disagree
	}
	if got := native[0][:at]; got == name || kind == "npm" && strings.EqualFold(got, name) {
		return agree
	}
	return disagree
}

// grade reads the verdict, the published tables and the ecosystems below the
// bar from a record.
func grade(rec record) (verdict, table string, unmet []string) {
	var b strings.Builder
	b.WriteString("| Ecosystem | Sites | Agree | Disagree | Unread | Agreed pairs | Subjects | Bar |\n|---|---|---|---|---|---|---|---|\n")
	met := 0
	for _, eco := range ecosystems {
		count := map[string]int{}
		pairs, subjects := map[string]bool{}, map[string]bool{}
		for _, r := range rec.Reads {
			if !strings.HasPrefix(r.To, eco+":") {
				continue
			}
			got := classify(r.URL, r.Native)
			count[got] += r.Sites
			if got == agree {
				_, name, version := splitURL(r.URL)
				pairs[name+"@"+version], subjects[r.Subject] = true, true
			}
		}
		total := count[agree] + count[disagree] + count[unread]
		bar := "not met"
		if count[disagree] == 0 && len(pairs) >= minPairs && len(subjects) >= minSubjects {
			bar = "met"
			met++
		} else {
			unmet = append(unmet, eco)
		}
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d | %d | %d | %s |\n",
			eco, total, count[agree], count[disagree], count[unread], len(pairs), len(subjects), bar)
	}
	b.WriteString("\n| Ecosystem | External edges | With a URL | Share |\n|---|---|---|---|\n")
	for _, eco := range ecosystems {
		external, with := 0, 0
		for _, s := range rec.Shares {
			if s.To == eco {
				external, with = external+s.External, with+s.WithURL
			}
		}
		percent := "unknown, no external edge"
		if external > 0 {
			percent = fmt.Sprintf("%.1f%%", 100*float64(with)/float64(external))
		}
		fmt.Fprintf(&b, "| %s | %d | %d | %s |\n", eco, external, with, percent)
	}
	if met >= 2 {
		return "PASS", b.String(), unmet
	}
	return "FAIL", b.String(), unmet
}

func main() {
	reader := flag.String("fathom-lang", "", "fathom-lang binary")
	checkouts := flag.String("checkouts", "", "directory with one Git checkout per subject")
	scratch := flag.String("scratch", "", "empty directory for copies the native tools may write")
	cargo := flag.String("cargo", "cargo", "cargo binary")
	flag.Parse()
	if err := run(*reader, *checkouts, *scratch, *cargo); err != nil {
		fmt.Fprintln(os.Stderr, "lp2-49b:", err)
		os.Exit(1)
	}
}

func output(dir string, env []string, name string, args ...string) ([]byte, error) {
	var out, errs bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = dir, append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		return out.Bytes(), fmt.Errorf("%s %s: %w: %s", filepath.Base(name), args[0], err, errs.String())
	}
	return out.Bytes(), nil
}

// nearest returns the closest directory at or above dir that holds name.
func nearest(root, dir, name string) (string, bool) {
	for {
		if _, err := os.Stat(filepath.Join(root, dir, name)); err == nil {
			return dir, true
		}
		if dir == "." {
			return "", false
		}
		dir = path.Dir(dir)
	}
}

func run(reader, checkouts, scratch, cargo string) error {
	data, err := os.ReadFile("subjects.json")
	if err != nil {
		return err
	}
	var subjects []subject
	if err := json.Unmarshal(data, &subjects); err != nil {
		return err
	}
	rec := record{Tools: map[string]string{}}
	var answered []site
	for tool, args := range map[string][]string{"go": {"go", "version"}, "npm": {"npm", "--version"}, "cargo": {cargo, "--version"}} {
		out, err := output("", nil, args[0], args[1:]...)
		if err != nil {
			return err
		}
		rec.Tools[tool] = strings.TrimSpace(string(out))
	}
	for _, s := range subjects {
		root, err := filepath.Abs(filepath.Join(checkouts, s.Name))
		if err != nil {
			return err
		}
		head, err := output(root, nil, "git", "rev-parse", "HEAD")
		if err != nil || strings.TrimSpace(string(head)) != s.Revision {
			return fmt.Errorf("%s is not at its pin: %w", s.Name, err)
		}
		sites, shares, err := readSubject(reader, root, s.Name)
		if err != nil {
			return err
		}
		// The tools run in a copy, so an install never touches the read tree.
		copied := filepath.Join(scratch, s.Name)
		if _, err := output("", nil, "cp", "-R", root, copied); err != nil {
			return err
		}
		if copied, err = filepath.EvalSymlinks(copied); err != nil {
			return err
		}
		native := natives{root: copied, cargo: cargo, loaded: map[string]*loaded{}}
		for i := range sites {
			native.answer(&sites[i])
		}
		answered = append(answered, sites...)
		rec.Shares = append(rec.Shares, shares...)
		fmt.Fprintln(os.Stderr, s.Name, len(sites))
	}
	rec.add(answered)
	return write(rec)
}

func line(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func lines[T any](rows []T) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = line(row)
	}
	return out
}

func write(rec record) error {
	var b bytes.Buffer
	list := func(key string, rows []string) {
		fmt.Fprintf(&b, "  %q: [\n    %s\n  ]", key, strings.Join(rows, ",\n    "))
	}
	fmt.Fprintf(&b, "{\n  \"tools\": %s,\n", line(rec.Tools))
	list("shares", lines(rec.Shares))
	b.WriteString(",\n")
	list("reads", lines(rec.Reads))
	b.WriteString("\n}\n")
	// The rows pass the data file limit as text. The gzip header holds no time
	// or name, so a rerun is byte-equal.
	var packed bytes.Buffer
	z := gzip.NewWriter(&packed)
	if _, err := z.Write(b.Bytes()); err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	return os.WriteFile("record.json.gz", packed.Bytes(), 0o644)
}

// readSubject runs the dependency reader over every tracked source file.
func readSubject(reader, root, name string) ([]site, []share, error) {
	tracked, err := output(root, nil, "git", "ls-files", "-z")
	if err != nil {
		return nil, nil, err
	}
	var files []string
	for _, f := range strings.Split(string(tracked), "\x00") {
		switch path.Ext(f) {
		case ".go", ".rs", ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts":
			files = append(files, f)
		}
	}
	found := map[string]site{}
	counts := map[string]*share{}
	for chunk := range slices.Chunk(files, 50) {
		out, err := output("", nil, reader, append([]string{"deps", "-root", root}, chunk...)...)
		var exit *exec.ExitError
		if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
			return nil, nil, err
		}
		var doc struct {
			Files []struct {
				Edges []struct {
					From, To, Resolution, Version string
					Line                          int
					URL                           string `json:"package_url"`
				}
			}
		}
		if err := json.Unmarshal(out, &doc); err != nil {
			return nil, nil, err
		}
		for _, file := range doc.Files {
			for _, e := range file.Edges {
				eco, _, _ := strings.Cut(e.To, ":")
				if e.Resolution != "external" || !slices.Contains(ecosystems, eco) {
					continue
				}
				if counts[eco] == nil {
					counts[eco] = &share{Subject: name, To: eco}
				}
				counts[eco].External++
				if e.URL == "" {
					continue
				}
				counts[eco].WithURL++
				next := site{Subject: name, File: e.From, Line: e.Line, To: e.To, Version: e.Version, URL: e.URL}
				key := path.Dir(e.From) + "\x00" + e.URL
				if old, ok := found[key]; !ok || next.File < old.File || next.File == old.File && next.Line < old.Line {
					found[key] = next
				}
			}
		}
	}
	var sites []site
	for _, key := range slices.Sorted(maps.Keys(found)) {
		sites = append(sites, found[key])
	}
	var shares []share
	for _, eco := range slices.Sorted(maps.Keys(counts)) {
		shares = append(shares, *counts[eco])
	}
	return sites, shares, nil
}

// natives answers sites of one subject from the ecosystem tools, loading each
// module or workspace once.
type natives struct {
	root, cargo string
	loaded      map[string]*loaded
}

type loaded struct {
	reason string
	goList []goListing
	npm    *npmNode
	meta   cargoMeta
}

func (n *natives) answer(s *site) {
	eco, _, _ := strings.Cut(s.To, ":")
	switch eco {
	case "go":
		n.goAnswer(s)
	case "npm":
		n.npmAnswer(s)
	case "cargo":
		n.cargoAnswer(s)
	}
}

func (n *natives) load(key string, read func(*loaded) error) *loaded {
	l := n.loaded[key]
	if l == nil {
		l = &loaded{}
		if err := read(l); err != nil {
			// The record holds no tool output, so the message stays here.
			fmt.Fprintln(os.Stderr, key, err)
			l.reason = "tool-failed"
		}
		n.loaded[key] = l
	}
	return l
}

type goPackage struct {
	ImportPath, Dir                    string
	GoFiles, CgoFiles                  []string
	TestGoFiles, XTestGoFiles          []string
	Imports, TestImports, XTestImports []string
	Module                             *struct {
		Path, Version string
		Replace       *struct{ Path, Version string }
	}
}

type goListing struct {
	byPath map[string]goPackage
	byDir  map[string][]goPackage
}

func (n *natives) goAnswer(s *site) {
	module, ok := nearest(n.root, path.Dir(s.File), "go.mod")
	if !ok {
		s.Reason = "no-module"
		return
	}
	l := n.load("go "+module, func(l *loaded) error {
		for _, goos := range []string{"darwin", "linux", "windows"} {
			out, err := output(filepath.Join(n.root, module), []string{"GOOS=" + goos}, "go", "list", "-e", "-deps", "-test", "-json", "./...")
			if err != nil {
				return err
			}
			listing := goListing{byPath: map[string]goPackage{}, byDir: map[string][]goPackage{}}
			for d := json.NewDecoder(bytes.NewReader(out)); ; {
				var p goPackage
				if err := d.Decode(&p); err == io.EOF {
					break
				} else if err != nil {
					return err
				}
				p.ImportPath, _, _ = strings.Cut(p.ImportPath, " ")
				if p.Module != nil {
					listing.byPath[p.ImportPath] = p
				}
				listing.byDir[p.Dir] = append(listing.byDir[p.Dir], p)
			}
			l.goList = append(l.goList, listing)
		}
		return nil
	})
	if l.reason != "" {
		s.Reason = l.reason
		return
	}
	operand := strings.TrimPrefix(s.To, "go:")
	_, imported, _ := strings.Cut(operand, "+")
	base := path.Base(s.File)
	read := false
	answers := map[string]bool{}
	for _, listing := range l.goList {
		for _, p := range listing.byDir[filepath.Join(n.root, path.Dir(s.File))] {
			if !slices.Contains(slices.Concat(p.GoFiles, p.CgoFiles, p.TestGoFiles, p.XTestGoFiles), base) {
				continue
			}
			read = true
			if !slices.Contains(slices.Concat(p.Imports, p.TestImports, p.XTestImports), imported) {
				continue
			}
			if m := listing.byPath[imported].Module; m != nil {
				name, version := m.Path, m.Version
				if m.Replace != nil {
					name, version = m.Replace.Path, m.Replace.Version
				}
				answers[name+"@"+version] = true
			}
		}
	}
	switch {
	case !read:
		s.Reason = "file-outside-build"
	default:
		s.Native = append([]string{}, slices.Sorted(maps.Keys(answers))...)
	}
}

type npmNode struct {
	Name, Version, Path, Resolved string
	Dependencies                  map[string]*npmNode
}

// find returns the listed node installed at dir.
func (node *npmNode) find(dir string) *npmNode {
	if node == nil {
		return nil
	}
	if node.Path == dir {
		return node
	}
	// npm lists a workspace under node_modules, while the source file
	// lives under the workspace directory. Require the installed link to
	// resolve to that directory, not just a matching name or manifest.
	if strings.HasPrefix(node.Resolved, "file:") {
		installed, err := os.Stat(node.Path)
		if err == nil {
			if owner, err := os.Stat(dir); err == nil && os.SameFile(installed, owner) {
				return node
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(node.Dependencies)) {
		if found := node.Dependencies[name].find(dir); found != nil {
			return found
		}
	}
	return nil
}

func (n *natives) npmAnswer(s *site) {
	owner, ok := nearest(n.root, path.Dir(s.File), "package.json")
	if !ok {
		s.Reason = "no-manifest"
		return
	}
	root, ok := nearest(n.root, owner, "package-lock.json")
	if !ok {
		s.Reason = "no-lockfile"
		return
	}
	l := n.load("npm "+root, func(l *loaded) error {
		dir := filepath.Join(n.root, root)
		if _, err := output(dir, nil, "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"); err != nil {
			return err
		}
		// npm ls exits non-zero on a peer problem and still prints the tree.
		out, err := output(dir, nil, "npm", "ls", "--json", "--all", "--long")
		if jsonErr := json.Unmarshal(out, &l.npm); jsonErr != nil {
			return errors.Join(err, jsonErr)
		}
		return nil
	})
	if l.reason != "" {
		s.Reason = l.reason
		return
	}
	node := l.npm.find(filepath.Join(n.root, owner))
	if node == nil {
		s.Reason = "package-not-listed"
		return
	}
	parts := strings.Split(strings.TrimPrefix(s.To, "npm:"), "/")
	key := parts[0]
	if strings.HasPrefix(key, "@") && len(parts) > 1 {
		key += "/" + parts[1]
	}
	dep := node.Dependencies[key]
	if dep == nil {
		// A deduplicated node can omit its children. Node searches from
		// the importing file, so a nearer install can shadow the root's.
		// Stay within this lockfile's install and use only listed versions.
		for dir := path.Dir(s.File); ; dir = path.Dir(dir) {
			if path.Base(dir) != "node_modules" {
				candidate := filepath.Join(n.root, dir, "node_modules", key)
				dep = l.npm.find(candidate)
				if dep != nil {
					break
				}
				if _, err := os.Lstat(candidate); !os.IsNotExist(err) {
					s.Reason = "dependency-not-listed"
					return
				}
			}
			if dir == root || dir == "." {
				break
			}
		}
	}
	s.Native = []string{}
	if dep != nil && dep.Version != "" {
		name := dep.Name
		if name == "" {
			name = key
		}
		s.Native = append(s.Native, name+"@"+dep.Version)
	}
}

type cargoMeta struct {
	Packages []struct {
		ID, Name, Version string
		ManifestPath      string `json:"manifest_path"`
	}
	Resolve struct {
		Nodes []struct {
			ID   string
			Deps []struct{ Pkg string }
		}
	}
}

func (n *natives) cargoAnswer(s *site) {
	owner, ok := nearest(n.root, path.Dir(s.File), "Cargo.toml")
	if !ok {
		s.Reason = "no-manifest"
		return
	}
	l := n.load("cargo "+owner, func(l *loaded) error {
		out, err := output(filepath.Join(n.root, owner), nil, n.cargo, "metadata", "--locked", "--format-version", "1")
		if err != nil {
			return err
		}
		return json.Unmarshal(out, &l.meta)
	})
	if l.reason != "" {
		s.Reason = l.reason
		return
	}
	manifest := filepath.Join(n.root, owner, "Cargo.toml")
	id := ""
	byID := map[string]string{}
	for _, p := range l.meta.Packages {
		byID[p.ID] = p.Name + "@" + p.Version
		if p.ManifestPath == manifest {
			id = p.ID
		}
	}
	_, name, _ := splitURL(s.URL)
	for _, node := range l.meta.Resolve.Nodes {
		if node.ID != id {
			continue
		}
		answers := map[string]bool{}
		for _, d := range node.Deps {
			if strings.HasPrefix(byID[d.Pkg], name+"@") {
				answers[byID[d.Pkg]] = true
			}
		}
		s.Native = append([]string{}, slices.Sorted(maps.Keys(answers))...)
		return
	}
	s.Reason = "package-not-listed"
}

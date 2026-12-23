// Command lp2-65b records the package and file pairs of `fathom-lang sbom` beside the pairs the ecosystem's own
// tool and parser give for the same files.
package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type subject struct {
	Name      string `json:"subject"`
	Ecosystem string `json:"ecosystem"`
	Revision  string `json:"revision"`
}

// pair is one package, as name@version, at one file.
type pair struct {
	Package string `json:"package"`
	File    string `json:"file"`
}

type row struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	URL  string `json:"url"`
}

type result struct {
	Subject   string   `json:"subject"`
	Ecosystem string   `json:"ecosystem"`
	Revision  string   `json:"revision"`
	Rows      []row    `json:"rows"`
	Read      []string `json:"read"`
	Native    []pair   `json:"native"`
}

func main() {
	reader := flag.String("fathom-lang", "", "fathom-lang binary")
	checkouts := flag.String("checkouts", "", "directory with one Git checkout per subject")
	scratch := flag.String("scratch", "", "empty directory for copies, documents and the typescript install")
	typescript := flag.String("typescript", "", "path of the installed typescript module")
	out := flag.String("out", "record.json.gz", "record to write")
	flag.Parse()
	if err := run(*reader, *checkouts, *scratch, *typescript, *out); err != nil {
		fmt.Fprintln(os.Stderr, "lp2-65b:", err)
		os.Exit(1)
	}
}

func output(dir string, stdin io.Reader, env []string, name string, args ...string) ([]byte, error) {
	var out, errs bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env, cmd.Stdin = dir, append(os.Environ(), env...), stdin
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		return out.Bytes(), fmt.Errorf("%s %s: %w: %s", filepath.Base(name), args[0], err, errs.String())
	}
	return out.Bytes(), nil
}

func run(reader, checkouts, scratch, typescript, out string) error {
	data, err := os.ReadFile("subjects.json")
	if err != nil {
		return err
	}
	var subjects []subject
	if err := json.Unmarshal(data, &subjects); err != nil {
		return err
	}
	docs := filepath.Join(scratch, "docs")
	if err := os.MkdirAll(docs, 0o700); err != nil {
		return err
	}
	var results []result
	for _, s := range subjects {
		checkout, err := filepath.Abs(filepath.Join(checkouts, s.Name))
		if err != nil {
			return err
		}
		head, err := output(checkout, nil, nil, "git", "rev-parse", "HEAD")
		if err != nil {
			return err
		}
		if got := strings.TrimSpace(string(head)); got != s.Revision {
			return fmt.Errorf("%s is at %s, want %s", s.Name, got, s.Revision)
		}
		// A tree with coverage stops exits non-zero and still prints its document.
		doc, runErr := output(".", nil, nil, reader, "sbom", "-root", checkout)
		res := result{Subject: s.Name, Ecosystem: s.Ecosystem, Revision: s.Revision}
		if res.Rows, err = readRows(doc, s.Ecosystem); err != nil {
			return errors.Join(runErr, err)
		}
		if err := os.WriteFile(filepath.Join(docs, s.Name+".json"), doc, 0o600); err != nil {
			return err
		}
		list, err := output(checkout, nil, nil, "git", "ls-files", "-z")
		if err != nil {
			return err
		}
		files := strings.Split(strings.TrimRight(string(list), "\x00"), "\x00")
		work := filepath.Join(scratch, "copy-"+s.Name)
		if _, err := output(".", nil, nil, "cp", "-R", checkout, work); err != nil {
			return err
		}
		if work, err = filepath.EvalSymlinks(work); err != nil {
			return err
		}
		read, native := map[string]bool{}, map[pair]bool{}
		if s.Ecosystem == "go" {
			err = goNative(work, files, read, native)
		} else {
			err = npmNative(work, typescript, files, read, native)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", s.Name, err)
		}
		res.Read = slices.Sorted(maps.Keys(read))
		res.Native = slices.SortedFunc(maps.Keys(native), func(a, b pair) int {
			return strings.Compare(a.Package+"\x00"+a.File, b.Package+"\x00"+b.File)
		})
		results = append(results, res)
		fmt.Fprintf(os.Stderr, "%s: %d rows, %d files read, %d native pairs\n", s.Name, len(res.Rows), len(res.Read), len(res.Native))
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if err := json.NewEncoder(zw).Encode(results); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return os.WriteFile(out, buf.Bytes(), 0o644)
}

// readRows returns the occurrences of the document's package components of one ecosystem.
func readRows(doc []byte, ecosystem string) ([]row, error) {
	var bom struct {
		Components []struct {
			PURL     string `json:"purl"`
			Evidence struct {
				Occurrences []struct {
					Location string `json:"location"`
					Line     int    `json:"line"`
				} `json:"occurrences"`
			} `json:"evidence"`
		} `json:"components"`
	}
	if err := json.Unmarshal(doc, &bom); err != nil {
		return nil, err
	}
	prefix := map[string]string{"go": "pkg:golang/", "npm": "pkg:npm/"}[ecosystem]
	var rows []row
	for _, c := range bom.Components {
		if !strings.HasPrefix(c.PURL, prefix) {
			continue
		}
		if _, err := url.PathUnescape(c.PURL); err != nil {
			return nil, err
		}
		for _, o := range c.Evidence.Occurrences {
			rows = append(rows, row{o.Location, o.Line, c.PURL})
		}
	}
	return rows, nil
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

type goModule struct {
	Path, Version string
	Main          bool
	Replace       *goModule
}

type goPackage struct {
	ImportPath, Dir                              string
	Standard                                     bool
	Module                                       *goModule
	GoFiles, CgoFiles, TestGoFiles, XTestGoFiles []string
	ImportMap                                    map[string]string
}

// goNative joins the modules `go list -deps` gives with the imports go/parser reads in each listed file.
func goNative(root string, files []string, read map[string]bool, native map[pair]bool) error {
	for _, file := range files {
		if path.Base(file) != "go.mod" || strings.Contains("/"+file, "/testdata/") {
			continue
		}
		for _, goos := range []string{"darwin", "linux", "windows"} {
			out, err := output(filepath.Join(root, path.Dir(file)), nil, []string{"GOOS=" + goos, "GOWORK=off", "GOFLAGS=-mod=mod"},
				"go", "list", "-e", "-deps", "-test", "-json", "./...")
			if err != nil {
				return err
			}
			listed := map[string]goPackage{}
			for dec := json.NewDecoder(bytes.NewReader(out)); dec.More(); {
				var p goPackage
				if err := dec.Decode(&p); err != nil {
					return err
				}
				listed[p.ImportPath] = p
			}
			for _, p := range listed {
				if p.Module == nil || !p.Module.Main {
					continue
				}
				for _, name := range slices.Concat(p.GoFiles, p.CgoFiles, p.TestGoFiles, p.XTestGoFiles) {
					rel, err := filepath.Rel(root, filepath.Join(p.Dir, name))
					if err != nil || !filepath.IsLocal(rel) || filepath.IsAbs(name) {
						continue
					}
					src, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, rel), nil, parser.ImportsOnly)
					if err != nil {
						return err
					}
					read[filepath.ToSlash(rel)] = true
					for _, spec := range src.Imports {
						imported, err := strconv.Unquote(spec.Path.Value)
						if err != nil {
							return err
						}
						if mapped := p.ImportMap[imported]; mapped != "" {
							imported = mapped
						}
						dep := listed[imported]
						m := dep.Module
						if dep.Standard || m == nil || m.Main {
							continue
						}
						if m.Replace != nil {
							m = m.Replace
						}
						if m.Version != "" {
							native[pair{m.Path + "@" + m.Version, filepath.ToSlash(rel)}] = true
						}
					}
				}
			}
		}
	}
	return nil
}

type npmNode struct {
	Name, Version, Path string
	Dependencies        map[string]*npmNode
}

// find returns the listed node installed at dir.
func (node *npmNode) find(dir string) *npmNode {
	if node.Path == dir {
		return node
	}
	for _, name := range slices.Sorted(maps.Keys(node.Dependencies)) {
		if found := node.Dependencies[name].find(dir); found != nil {
			return found
		}
	}
	return nil
}

// npmNative joins the dependencies `npm ls` gives with the imports TypeScript reads in each file. A file whose
// package npm did not list is not read.
func npmNative(root, typescript string, files []string, read map[string]bool, native map[pair]bool) error {
	var sources []string
	for _, file := range files {
		switch path.Ext(file) {
		case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts":
			if info, err := os.Lstat(filepath.Join(root, file)); err == nil && info.Mode().IsRegular() {
				sources = append(sources, file)
			}
		}
	}
	script, err := filepath.Abs("lists.js")
	if err != nil {
		return err
	}
	out, err := output(root, strings.NewReader(strings.Join(sources, "\n")), nil, "node", script, typescript)
	if err != nil {
		return err
	}
	var imports map[string][]string
	if err := json.Unmarshal(out, &imports); err != nil {
		return err
	}
	trees := map[string]*npmNode{}
	for _, file := range sources {
		owner, ok := nearest(root, path.Dir(file), "package.json")
		if !ok {
			continue
		}
		lock, ok := nearest(root, owner, "package-lock.json")
		if !ok {
			continue
		}
		tree, listed := trees[lock]
		if !listed {
			dir := filepath.Join(root, lock)
			if _, err := output(dir, nil, nil, "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"); err != nil {
				fmt.Fprintln(os.Stderr, "npm ci refused one lockfile; its files are unread")
			} else {
				// npm ls exits non-zero on a peer problem and still prints the tree.
				out, lsErr := output(dir, nil, nil, "npm", "ls", "--json", "--all", "--long")
				if err := json.Unmarshal(out, &tree); err != nil {
					return errors.Join(lsErr, err)
				}
			}
			trees[lock] = tree
		}
		if tree == nil {
			continue
		}
		node := tree.find(filepath.Join(root, owner))
		if node == nil {
			continue
		}
		read[file] = true
		for _, specifier := range imports[file] {
			if strings.HasPrefix(specifier, ".") || strings.HasPrefix(specifier, "/") || strings.Contains(specifier, ":") {
				continue
			}
			parts := strings.Split(specifier, "/")
			key := parts[0]
			if strings.HasPrefix(key, "@") && len(parts) > 1 {
				key += "/" + parts[1]
			}
			dep := node.Dependencies[key]
			if dep == nil {
				dep = tree.Dependencies[key]
			}
			if dep == nil || dep.Version == "" {
				continue
			}
			name := dep.Name
			if name == "" {
				name = key
			}
			native[pair{name + "@" + dep.Version, file}] = true
		}
	}
	return nil
}

// Command lp2-208 grades view.ReadGoUses against go/types of the standard
// library over every package level declaration of the given checkouts. It
// appends one row per declaration to -out, so a second start goes on from there.
//
//	go run ./calibration/oracles/lang-library/lp2-208 -out rows.jsonl DIR...
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type listed struct {
	ImportPath, Dir, Export, ForTest string
	GoFiles, CgoFiles                []string
	ImportMap                        map[string]string
	Module                           *struct{ Main bool }
}

type declaration struct{ pkg, name string }

type truth struct {
	file string
	refs map[string]bool
}

type row struct {
	Project   string   `json:"project"`
	File      string   `json:"file"`
	Name      string   `json:"name"`
	Refs      int      `json:"refs"`
	Extra     []string `json:"extra,omitempty"`
	Missed    []string `json:"missed,omitempty"`
	Unknown   []string `json:"unknown,omitempty"`
	Unchecked int      `json:"unchecked,omitempty"`
	Error     string   `json:"error,omitempty"`
}

func main() {
	out := flag.String("out", "", "JSON Lines file of rows")
	flag.Parse()
	done := map[[3]string]row{}
	if old, err := os.Open(*out); err == nil {
		lines := bufio.NewScanner(old)
		lines.Buffer(nil, 1<<22)
		for lines.Scan() {
			var r row
			if json.Unmarshal(lines.Bytes(), &r) == nil {
				done[[3]string{r.Project, r.File, r.Name}] = r
			}
		}
		old.Close()
	}
	save, err := os.OpenFile(*out, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		log.Fatal(err)
	}
	defer save.Close()
	start := time.Now()
	for _, dir := range flag.Args() {
		root, err := filepath.Abs(dir)
		if err == nil {
			root, err = filepath.EvalSymlinks(root)
		}
		if err != nil {
			log.Fatal(err)
		}
		grade(root, done, json.NewEncoder(save))
	}
	log.Printf("%d rows in %s", len(done), time.Since(start).Round(time.Second))
}

func grade(root string, done map[[3]string]row, save *json.Encoder) {
	project := filepath.Base(root)
	declared, checked, typeErrors := check(root)
	keys := make([]declaration, 0, len(declared))
	for key := range declared {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b declaration) int { return strings.Compare(a.pkg+"#"+a.name, b.pkg+"#"+b.name) })
	var total row
	for _, key := range keys {
		want := declared[key]
		id := [3]string{project, want.file, key.name}
		r, ok := done[id]
		if !ok {
			r = answer(root, want, key.name, checked)
			r.Project, r.File, r.Name = id[0], id[1], id[2]
			done[id] = r
			if err := save.Encode(r); err != nil {
				log.Fatal(err)
			}
		}
		total.Refs += r.Refs
		total.Unchecked += r.Unchecked
		total.Extra = append(total.Extra, r.Extra...)
		total.Missed = append(total.Missed, r.Missed...)
		total.Unknown = append(total.Unknown, r.Unknown...)
		if r.Error != "" {
			total.Error += r.File + "#" + r.Name + " " + r.Error + "; "
		}
	}
	reasons := map[string]int{}
	for _, unknown := range total.Unknown {
		reasons[unknown[strings.LastIndex(unknown, " ")+1:]]++
	}
	fmt.Printf("%s declarations %d references %d extra %d missed %d unknown %d %v unchecked %d typeErrors %d errors %q\n",
		project, len(keys), total.Refs, len(total.Extra), len(total.Missed), len(total.Unknown), reasons, total.Unchecked, typeErrors, total.Error)
}

func answer(root string, want *truth, name string, checked map[string]bool) row {
	r := row{Refs: len(want.refs)}
	report, err := view.ReadGoUses(context.Background(), os.DirFS(root), want.file, name,
		view.TreeOptions{Workers: 3, Timeout: time.Minute})
	if err != nil {
		r.Error = err.Error()
		return r
	}
	for _, skip := range report.Skipped {
		if skip.Reason != view.SkipUnmeasuredDialect && skip.Reason != "vcs-metadata" && skip.Reason != "not-regular" {
			r.Error = skip.Reason + " " + skip.Path
		}
	}
	got := map[string]bool{}
	for _, file := range report.Files {
		for _, span := range file.Ranges {
			at := fmt.Sprintf("%s:%d", file.Path, span.StartByte)
			got[at] = true
			switch {
			case !checked[file.Path]:
				r.Unchecked++
			case !want.refs[at]:
				r.Extra = append(r.Extra, at)
			}
		}
		for _, unknown := range file.Unknown {
			at := fmt.Sprintf("%s:%d", file.Path, unknown.Range.StartByte)
			got[at] = true
			r.Unknown = append(r.Unknown, at+" "+unknown.Reason)
		}
	}
	for at := range want.refs {
		if !got[at] {
			r.Missed = append(r.Missed, at)
		}
	}
	slices.Sort(r.Missed)
	return r
}

// check type checks every package of every module under root, with its test
// files, against the export data of its imports.
func check(root string) (map[declaration]*truth, map[string]bool, int) {
	var modules []string
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Name() == "go.mod" {
			modules = append(modules, filepath.Dir(name))
		}
		return err
	})
	if err != nil {
		log.Fatal(err)
	}
	declared, checked, typeErrors := map[declaration]*truth{}, map[string]bool{}, 0
	for _, module := range modules {
		command := exec.Command("go", "list", "-e", "-export", "-deps", "-test", "-json", "./...")
		command.Dir, command.Stderr = module, os.Stderr
		data, err := command.Output()
		if err != nil {
			log.Fatal(err)
		}
		var packages []listed
		exports, variants := map[string]string{}, map[string]bool{}
		for decoder := json.NewDecoder(bytes.NewReader(data)); ; {
			var p listed
			if err := decoder.Decode(&p); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				log.Fatal(err)
			}
			packages = append(packages, p)
			exports[p.ImportPath] = p.Export
			if path, _, found := strings.Cut(p.ImportPath, " ["); found && path == p.ForTest {
				variants[path] = true
			}
		}
		for _, p := range packages {
			path, _, variant := strings.Cut(p.ImportPath, " [")
			own := p.Module != nil && p.Module.Main && !strings.HasSuffix(path, ".test")
			if !own || variant && path != p.ForTest && path != p.ForTest+"_test" || !variant && variants[path] {
				continue
			}
			set := token.NewFileSet()
			var files []*ast.File
			for _, name := range append(p.GoFiles, p.CgoFiles...) {
				file, err := parser.ParseFile(set, filepath.Join(p.Dir, name), nil, 0)
				if err != nil {
					log.Fatal(err)
				}
				files = append(files, file)
			}
			config := types.Config{
				Error: func(error) { typeErrors++ },
				Importer: importer.ForCompiler(set, "gc", func(imported string) (io.ReadCloser, error) {
					if mapped := p.ImportMap[imported]; mapped != "" {
						imported = mapped
					}
					return os.Open(exports[imported])
				}),
			}
			info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
			config.Check(path, set, files, info)
			at := func(pos token.Pos) (string, int) {
				place := set.PositionFor(pos, false)
				name, err := filepath.Rel(root, place.Filename)
				if err != nil {
					log.Fatal(err)
				}
				return filepath.ToSlash(name), place.Offset
			}
			for _, file := range files {
				name, _ := at(file.Pos())
				checked[name] = true
			}
			add := func(id *ast.Ident, object types.Object, defines bool) {
				switch object.(type) {
				case *types.Func, *types.TypeName, *types.Var, *types.Const:
				default:
					return
				}
				if object.Pkg() == nil || object.Parent() != object.Pkg().Scope() || object.Name() == "_" || object.Name() == "init" {
					return
				}
				key := declaration{object.Pkg().Path(), object.Name()}
				entry := declared[key]
				if entry == nil {
					entry = &truth{refs: map[string]bool{}}
					declared[key] = entry
				}
				name, offset := at(id.Pos())
				entry.refs[fmt.Sprintf("%s:%d", name, offset)] = true
				if defines {
					entry.file = name
				}
			}
			for id, object := range info.Defs {
				if object != nil {
					add(id, object, true)
				}
			}
			for id, object := range info.Uses {
				add(id, object, false)
			}
		}
	}
	// A declaration with no file here belongs to a dependency.
	for key, entry := range declared {
		if entry.file == "" {
			delete(declared, key)
		}
	}
	return declared, checked, typeErrors
}

// Command lp2-68b asks OPA's partial evaluation which types of input each Rego
// rule body is limited to, and grades fathom-lang's rego.type facts against it.
//
//	go run . -golden DIR               # write the answers for DIR's fixtures
//	go run . -bin FATHOM_LANG -corpus DIR -v
//
// Each body is partially evaluated, alone under its name, with input unknown. In the
// residual, every reference to one type field is then replaced by one type and
// evaluated again. A body is limited to S when exactly the types of S, out of
// the project's own list and one type no project has, leave a residual.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/open-policy-agent/opa/v1/ast"
	"github.com/open-policy-agent/opa/v1/rego"
	"github.com/open-policy-agent/opa/v1/types"
)

const sentinel = "Zz_no_project_type"

type answer struct {
	File    string   `json:"file"`
	Line    int      `json:"line"`
	Verdict string   `json:"verdict"` // limited, open or uncompiled
	Field   string   `json:"field,omitempty"`
	Types   []string `json:"types,omitempty"`
}

type source struct {
	path string
	mod  *ast.Module
}

var typeShape = regexp.MustCompile(`^([A-Z][A-Za-z0-9]{0,62}|[a-z][a-z0-9]*(_[a-z0-9]+)+)$`)

// result.new is a builtin that the Trivy host adds. Declaring it lets OPA
// compile those rules. It has no body, so a residual keeps the call.
func init() {
	ast.RegisterBuiltin(&ast.Builtin{Name: "result.new", Decl: types.NewFunction(types.Args(types.A, types.A), types.A)})
}

func isTest(p string) bool {
	return strings.HasSuffix(p, "_test.rego") || strings.HasSuffix(p, ".test.rego")
}

func load(dir string) ([]source, []string) {
	var out []source
	types := map[string]bool{}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || !strings.HasSuffix(p, ".rego") || isTest(p) {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		var mod *ast.Module
		for _, v := range []ast.RegoVersion{ast.RegoV1, ast.RegoV0} {
			if mod, err = ast.ParseModuleWithOpts(rel, string(src), ast.ParserOptions{RegoVersion: v}); err == nil {
				break
			}
		}
		if err != nil || mod == nil {
			fmt.Fprintln(os.Stderr, "unparsed:", rel)
			return nil
		}
		ast.WalkTerms(mod, func(t *ast.Term) bool {
			if s, ok := t.Value.(ast.String); ok && typeShape.MatchString(string(s)) {
				types[string(s)] = true
			}
			return false
		})
		out = append(out, source{filepath.ToSlash(rel), mod})
		return nil
	})
	list := []string{sentinel}
	for t := range types {
		list = append(list, t)
	}
	sort.Strings(list)
	return out, list
}

// closure is the file, the files of its package in its directory, and the
// files of every package it names, transitively.
func closure(all []source, at int) []int {
	seen := map[int]bool{at: true}
	queue := []int{at}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		var refs []string
		ast.WalkRefs(all[i].mod, func(r ast.Ref) bool {
			refs = append(refs, r.GroundPrefix().String())
			return false
		})
		for j, s := range all {
			if seen[j] {
				continue
			}
			pkg := s.mod.Package.Path.String()
			same := pkg == all[i].mod.Package.Path.String() && filepath.Dir(s.path) == filepath.Dir(all[i].path)
			named := pkg != all[i].mod.Package.Path.String() && slices.ContainsFunc(refs, func(r string) bool { return r == pkg || strings.HasPrefix(r, pkg+".") })
			if same || named {
				seen[j] = true
				queue = append(queue, j)
			}
		}
	}
	var out []int
	for j := range seen {
		out = append(out, j)
	}
	sort.Ints(out)
	return out
}

// unknowns is input and every data document no loaded module defines.
func unknowns(mods []*ast.Module) []string {
	set := map[string]bool{"input": true}
	for _, m := range mods {
		ast.WalkRefs(m, func(r ast.Ref) bool {
			g := r.GroundPrefix()
			if len(g) < 2 || !g[0].Equal(ast.DefaultRootDocument) {
				return false
			}
			for _, o := range mods {
				p := o.Package.Path
				if g.HasPrefix(p) || p.HasPrefix(g) {
					return false
				}
			}
			set[g[:2].String()] = true
			return false
		})
	}
	var out []string
	for u := range set {
		out = append(out, u)
	}
	sort.Strings(out)
	return out
}

func fieldOf(r ast.Ref) string {
	if len(r) == 0 || !r[0].Equal(ast.InputRootDocument) {
		return ""
	}
	var segs []string
	for i, t := range r[1:] {
		s, ok := t.Value.(ast.String)
		switch {
		case i == 1 && len(segs) == 1 && segs[0] == "resource_changes":
			segs = append(segs, "[]")
		case ok:
			segs = append(segs, string(s))
		default:
			return ""
		}
	}
	switch p := strings.Join(segs, "."); p {
	case "kind", "request.kind.kind", "request.object.kind":
		return p
	case "resource_changes.[].type":
		return "resource_changes[].type"
	}
	return ""
}

// substitute puts value wherever x refers to field. A with target names what
// is replaced, so it stays a reference.
func substitute(x any, field, value string) (any, error) {
	targets := map[*ast.With]*ast.Term{}
	ast.WalkExprs(x, func(e *ast.Expr) bool {
		for _, w := range e.With {
			targets[w] = w.Target.Copy()
		}
		return false
	})
	out, err := ast.TransformRefs(x, func(r ast.Ref) (ast.Value, error) {
		if fieldOf(r) == field {
			return ast.String(value), nil
		}
		return r, nil
	})
	for w, t := range targets {
		w.Target = t
	}
	return out, err
}

// elements writes a variable a body binds to one resource change as the
// reference it stands for, so that fieldOf sees the field read through it.
func elements(body ast.Body) {
	bound := map[ast.Var]ast.Ref{}
	for _, e := range body {
		if !e.IsEquality() && !e.IsAssignment() || e.Negated {
			continue
		}
		v, isVar := e.Operand(0).Value.(ast.Var)
		r, isRef := e.Operand(1).Value.(ast.Ref)
		if isVar && isRef && len(r) == 3 && r[0].Equal(ast.InputRootDocument) && r[1].Value.Compare(ast.String("resource_changes")) == 0 {
			bound[v] = r
		}
	}
	if len(bound) == 0 {
		return
	}
	_, _ = ast.TransformRefs(body, func(r ast.Ref) (ast.Value, error) {
		if v, ok := r[0].Value.(ast.Var); ok {
			if to, ok := bound[v]; ok {
				return slices.Concat(to, r[1:]), nil
			}
		}
		return r, nil
	})
}

func evaluate(all []source, at, rule int, list []string) (out answer) {
	out = answer{File: all[at].path, Line: all[at].mod.Rules[rule].Location.Row, Verdict: "open"}
	defer func() {
		if p := recover(); p != nil {
			out.Verdict = "uncompiled"
		}
	}()
	if all[at].mod.Rules[rule].Default {
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var mods []*ast.Module
	var self *ast.Module
	for _, i := range closure(all, at) {
		m := all[i].mod.Copy()
		if i == at {
			self = m
		}
		mods = append(mods, m)
	}
	// The body keeps its name, which other rules refer to, and loses every
	// other body of that name.
	head := self.Rules[rule]
	name := head.Head.Ref().GroundPrefix().String()
	for _, m := range mods {
		if !m.Package.Path.Equal(self.Package.Path) {
			continue
		}
		m.Rules = slices.DeleteFunc(m.Rules, func(r *ast.Rule) bool {
			return r != head && r.Head.Ref().GroundPrefix().String() == name
		})
	}
	mocked := false
	ast.WalkExprs(head, func(e *ast.Expr) bool {
		for _, w := range e.With {
			if r, ok := w.Target.Value.(ast.Ref); ok && fieldOf(r) != "" {
				mocked = true
			}
		}
		return false
	})
	if mocked {
		out.Verdict = "uncompiled"
		return out
	}
	q := self.Package.Path.String() + "." + name
	if head.Head.Key != nil || len(head.Head.Ref()) > len(head.Head.Ref().GroundPrefix()) {
		q += "[x]"
	} else {
		q += " = x"
	}
	unk := unknowns(mods)
	partial := func(opts ...func(*rego.Rego)) (*rego.PartialQueries, error) {
		opts = append(opts, rego.Unknowns(unk), rego.SetRegoVersion(ast.RegoV1))
		return rego.New(opts...).Partial(ctx)
	}
	load := func(ms []*ast.Module) []func(*rego.Rego) {
		var o []func(*rego.Rego)
		for _, m := range ms {
			o = append(o, rego.ParsedModule(m))
		}
		return o
	}
	first, err := partial(append(load(mods), rego.Query(q))...)
	if err != nil {
		out.Verdict = "uncompiled"
		if os.Getenv("LP2_DEBUG") != "" {
			fmt.Fprintln(os.Stderr, out.File, out.Line, err)
		}
		return out
	}
	if os.Getenv("LP2_DEBUG") == "2" {
		fmt.Fprintln(os.Stderr, out.File, out.Line, "RESIDUAL", first.Queries, first.Support)
	}
	for _, b := range first.Queries {
		elements(b)
	}
	// An else chain or a default stays a reference to its rule, so the fields
	// and the elements of the loaded modules count too.
	for _, m := range slices.Concat(mods, first.Support) {
		ast.WalkBodies(m, func(b ast.Body) bool {
			elements(b)
			return false
		})
	}
	fields := map[string]bool{}
	note := func(r ast.Ref) bool {
		if f := fieldOf(r); f != "" {
			fields[f] = true
		}
		return false
	}
	for _, b := range first.Queries {
		ast.WalkRefs(b, note)
	}
	for _, m := range slices.Concat(mods, first.Support) {
		ast.WalkRefs(m, note)
	}
	names := []string{}
	for f := range fields {
		names = append(names, f)
	}
	sort.Strings(names)
	for _, field := range names {
		defined := func(value string) (bool, bool) {
			var support []*ast.Module
			for _, m := range slices.Concat(mods, first.Support) {
				x, err := substitute(m.Copy(), field, value)
				if err != nil {
					return false, false
				}
				support = append(support, x.(*ast.Module))
			}
			for _, b := range first.Queries {
				x, err := substitute(b.Copy(), field, value)
				if err != nil {
					return false, false
				}
				body := x.(ast.Body)
				if len(body) == 0 {
					return true, true
				}
				got, err := partial(append(load(support), rego.ParsedQuery(body))...)
				if err != nil {
					if os.Getenv("LP2_DEBUG") != "" {
						fmt.Fprintln(os.Stderr, out.File, out.Line, err)
					}
					return false, false
				}
				if len(got.Queries) > 0 {
					return true, true
				}
			}
			return false, true
		}
		open, ok := defined(sentinel)
		if !ok {
			out.Verdict = "uncompiled"
		}
		if open || !ok {
			continue
		}
		var types []string
		for _, t := range list {
			if yes, _ := defined(t); yes {
				types = append(types, t)
			}
		}
		if len(types) > 0 {
			out.Verdict, out.Field, out.Types = "limited", field, types
			return out
		}
	}
	return out
}

func answers(dir string) []answer {
	all, list := load(dir)
	out := []answer{}
	for i, s := range all {
		for j, r := range s.mod.Rules {
			if len(r.Head.Args) == 0 {
				out = append(out, evaluate(all, i, j, list))
			}
		}
	}
	return out
}

type claim struct {
	state, field string
	types        []string
	withheld     bool
}

// claims reads the reader's facts of one file, by rule line.
func claims(bin, dir, file string) map[int]*claim {
	raw, err := exec.Command(bin, "extract", "-root", dir, filepath.Join(dir, file)).Output()
	var doc struct {
		Files []struct {
			Result struct {
				Facts []struct {
					Entity, Key, Value string
					Line               int
				}
			}
		}
	}
	if json.Unmarshal(raw, &doc) != nil || len(doc.Files) != 1 {
		fmt.Fprintln(os.Stderr, "no answer:", file, err)
		return nil
	}
	out := map[int]*claim{}
	var cur *claim
	for _, f := range doc.Files[0].Result.Facts {
		key, ok := strings.CutPrefix(f.Key, "rego.type.")
		if !ok {
			continue
		}
		switch {
		case key == "state":
			cur = &claim{state: f.Value}
			out[f.Line] = cur
		case key == "field":
			cur.field = f.Value
		case key == "withheld":
			cur.withheld = true
		case strings.HasPrefix(key, "name."):
			cur.types = append(cur.types, f.Value)
		}
	}
	return out
}

func agrees(c *claim, a answer) bool {
	if a.Verdict != "limited" || c.field != a.Field {
		return false
	}
	for _, t := range c.types {
		if !slices.Contains(a.Types, t) {
			return false
		}
	}
	slices.Sort(c.types)
	return c.withheld || slices.Equal(c.types, a.Types)
}

func main() {
	golden := flag.String("golden", "", "write the answers for the fixtures in this folder")
	bin := flag.String("bin", "", "the fathom-lang binary")
	corpus := flag.String("corpus", "", "a folder of checked-out projects")
	verbose := flag.Bool("v", false, "list the disagreements and the unclaimed limited rules")
	flag.Parse()
	if *golden != "" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", " ")
		_ = enc.Encode(answers(*golden))
		return
	}
	entries, err := os.ReadDir(*corpus)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	var total [6]int
	fmt.Println("project\trules\tlimited\tclaimed\tagree\tclaimed_limited\tuncompiled")
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(*corpus, e.Name())
		var n [6]int
		byFile := map[string]map[int]*claim{}
		for _, a := range answers(dir) {
			if _, ok := byFile[a.File]; !ok {
				byFile[a.File] = claims(*bin, dir, a.File)
			}
			c := byFile[a.File][a.Line]
			n[0]++
			if a.Verdict == "limited" {
				n[1]++
			}
			if a.Verdict == "uncompiled" {
				n[5]++
			}
			switch {
			case c != nil && c.state == "limited":
				n[2]++
				if agrees(c, a) {
					n[3]++
					n[4]++
				} else if *verbose {
					fmt.Fprintf(os.Stderr, "disagree %s/%s:%d %s %s %d/%d\n", e.Name(), a.File, a.Line, a.Verdict, c.field, len(c.types), len(a.Types))
				}
			case a.Verdict == "limited" && *verbose:
				state := "missing"
				if c != nil {
					state = c.state
				}
				fmt.Fprintf(os.Stderr, "unclaimed %s/%s:%d %s\n", e.Name(), a.File, a.Line, state)
			}
		}
		fmt.Printf("%s\t%d\t%d\t%d\t%d\t%d\t%d\n", e.Name(), n[0], n[1], n[2], n[3], n[4], n[5])
		for i := range total {
			total[i] += n[i]
		}
	}
	fmt.Printf("total\t%d\t%d\t%d\t%d\t%d\t%d\n", total[0], total[1], total[2], total[3], total[4], total[5])
}

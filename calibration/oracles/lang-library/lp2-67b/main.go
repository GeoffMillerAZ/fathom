// Command lp2-67b asks terraform validate whether a caller of one module release still validates against the next.
//
//	lp2-67b fetch releases.tsv CORPUS      clone each project and unpack each pinned release pair under CORPUS
//	lp2-67b grade TERRAFORM ROOT PAIRS     write the answers for the pairs "old<TAB>new" of PAIRS, folders under ROOT
//
// Each release is cut to its variable and output blocks, every output value null and every validation block
// dropped, so that no provider is needed. The answers hold folder names, block names and booleans, no value.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/ext/typeexpr"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/hashicorp/terraform-config-inspect/tfconfig"
	"github.com/zclconf/go-cty/cty"
)

type verdict struct {
	Full    bool `json:"full_fails"`
	Minimal bool `json:"minimal_fails"`
}

type change struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Change string `json:"change"`
	verdict
}

type pair struct {
	Old     string `json:"old"`
	New     string `json:"new"`
	Changed bool   `json:"changed"`
	verdict
	Breaking []change `json:"breaking"`
}

// block is one variable or output of a cut release.
type block struct {
	src       []byte // what the cut copy holds
	shape     string // everything a caller can see, no default value
	required  bool
	sensitive bool
	ephemeral bool
	typ       string
}

type module struct{ vars, outputs map[string]block }

func text(a *hclwrite.Attribute) string {
	if a == nil {
		return ""
	}
	return strings.Join(strings.Fields(string(a.Expr().BuildTokens(nil).Bytes())), " ")
}

func cut(dir string) (module, error) {
	m := module{map[string]block{}, map[string]block{}}
	info, diags := tfconfig.LoadModule(dir)
	if diags.HasErrors() {
		return m, fmt.Errorf("inspect: %d diagnostics", len(diags))
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return m, err
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".tf") || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return m, err
		}
		f, diags := hclwrite.ParseConfig(src, e.Name(), hcl.InitialPos)
		if diags.HasErrors() {
			return m, fmt.Errorf("parse %s", e.Name())
		}
		for _, b := range f.Body().Blocks() {
			if len(b.Labels()) != 1 {
				continue
			}
			name, body := b.Labels()[0], b.Body()
			sensitive, ephemeral := text(body.GetAttribute("sensitive")), text(body.GetAttribute("ephemeral"))
			one := block{sensitive: strings.Trim(sensitive, `"`) == "true", ephemeral: ephemeral == "true"}
			switch b.Type() {
			case "variable":
				v := info.Variables[name]
				if v == nil {
					return m, fmt.Errorf("variable %s not inspected", name)
				}
				one.required, one.typ = v.Required, v.Type
				var conditions []string
				for _, inner := range body.Blocks() {
					if inner.Type() == "validation" {
						conditions = append(conditions, text(inner.Body().GetAttribute("condition")))
						body.RemoveBlock(inner)
					}
				}
				slices.Sort(conditions)
				one.shape = fmt.Sprintf("%q %v %q %q %q %q", text(body.GetAttribute("type")), v.Required,
					text(body.GetAttribute("nullable")), sensitive, ephemeral, conditions)
				one.src = b.BuildTokens(nil).Bytes()
				m.vars[name] = one
			case "output":
				one.shape = sensitive + " " + ephemeral
				out := hclwrite.NewBlock("output", []string{name})
				out.Body().SetAttributeValue("value", cty.NullVal(cty.DynamicPseudoType))
				for _, k := range []string{"sensitive", "ephemeral"} {
					if a := body.GetAttribute(k); a != nil {
						out.Body().SetAttributeRaw(k, a.Expr().BuildTokens(nil))
					}
				}
				one.src = out.BuildTokens(nil).Bytes()
				m.outputs[name] = one
			}
		}
	}
	return m, nil
}

func (m module) source() []byte {
	var out []byte
	for _, set := range []map[string]block{m.vars, m.outputs} {
		for _, n := range slices.Sorted(maps.Keys(set)) {
			out = append(append(out, set[n].src...), '\n')
		}
	}
	return out
}

// value is a value of type t.
func value(t cty.Type) cty.Value {
	switch {
	case t == cty.Number:
		return cty.NumberIntVal(1)
	case t == cty.Bool:
		return cty.True
	case t.IsListType(), t.IsSetType():
		return cty.TupleVal([]cty.Value{value(t.ElementType())})
	case t.IsMapType():
		return cty.ObjectVal(map[string]cty.Value{"k": value(t.ElementType())})
	case t.IsObjectType():
		attrs := map[string]cty.Value{}
		for n, a := range t.AttributeTypes() {
			attrs[n] = value(a)
		}
		return cty.ObjectVal(attrs)
	case t.IsTupleType():
		var vs []cty.Value
		for _, e := range t.TupleElementTypes() {
			vs = append(vs, value(e))
		}
		return cty.TupleVal(vs)
	}
	return cty.StringVal("x")
}

func valueOf(typ string) cty.Value {
	if typ == "" {
		return cty.StringVal("x")
	}
	expr, diags := hclsyntax.ParseExpression([]byte(typ), "type", hcl.InitialPos)
	if diags.HasErrors() {
		return cty.StringVal("x")
	}
	t, _, diags := typeexpr.TypeConstraintWithDefaults(expr)
	if diags.HasErrors() {
		return cty.StringVal("x")
	}
	return value(t)
}

// caller writes the root module of a caller generated from old.
func caller(old module, full bool) []byte {
	f := hclwrite.NewEmptyFile()
	call := f.Body().AppendNewBlock("module", []string{"m"}).Body()
	call.SetAttributeValue("source", cty.StringVal("./m"))
	for _, n := range slices.Sorted(maps.Keys(old.vars)) {
		if v := old.vars[n]; full || v.required {
			call.SetAttributeValue(n, valueOf(v.typ))
		}
	}
	if full {
		for _, n := range slices.Sorted(maps.Keys(old.outputs)) {
			o := old.outputs[n]
			if o.ephemeral {
				continue // a root module cannot read it into an output
			}
			out := f.Body().AppendNewBlock("output", []string{"o_" + n}).Body()
			out.SetAttributeTraversal("value", hcl.Traversal{hcl.TraverseRoot{Name: "module"}, hcl.TraverseAttr{Name: "m"}, hcl.TraverseAttr{Name: n}})
			if o.sensitive {
				out.SetAttributeValue("sensitive", cty.True)
			}
		}
	}
	return f.Bytes()
}

func write(path string, b []byte) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		log.Fatal(err)
	}
}

// validates reports whether terraform init and validate accept the root module root with child module m.
func validates(terraform string, root, child []byte) bool {
	dir, err := os.MkdirTemp("", "lp2-67b-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	write(filepath.Join(dir, "main.tf"), root)
	if child != nil {
		write(filepath.Join(dir, "m", "main.tf"), child)
	}
	for _, args := range [][]string{{"init", "-backend=false", "-input=false"}, {"validate"}} {
		cmd := exec.Command(terraform, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CHECKPOINT_DISABLE=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			if _, ok := err.(*exec.ExitError); !ok {
				log.Fatalf("terraform: %v: %s", err, out)
			}
			return false
		}
	}
	return true
}

func ask(terraform string, old module, child []byte) verdict {
	return verdict{!validates(terraform, caller(old, true), child), !validates(terraform, caller(old, false), child)}
}

// compare answers one pair. An error names why the pair cannot be asked.
func compare(terraform, root string, names [2]string) (pair, error) {
	p := pair{Old: names[0], New: names[1], Breaking: []change{}}
	old, err := cut(filepath.Join(root, names[0]))
	if err != nil {
		return p, fmt.Errorf("old: %w", err)
	}
	next, err := cut(filepath.Join(root, names[1]))
	if err != nil {
		return p, fmt.Errorf("new: %w", err)
	}
	shapes := func(m map[string]block) map[string]string {
		out := map[string]string{}
		for n, b := range m {
			out[n] = b.shape
		}
		return out
	}
	p.Changed = !maps.Equal(shapes(old.vars), shapes(next.vars)) || !maps.Equal(shapes(old.outputs), shapes(next.outputs))
	if !p.Changed {
		return p, nil
	}
	// Controls: both cut releases are valid, and the old callers pass against the release they were written for.
	if !validates(terraform, next.source(), nil) {
		return p, fmt.Errorf("new: the cut copy does not validate")
	}
	if v := ask(terraform, old, old.source()); v.Full || v.Minimal {
		return p, fmt.Errorf("old: its own callers do not validate")
	}
	p.verdict = ask(terraform, old, next.source())
	alone := func(kind, name, what string, edit func(module)) {
		one := module{maps.Clone(old.vars), maps.Clone(old.outputs)}
		edit(one)
		p.Breaking = append(p.Breaking, change{kind, name, what, ask(terraform, old, one.source())})
	}
	for _, n := range slices.Sorted(maps.Keys(old.vars)) {
		b, ok := next.vars[n]
		switch {
		case !ok:
			alone("input", n, "removed", func(m module) { delete(m.vars, n) })
		case b.required && !old.vars[n].required:
			alone("input", n, "default-removed", func(m module) {
				f, _ := hclwrite.ParseConfig(m.vars[n].src, "v.tf", hcl.InitialPos)
				f.Body().Blocks()[0].Body().RemoveAttribute("default")
				one := m.vars[n]
				one.src = f.Bytes()
				m.vars[n] = one
			})
		}
	}
	for _, n := range slices.Sorted(maps.Keys(next.vars)) {
		if _, ok := old.vars[n]; !ok && next.vars[n].required {
			alone("input", n, "added-required", func(m module) { m.vars[n] = next.vars[n] })
		}
	}
	for _, n := range slices.Sorted(maps.Keys(old.outputs)) {
		if _, ok := next.outputs[n]; !ok {
			alone("output", n, "removed", func(m module) { delete(m.outputs, n) })
		}
	}
	return p, nil
}

func grade(terraform, root, pairsFile, answers string) {
	f, err := os.Open(pairsFile)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	var names [][2]string
	for s := bufio.NewScanner(f); s.Scan(); {
		old, next, ok := strings.Cut(s.Text(), "\t")
		if !ok {
			log.Fatalf("bad pair line %q", s.Text())
		}
		names = append(names, [2]string{old, next})
	}
	got, errs := make([]pair, len(names)), make([]error, len(names))
	var wg sync.WaitGroup
	slots := make(chan struct{}, runtime.NumCPU())
	for i := range names {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			got[i], errs[i] = compare(terraform, root, names[i])
			<-slots
		}()
	}
	wg.Wait()
	out := []pair{}
	unchanged := 0
	for i, p := range got {
		switch {
		case errs[i] != nil:
			fmt.Fprintf(os.Stderr, "left out %s: %v\n", p.New, errs[i])
		case !p.Changed:
			unchanged++
		default:
			out = append(out, p)
		}
	}
	b, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		log.Fatal(err)
	}
	write(answers, append(b, '\n'))
	fmt.Fprintf(os.Stderr, "pairs %d unchanged %d left out %d written %d\n", len(names), unchanged, len(names)-unchanged-len(out), len(out))
}

func git(out io.Writer, args ...string) {
	cmd := exec.Command("git", args...)
	cmd.Stdout, cmd.Stderr = out, os.Stderr
	if err := cmd.Run(); err != nil {
		log.Fatalf("git %v: %v", args, err)
	}
}

// fetch unpacks both releases of each line of releases ("name, owner/repo, module folder, old tag, old commit,
// new tag, new commit") into CORPUS/name/tag and writes CORPUS/pairs.tsv, one line for each.
func fetch(releases, corpus string) {
	raw, err := os.ReadFile(releases)
	if err != nil {
		log.Fatal(err)
	}
	var pairs strings.Builder
	unpacked := map[string]bool{}
	unpack := func(name, repo, dir, tag, commit string) string {
		at := filepath.Join(name, tag)
		if unpacked[at] {
			return at
		}
		unpacked[at] = true
		clone := filepath.Join(corpus, "git", strings.ReplaceAll(repo, "/", "_"))
		if _, err := os.Stat(clone); err != nil {
			git(os.Stderr, "clone", "-q", "--bare", "https://github.com/"+repo+".git", clone)
		}
		var list strings.Builder
		spec := commit
		if dir != "." {
			spec += ":" + dir
		}
		git(&list, "-C", clone, "ls-tree", "--name-only", spec)
		for _, n := range strings.Fields(list.String()) {
			if !strings.HasSuffix(n, ".tf") {
				continue
			}
			var src strings.Builder
			git(&src, "-C", clone, "cat-file", "blob", commit+":"+strings.TrimPrefix(dir+"/"+n, "./"))
			write(filepath.Join(corpus, at, n), []byte(src.String()))
		}
		return at
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		c := strings.Split(line, "\t")
		if len(c) != 7 {
			log.Fatalf("bad release line %q", line)
		}
		fmt.Fprintf(&pairs, "%s\t%s\n", unpack(c[0], c[1], c[2], c[3], c[4]), unpack(c[0], c[1], c[2], c[5], c[6]))
	}
	write(filepath.Join(corpus, "pairs.tsv"), []byte(pairs.String()))
}

func main() {
	switch {
	case len(os.Args) == 4 && os.Args[1] == "fetch":
		fetch(os.Args[2], os.Args[3])
	case len(os.Args) == 5 && os.Args[1] == "grade":
		grade(os.Args[2], os.Args[3], os.Args[4], filepath.Join(os.Args[3], "terraform.json"))
	default:
		log.Fatal("usage: lp2-67b fetch RELEASES CORPUS | grade TERRAFORM ROOT PAIRS")
	}
}

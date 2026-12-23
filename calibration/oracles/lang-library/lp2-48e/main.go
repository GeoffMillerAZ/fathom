// Command lp2-48e is the native side of LP2-48e. It copies each policy block of a corpus alone into an empty
// root, puts a marker string in place of each plain reference that stands as one resource or principal, and lets
// tofu evaluate it offline. HashiCorp's HCL parser finds the blocks and references. The shape, class and key rules
// are written here apart from the reader's.
//
//	lp2-48e -corpus DIR -mirror DIR -aws VERSION -out FILE SUBJECT...
//
// Bench only.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

type statement struct {
	Effect           string   `json:"effect"`
	ActionElement    string   `json:"actionElement"`
	Actions          []string `json:"actions"`
	ResourceElement  string   `json:"resourceElement"`
	Resources        []string `json:"resources"`
	PrincipalElement string   `json:"principalElement"`
	Principals       []string `json:"principals"`
	Conditions       []string `json:"conditions"`
}

type block struct {
	File       string      `json:"file"`
	Form       string      `json:"form"`
	Start      int         `json:"start"`
	End        int         `json:"end"`
	Evaluated  bool        `json:"evaluated"`
	Markers    int         `json:"markers"`
	Statements []statement `json:"statements"`

	source, output string
}

const markerPrefix = "arn:aws:iam::123456789012:role/fathom-marker-"

// replacer collects the byte ranges of the plain references to mark.
type replacer struct{ at []hcl.Range }

func (r *replacer) one(e hclsyntax.Expression) {
	if _, ok := e.(*hclsyntax.ScopeTraversalExpr); ok {
		r.at = append(r.at, e.Range())
	}
}

// members marks a list's elements, or the expression itself when alone says it may stand for one member.
func (r *replacer) members(e hclsyntax.Expression, alone bool) {
	if t, ok := e.(*hclsyntax.TupleConsExpr); ok {
		for _, it := range t.Exprs {
			r.one(it)
		}
	} else if alone {
		r.one(e)
	}
}

func (r *replacer) apply(src []byte, within hcl.Range) string {
	var b strings.Builder
	last := within.Start.Byte
	slices.SortFunc(r.at, func(a, c hcl.Range) int { return a.Start.Byte - c.Start.Byte })
	for i, at := range r.at {
		b.Write(src[last:at.Start.Byte])
		fmt.Fprintf(&b, "%q", fmt.Sprintf("%s%d", markerPrefix, i))
		last = at.End.Byte
	}
	b.Write(src[last:within.End.Byte])
	return b.String()
}

func keyName(e hclsyntax.Expression) string {
	v, d := e.Value(nil)
	if d.HasErrors() || !v.IsKnown() || v.IsNull() || v.Type() != cty.String {
		return ""
	}
	return v.AsString()
}

func field(o *hclsyntax.ObjectConsExpr, name string) hclsyntax.Expression {
	for _, it := range o.Items {
		if keyName(it.KeyExpr) == name {
			return it.ValueExpr
		}
	}
	return nil
}

// isPolicy reports a written object whose Statement has a member with an Effect, or is computed.
func isPolicy(o *hclsyntax.ObjectConsExpr) bool {
	s := field(o, "Statement")
	if s == nil {
		return false
	}
	list := []hclsyntax.Expression{s}
	if t, ok := s.(*hclsyntax.TupleConsExpr); ok {
		list = t.Exprs
	}
	computed := false
	for _, e := range list {
		m, ok := e.(*hclsyntax.ObjectConsExpr)
		if !ok {
			computed = true
		} else if field(m, "Effect") != nil {
			return true
		}
	}
	return computed
}

// markJSON marks the Resource and Principal members of a written policy object.
func markJSON(r *replacer, o *hclsyntax.ObjectConsExpr) {
	s := field(o, "Statement")
	list := []hclsyntax.Expression{s}
	if t, ok := s.(*hclsyntax.TupleConsExpr); ok {
		list = t.Exprs
	}
	for _, e := range list {
		m, ok := e.(*hclsyntax.ObjectConsExpr)
		if !ok {
			continue
		}
		for _, it := range m.Items {
			switch keyName(it.KeyExpr) {
			case "Resource", "NotResource":
				r.members(it.ValueExpr, true)
			case "Principal", "NotPrincipal":
				if p, ok := it.ValueExpr.(*hclsyntax.ObjectConsExpr); ok {
					for _, v := range p.Items {
						r.members(v.ValueExpr, true)
					}
				}
			}
		}
	}
}

func markData(r *replacer, b *hclsyntax.Body) {
	for _, s := range b.Blocks {
		if s.Type != "statement" {
			continue
		}
		for _, name := range []string{"resources", "not_resources"} {
			if a := s.Body.Attributes[name]; a != nil {
				r.members(a.Expr, false)
			}
		}
		for _, p := range s.Body.Blocks {
			if a := p.Body.Attributes["identifiers"]; a != nil && (p.Type == "principals" || p.Type == "not_principals") {
				r.members(a.Expr, false)
			}
		}
	}
}

// find lists the policy blocks of one file.
func find(file string, src []byte) []*block {
	f, diags := hclsyntax.ParseConfig(src, file, hcl.InitialPos)
	if diags.HasErrors() {
		return nil
	}
	var out []*block
	add := func(form string, rng hcl.Range, r *replacer, source, output string) {
		out = append(out, &block{File: file, Form: form, Start: rng.Start.Line, End: rng.End.Line, Markers: len(r.at), source: source, output: output})
	}
	var body func(b *hclsyntax.Body)
	body = func(b *hclsyntax.Body) {
		for _, a := range b.Attributes {
			_ = hclsyntax.VisitAll(a.Expr, func(n hclsyntax.Node) hcl.Diagnostics {
				r := &replacer{}
				switch x := n.(type) {
				case *hclsyntax.FunctionCallExpr:
					if x.Name != "jsonencode" || len(x.Args) != 1 {
						return nil
					}
					if o, ok := x.Args[0].(*hclsyntax.ObjectConsExpr); ok && isPolicy(o) {
						markJSON(r, o)
						add("jsonencode", x.Range(), r, "", r.apply(src, x.Range()))
					}
				case *hclsyntax.TemplateExpr:
					text := string(src[x.Range().Start.Byte:x.Range().End.Byte])
					if strings.HasPrefix(text, "<<") && strings.Contains(text, "Statement") && (strings.Contains(text, "Effect") || strings.Contains(text, "${")) {
						// A heredoc keeps its closing marker on its own line.
						add("heredoc", x.Range(), r, "", text+"\n")
					}
				}
				return nil
			})
		}
		for _, blk := range b.Blocks {
			if blk.Type == "data" && len(blk.Labels) == 2 && blk.Labels[0] == "aws_iam_policy_document" {
				r := &replacer{}
				markData(r, blk.Body)
				add("data", blk.Range(), r, r.apply(src, blk.Range()), "data.aws_iam_policy_document."+blk.Labels[1]+".json")
			}
			body(blk.Body)
		}
	}
	if b, ok := f.Body.(*hclsyntax.Body); ok {
		body(b)
	}
	return out
}

var (
	actionForm = regexp.MustCompile(`^[A-Za-z0-9-]+:[A-Za-z0-9*?]+$`)
	keyForm    = regexp.MustCompile(`^[A-Za-z0-9-]+:[A-Za-z0-9-]+$`)
)

func list(v any) []any {
	if l, ok := v.([]any); ok {
		return l
	}
	return []any{v}
}

func class(v any) string {
	s, _ := v.(string)
	switch {
	case strings.HasPrefix(s, markerPrefix) && !strings.ContainsAny(s[len(markerPrefix):], "/*$"):
		return "reference"
	case s == "*":
		return "all"
	case strings.ContainsAny(s, "*?") || strings.Contains(s, "${"):
		return "pattern"
	}
	return "exact"
}

func read(m map[string]any) statement {
	var s statement
	s.Effect, _ = m["Effect"].(string)
	for _, e := range []string{"Action", "NotAction"} {
		if v, ok := m[e]; ok {
			s.ActionElement = e
			for _, a := range list(v) {
				t, _ := a.(string)
				switch {
				case t == "*":
					s.Actions = append(s.Actions, "all")
				case actionForm.MatchString(t):
					s.Actions = append(s.Actions, "pattern "+t)
				default:
					s.Actions = append(s.Actions, "withheld")
				}
			}
		}
	}
	for _, e := range []string{"Resource", "NotResource"} {
		if v, ok := m[e]; ok {
			s.ResourceElement = e
			for _, a := range list(v) {
				s.Resources = append(s.Resources, class(a))
			}
		}
	}
	for _, e := range []string{"Principal", "NotPrincipal"} {
		v, ok := m[e]
		if !ok {
			continue
		}
		s.PrincipalElement = e
		if types, ok := v.(map[string]any); ok {
			for t, ids := range types {
				for _, id := range list(ids) {
					s.Principals = append(s.Principals, t+" "+class(id))
				}
			}
		} else {
			s.Principals = append(s.Principals, " "+class(v))
		}
	}
	if c, ok := m["Condition"].(map[string]any); ok {
		for op, keys := range c {
			var out []string
			km, _ := keys.(map[string]any)
			for k := range km {
				name, _, cut := strings.Cut(k, "/")
				text := "withheld"
				if keyForm.MatchString(name) {
					text = "named " + name
					if cut {
						text += " cut"
					}
				}
				out = append(out, text)
			}
			slices.Sort(out)
			s.Conditions = append(s.Conditions, op+": "+strings.Join(out, ", "))
		}
	}
	// One entry is kept per value the provider renders, so repeats of a class are counted.
	for _, l := range [][]string{s.Actions, s.Resources, s.Principals, s.Conditions} {
		slices.Sort(l)
	}
	return s
}

// evaluate writes one block into the root and asks tofu for its document.
func evaluate(dir, header string, b *block) {
	main := header + b.source + "\noutput \"p\" {\n  value = " + b.output + "\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte(main), 0o600); err != nil {
		return
	}
	if _, err := tofu(dir, "plan", "-input=false", "-no-color", "-out=plan"); err != nil {
		return
	}
	shown, err := tofu(dir, "show", "-json", "plan")
	if err != nil {
		return
	}
	var plan struct {
		Planned struct {
			Outputs map[string]struct {
				Value any `json:"value"`
			} `json:"outputs"`
		} `json:"planned_values"`
	}
	if json.Unmarshal(shown, &plan) != nil {
		return
	}
	text, ok := plan.Planned.Outputs["p"].Value.(string)
	var doc map[string]any
	if !ok || json.Unmarshal([]byte(text), &doc) != nil {
		return
	}
	b.Evaluated = true
	b.Statements = []statement{}
	if doc["Statement"] == nil {
		return
	}
	for _, s := range list(doc["Statement"]) {
		if m, ok := s.(map[string]any); ok {
			b.Statements = append(b.Statements, read(m))
		}
	}
}

func tofu(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command(os.Getenv("TOFU"), args...)
	cmd.Dir = dir
	return cmd.Output()
}

func main() {
	corpus := flag.String("corpus", "", "folder that holds the subjects")
	out := flag.String("out", "", "native reading to write")
	aws := flag.String("aws", "", "pinned AWS provider version")
	workers := flag.Int("workers", 6, "roots evaluated at once")
	flag.Parse()
	subjects := flag.Args()
	if len(subjects) == 0 {
		subjects = []string{"."}
	}
	var blocks []*block
	for _, s := range subjects {
		err := filepath.WalkDir(filepath.Join(*corpus, s), func(p string, d fs.DirEntry, err error) error {
			name := filepath.Base(p)
			override := name == "override.tf" || strings.HasSuffix(name, "_override.tf")
			if err != nil || !d.Type().IsRegular() || filepath.Ext(p) != ".tf" || override {
				return err
			}
			src, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(*corpus, p)
			if err != nil {
				return err
			}
			blocks = append(blocks, find(filepath.ToSlash(rel), src)...)
			return nil
		})
		if err != nil {
			fail(err)
		}
	}
	slices.SortStableFunc(blocks, func(a, b *block) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return a.Start - b.Start
	})
	provider := fmt.Sprintf(`terraform {
  required_providers {
    aws = { source = "hashicorp/aws", version = %q }
  }
}
provider "aws" {
  region                      = "us-east-1"
  access_key                  = "fake"
  secret_key                  = "fake"
  skip_credentials_validation = true
  skip_metadata_api_check     = true
  skip_region_validation      = true
  skip_requesting_account_id  = true
}
`, *aws)
	work, err := os.MkdirTemp("", "lp2-48e-roots-")
	if err != nil {
		fail(err)
	}
	defer func() { _ = os.RemoveAll(work) }()
	jobs := make(chan *block)
	var wg sync.WaitGroup
	for i := range *workers {
		// A root with the provider for the data source, and one with nothing for the rest.
		data, plain := filepath.Join(work, fmt.Sprintf("data%d", i)), filepath.Join(work, fmt.Sprintf("plain%d", i))
		for dir, header := range map[string]string{data: provider, plain: ""} {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				fail(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte(header), 0o600); err != nil {
				fail(err)
			}
			if _, err := tofu(dir, "init", "-input=false", "-no-color"); err != nil {
				fail(fmt.Errorf("tofu init: %w", err))
			}
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for b := range jobs {
				switch b.Form {
				case "data":
					evaluate(data, provider, b)
				default:
					c := *b
					c.source = ""
					evaluate(plain, "", &c)
					b.Evaluated, b.Statements = c.Evaluated, c.Statements
				}
			}
		}()
	}
	for _, b := range blocks {
		jobs <- b
	}
	close(jobs)
	wg.Wait()
	enc, err := json.MarshalIndent(blocks, "", " ")
	if err != nil {
		fail(err)
	}
	if err := os.WriteFile(*out, append(enc, '\n'), 0o600); err != nil {
		fail(err)
	}
	fmt.Println("blocks", len(blocks))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

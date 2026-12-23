// Command lp2-55d compares what fathom-lang reads from a Bazel workspace's
// downloads with the syntax tree of the buildtools parser.
//
//	go run . -bin FATHOM_LANG -corpus DIR          grades the subjects under DIR
//	go run . -bin FATHOM_LANG -fixtures DIR -write  records DIR/native.json
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/bazelbuild/buildtools/build"
)

type call struct {
	Line      int    `json:"line"`
	Rule      string `json:"rule"`
	Name      string `json:"name"`
	Integrity string `json:"integrity"`
}

var (
	rules = map[string]bool{"http_archive": false, "http_file": false, "http_jar": false, "git_repository": false, "archive_override": true, "git_override": true}
	safe  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._+~-]{0,127}$`)
)

// selected is the file selection of the bazel dialect.
func selected(p string) bool {
	switch path.Base(p) {
	case "BUILD", "BUILD.bazel", "MODULE.bazel", "WORKSPACE", "WORKSPACE.bazel", "WORKSPACE.bzlmod":
		return true
	}
	return strings.HasSuffix(p, ".bzl")
}

// literal is a written string. None reads as the empty string.
func literal(e build.Expr) (string, bool) {
	for {
		switch v := e.(type) {
		case *build.ParenExpr:
			e = v.X
		case *build.StringExpr:
			return v.Value, true
		case *build.Ident:
			return "", v.Name == "None"
		default:
			return "", false
		}
	}
}

func arguments(c *build.CallExpr) (positional []build.Expr, keywords map[string]build.Expr, splat bool) {
	keywords = map[string]build.Expr{}
	for _, a := range c.List {
		switch v := a.(type) {
		case *build.AssignExpr:
			if id, ok := v.LHS.(*build.Ident); ok {
				keywords[id.Name] = v.RHS
			}
		case *build.UnaryExpr:
			if v.Op == "*" || v.Op == "**" {
				splat = true
				continue
			}
			positional = append(positional, a)
		default:
			positional = append(positional, a)
		}
	}
	return positional, keywords, splat
}

func isIdent(e build.Expr, name string) bool {
	id, ok := e.(*build.Ident)
	return ok && id.Name == name
}

func native(name string, src []byte) ([]call, error) {
	parse := build.ParseBzl
	switch base := path.Base(name); {
	case base == "MODULE.bazel":
		parse = build.ParseModule
	case strings.HasPrefix(base, "WORKSPACE"):
		parse = build.ParseWorkspace
	case strings.HasPrefix(base, "BUILD"):
		parse = build.ParseBuild
	}
	f, err := parse(name, src)
	if err != nil {
		return nil, err
	}
	aliases := map[string]string{}
	bind := func(local, original string) {
		if _, ok := rules[original]; ok {
			aliases[local] = original
		} else if _, ok := rules[local]; ok {
			aliases[local] = ""
		}
	}
	for _, stmt := range f.Stmt {
		if def, ok := stmt.(*build.DefStmt); ok {
			bind(def.Name, "")
		}
	}
	build.Walk(f, func(e build.Expr, _ []build.Expr) {
		switch v := e.(type) {
		case *build.LoadStmt:
			for i := range v.From {
				bind(v.To[i].Name, v.From[i].Name)
			}
		case *build.AssignExpr:
			local, isName := v.LHS.(*build.Ident)
			c, isCall := v.RHS.(*build.CallExpr)
			if isName && isCall && isIdent(c.X, "use_repo_rule") && len(c.List) == 2 {
				if original, ok := literal(c.List[1]); ok {
					bind(local.Name, original)
				}
			}
		}
	})
	rule := func(e build.Expr) string {
		n := ""
		switch v := e.(type) {
		case *build.Ident:
			if original, ok := aliases[v.Name]; ok {
				return original
			}
			n = v.Name
		case *build.DotExpr:
			if isIdent(v.X, "native") {
				n = v.Name
			}
		}
		if _, ok := rules[n]; ok {
			return n
		}
		return ""
	}
	base := path.Base(name)
	module := base == "MODULE.bazel" || strings.HasSuffix(base, ".MODULE.bazel")
	out := []call{}
	build.Walk(f, func(e build.Expr, _ []build.Expr) {
		c, ok := e.(*build.CallExpr)
		if !ok {
			return
		}
		positional, keywords, splat := arguments(c)
		r := rule(c.X)
		if r == "" {
			given, keyword := keywords["repo_rule"]
			if !keyword && len(positional) > 0 {
				given = positional[0]
			}
			_, named := keywords["name"]
			maybe := false
			if id, ok := c.X.(*build.Ident); ok {
				maybe = strings.HasSuffix(id.Name, "maybe")
			}
			if given != nil && (named || splat || maybe) {
				r = rule(given)
			}
		}
		override := rules[r]
		if r == "" || override && !module {
			return
		}
		start, _ := c.Span()
		got := call{Line: start.Line, Rule: r}
		attr := "name"
		if override {
			attr = "module_name"
		}
		if v, ok := keywords[attr]; ok {
			if s, ok := literal(v); ok && safe.MatchString(s) {
				got.Name = s
			}
		}
		pins := []string{"integrity", "sha256"}
		switch r {
		case "git_repository", "git_override":
			pins = []string{"commit"}
		case "archive_override":
			pins = []string{"integrity"}
		}
		written, computed := "", false
		for _, p := range pins {
			v, ok := keywords[p]
			if !ok {
				continue
			}
			s, ok := literal(v)
			if !ok {
				computed = true
			} else if s != "" && written == "" {
				written = p
			}
		}
		switch {
		case written != "":
			got.Integrity = written
		case computed:
			got.Integrity = "expression"
		case splat:
			got.Integrity = "unknown"
		default:
			got.Integrity = "none"
		}
		out = append(out, got)
	})
	slices.SortStableFunc(out, func(a, b call) int { return a.Line - b.Line })
	return out, nil
}

type read struct {
	calls []call
	gap   bool
}

// ours runs extract over the files and keeps the fetch facts.
func ours(bin, root string, names []string) (map[string]read, error) {
	out := map[string]read{}
	for chunk := range slices.Chunk(names, 200) {
		raw, err := exec.Command(bin, append([]string{"extract", "-root", root}, chunk...)...).Output()
		var doc struct {
			Files []struct {
				Path   string `json:"path"`
				Result *struct {
					Facts []struct {
						Key, Value string
						Line       int
					}
					Unresolved []struct{ Edge string }
				} `json:"result"`
			} `json:"files"`
		}
		if jsonErr := json.Unmarshal(raw, &doc); jsonErr != nil {
			return nil, fmt.Errorf("extract: %v %v", err, jsonErr)
		}
		for _, f := range doc.Files {
			var r read
			if f.Result == nil {
				r.gap = true
				out[f.Path] = r
				continue
			}
			for _, fact := range f.Result.Facts {
				rest, ok := strings.CutPrefix(fact.Key, "bazel.fetch.")
				if !ok {
					continue
				}
				index, field, _ := strings.Cut(rest, ".")
				i, err := strconv.Atoi(index)
				if err != nil {
					return nil, err
				}
				for len(r.calls) <= i {
					r.calls = append(r.calls, call{})
				}
				c := &r.calls[i]
				c.Line = fact.Line
				switch field {
				case "rule":
					c.Rule = fact.Value
				case "name":
					c.Name = fact.Value
				case "integrity":
					c.Integrity = fact.Value
				}
			}
			for _, u := range f.Result.Unresolved {
				r.gap = r.gap || u.Edge == "bazel.fetch"
			}
			out[f.Path] = r
		}
	}
	return out, nil
}

func pinned(class string) bool { return class == "sha256" || class == "integrity" || class == "commit" }

type total struct {
	files, refused, calls, bzl, none, expression, unknown, agree, listed      int
	disagree, falsePinned, missed, extra, wrongName, oursUnknown, filesUnread int
}

func grade(bin, root string, t *total, verbose bool) error {
	raw, err := exec.Command("git", "-C", root, "ls-files", "-s", "-z").Output()
	if err != nil {
		return err
	}
	var names []string
	for _, entry := range strings.Split(string(raw), "\x00") {
		meta, p, ok := strings.Cut(entry, "\t")
		// Regular files only: a link is another file's text.
		if ok && strings.HasPrefix(meta, "100") && selected(p) {
			if _, err := os.Stat(filepath.Join(root, p)); err == nil {
				names = append(names, p)
			}
		}
	}
	slices.Sort(names)
	got, err := ours(bin, root, names)
	if err != nil {
		return err
	}
	for _, name := range names {
		src, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			return err
		}
		want, err := native(name, src)
		if err != nil {
			t.refused++
			continue
		}
		t.files++
		have := got[name]
		if have.gap {
			t.filesUnread++
		}
		used := make([]bool, len(have.calls))
		report := func(what string, c, o call) {
			if verbose {
				fmt.Fprintf(os.Stderr, "%s %s/%s: native %+v ours %+v\n", what, filepath.Base(root), name, c, o)
			}
		}
		for _, c := range want {
			t.calls++
			if strings.HasSuffix(name, ".bzl") {
				t.bzl++
			}
			switch c.Integrity {
			case "none":
				t.none++
			case "expression":
				t.expression++
			case "unknown":
				t.unknown++
			}
			i := 0
			for ; i < len(have.calls); i++ {
				if !used[i] && have.calls[i].Line == c.Line && have.calls[i].Rule == c.Rule {
					break
				}
			}
			if i == len(have.calls) {
				t.missed++
				report("missed", c, call{})
				continue
			}
			used[i] = true
			o := have.calls[i]
			t.listed++
			if o.Name != c.Name {
				t.wrongName++
				report("name", c, o)
			}
			switch {
			case o.Integrity == c.Integrity:
				t.agree++
			case o.Integrity == "unknown":
				t.oursUnknown++
				report("unknown", c, o)
			default:
				t.disagree++
				report("class", c, o)
			}
			if pinned(o.Integrity) && !pinned(c.Integrity) {
				t.falsePinned++
			}
		}
		for i, o := range have.calls {
			if !used[i] {
				t.extra++
				report("extra", call{}, o)
			}
		}
	}
	return nil
}

func record(dir string) error {
	out := map[string][]call{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !selected(p) {
			return err
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)], err = native(p, src)
		return err
	})
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "native.json"), append(data, '\n'), 0o644)
}

func main() {
	bin := flag.String("bin", "", "fathom-lang binary")
	corpus := flag.String("corpus", "", "directory of pinned checkouts, one per subject")
	fixtures := flag.String("fixtures", "", "fixture directory")
	write := flag.Bool("write", false, "record the fixtures' native.json")
	verbose := flag.Bool("v", false, "print each difference")
	flag.Parse()
	if *fixtures != "" && *write {
		if err := record(*fixtures); err != nil {
			log.Fatal(err)
		}
		return
	}
	data, err := os.ReadFile("subjects.json")
	if err != nil {
		log.Fatal(err)
	}
	var subjects []struct{ Subject, Repository, Revision string }
	if err := json.Unmarshal(data, &subjects); err != nil {
		log.Fatal(err)
	}
	var t total
	for _, s := range subjects {
		root := filepath.Join(*corpus, s.Subject)
		rev, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
		if err != nil || strings.TrimSpace(string(rev)) != s.Revision {
			log.Fatalf("%s is not at %s", s.Subject, s.Revision)
		}
		before := t
		if err := grade(*bin, root, &t, *verbose); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s calls=%d\n", s.Subject, t.calls-before.calls)
	}
	fmt.Printf("files=%d refused=%d unread=%d\n", t.files, t.refused, t.filesUnread)
	fmt.Printf("calls=%d in_bzl=%d none=%d expression=%d unknown=%d\n", t.calls, t.bzl, t.none, t.expression, t.unknown)
	fmt.Printf("listed=%d agree=%d fathom_unknown=%d disagree=%d false_pinned=%d missed=%d extra=%d name_differs=%d\n",
		t.listed, t.agree, t.oursUnknown, t.disagree, t.falsePinned, t.missed, t.extra, t.wrongName)
	if t.calls < 150 || t.bzl < 60 || t.none < 15 || t.expression < 15 || t.disagree+t.falsePinned+t.missed+t.extra > 0 {
		log.Fatal("FAIL")
	}
	fmt.Println("PASS")
}

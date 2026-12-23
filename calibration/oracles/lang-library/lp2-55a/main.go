// Command lp2-55a grades the script expression facts against actionlint's
// untrusted input check.
//
//	go run . -bin fathom-lang DIR...      grade checkouts
//	go run . -fixtures DIR                write the native verdicts of fixtures
package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/rhysd/actionlint"
	"gopkg.in/yaml.v3"
)

type site struct {
	line    int
	entries string
}

var quoted = regexp.MustCompile(`"([a-z_.*]+)"`)

// untrusted runs actionlint's own checker over one parsed expression.
func untrusted(expr actionlint.ExprNode) string {
	checker := actionlint.NewUntrustedInputChecker(actionlint.BuiltinUntrustedInputs)
	checker.Init()
	actionlint.VisitExprNode(expr, func(node, _ actionlint.ExprNode, entering bool) {
		if entering {
			checker.OnVisitNodeEnter(node)
		} else {
			checker.OnVisitNodeLeave(node)
		}
	})
	checker.OnVisitEnd()
	var entries []string
	for _, err := range checker.Errs() {
		// The list entries are the quoted words before the advice.
		head, _, _ := strings.Cut(err.Message, ". avoid")
		for _, m := range quoted.FindAllStringSubmatch(head, -1) {
			entries = append(entries, m[1])
		}
	}
	slices.Sort(entries)
	return strings.Join(slices.Compact(entries), ",")
}

// script lists the expressions of one scalar. The line is exact for literal
// and one-line scalars. It is -1 where the folded value loses it.
func script(value string, node *yaml.Node, lines []string) []site {
	var sites []site
	literal := node != nil && node.Style&yaml.LiteralStyle != 0
	// A one line scalar is written whole on its own line.
	exact := literal || node != nil && node.Style&yaml.FoldedStyle == 0 && strings.Contains(lines[node.Line-1], value)
	for offset := 0; ; {
		at := strings.Index(value[offset:], "${{")
		if at < 0 {
			return sites
		}
		start := offset + at
		offset = start + 3
		line := -1
		if exact {
			line = node.Line + strings.Count(value[:start], "\n")
			if literal {
				line++
			}
		}
		lexer := actionlint.NewExprLexer(value[offset:])
		expr, err := actionlint.NewExprParser().Parse(lexer)
		if err != nil {
			sites = append(sites, site{line, "?"})
			continue
		}
		sites = append(sites, site{line, untrusted(expr)})
		offset += lexer.Offset()
	}
}

func field(node *yaml.Node, name string) *yaml.Node {
	for node != nil && node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	if node != nil && node.Kind == yaml.MappingNode {
		for i := 0; i < len(node.Content); i += 2 {
			if strings.EqualFold(node.Content[i].Value, name) {
				value := node.Content[i+1]
				for value.Kind == yaml.AliasNode {
					value = value.Alias
				}
				return value
			}
		}
	}
	return nil
}

// scalars maps the position of every scalar, to find the style behind an
// actionlint string.
func scalars(node *yaml.Node, out map[[2]int]*yaml.Node) {
	if node.Kind == yaml.ScalarNode {
		out[[2]int{node.Line, node.Column}] = node
	}
	for _, child := range node.Content {
		scalars(child, out)
	}
}

// workflow reads the scripts actionlint's own workflow parser finds.
func workflow(src []byte, root *yaml.Node) []site {
	lines := strings.Split(string(src), "\n")
	parsed, _ := actionlint.Parse(src)
	if parsed == nil {
		return nil
	}
	nodes := map[[2]int]*yaml.Node{}
	scalars(root, nodes)
	var strs []*actionlint.String
	for _, job := range parsed.Jobs {
		for _, step := range job.Steps {
			switch e := step.Exec.(type) {
			case *actionlint.ExecRun:
				strs = append(strs, e.Run)
			case *actionlint.ExecAction:
				if e.Uses != nil && strings.HasPrefix(e.Uses.Value, "actions/github-script@") {
					if in := e.Inputs["script"]; in != nil {
						strs = append(strs, in.Value)
					}
				}
			}
		}
	}
	var sites []site
	for _, s := range strs {
		if s != nil {
			sites = append(sites, script(s.Value, nodes[[2]int{s.Pos.Line, s.Pos.Col}], lines)...)
		}
	}
	return sites
}

// action reads composite action steps, which actionlint does not lint. Only
// its expression parser and checker are native here.
func action(src []byte, root *yaml.Node) []site {
	lines := strings.Split(string(src), "\n")
	if len(root.Content) != 1 {
		return nil
	}
	steps := field(field(root.Content[0], "runs"), "steps")
	if steps == nil {
		return nil
	}
	var sites []site
	for _, step := range steps.Content {
		run := field(step, "run")
		if run != nil {
			sites = append(sites, script(run.Value, run, lines)...)
		}
		if use := field(step, "uses"); use != nil && strings.HasPrefix(use.Value, "actions/github-script@") {
			if s := field(field(step, "with"), "script"); s != nil {
				sites = append(sites, script(s.Value, s, lines)...)
			}
		}
	}
	return sites
}

// linted counts the untrusted reports of the whole linter on one workflow.
func linted(name string, src []byte) int {
	linter, err := actionlint.NewLinter(io.Discard, &actionlint.LinterOptions{})
	must(err)
	errs, err := linter.Lint(name, src, nil)
	must(err)
	n := 0
	for _, e := range errs {
		if strings.Contains(e.Message, "potentially untrusted") {
			n++
		}
	}
	return n
}

type fact struct {
	Key, Value string
	Line       int
}

func product(bin, root string, names []string) (map[string][]fact, map[string]string) {
	facts, incomplete := map[string][]fact{}, map[string]string{}
	for len(names) > 0 {
		n := min(len(names), 100)
		out, err := exec.Command(bin, append([]string{"extract", "-root", root}, names[:n]...)...).Output()
		must(err)
		var report struct {
			Files []struct {
				Path   string
				Result *struct {
					Incomplete bool
					Skipped    string
					Facts      []fact
				}
			}
		}
		must(json.Unmarshal(out, &report))
		for _, f := range report.Files {
			if f.Result == nil || f.Result.Incomplete {
				incomplete[f.Path] = "incomplete"
			}
			if f.Result == nil {
				continue
			}
			if f.Result.Skipped != "" {
				incomplete[f.Path] = "skipped:" + f.Result.Skipped
			}
			for _, x := range f.Result.Facts {
				if x.Key == "gha.script.expression" {
					facts[f.Path] = append(facts[f.Path], x)
				}
			}
			slices.SortStableFunc(facts[f.Path], func(a, b fact) int { return a.Line - b.Line })
		}
		names = names[n:]
	}
	return facts, incomplete
}

func files(root string) []string {
	var names []string
	must(filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if d != nil && d.Name() == ".git" {
				return fs.SkipDir
			}
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		ext := path.Ext(rel)
		if (ext == ".yml" || ext == ".yaml") && d.Type().IsRegular() &&
			(path.Dir(rel) == ".github/workflows" || strings.TrimSuffix(path.Base(rel), ext) == "action") {
			names = append(names, rel)
		}
		return nil
	}))
	slices.Sort(names)
	return names
}

func native(name string, src []byte) []site {
	var root yaml.Node
	if yaml.Unmarshal(src, &root) != nil {
		return nil
	}
	var sites []site
	if path.Dir(name) == ".github/workflows" {
		sites = workflow(src, &root)
	} else {
		sites = action(src, &root)
	}
	slices.SortStableFunc(sites, func(a, b site) int { return a.line - b.line })
	return sites
}

func entriesOf(value string) string {
	e, found := strings.CutPrefix(value, "untrusted:")
	if !found {
		return ""
	}
	return e
}

// compare pairs the two listings of one file in line order.
func compare(name string, want []site, got []fact) []string {
	if len(want) != len(got) {
		return []string{fmt.Sprintf("%s: native %d expressions, product %d", name, len(want), len(got))}
	}
	var bad []string
	var w, g []string
	folded := slices.ContainsFunc(want, func(s site) bool { return s.line < 0 })
	for i := range want {
		a, b := want[i].entries, entriesOf(got[i].Value)
		if a == "?" {
			a = ""
			if !strings.HasPrefix(got[i].Value, "unknown:") {
				bad = append(bad, fmt.Sprintf("%s:%d: native parse error, product read it", name, got[i].Line))
			}
		}
		if !folded {
			a, b = fmt.Sprintf("%d %s", want[i].line, a), fmt.Sprintf("%d %s", got[i].Line, b)
		}
		w, g = append(w, a), append(g, b)
	}
	slices.Sort(w)
	slices.Sort(g)
	for i := range w {
		if w[i] != g[i] {
			bad = append(bad, fmt.Sprintf("%s: native %q, product %q", name, w[i], g[i]))
		}
	}
	return bad
}

func main() {
	bin := flag.String("bin", "fathom-lang", "built fathom-lang")
	fixtures := flag.String("fixtures", "", "fixture directory")
	flag.Parse()
	if *fixtures != "" {
		writeFixtures(*fixtures)
		return
	}
	failed := false
	var total struct{ untrusted, other, composite, unknown int }
	digest := sha256.New()
	for _, root := range flag.Args() {
		names := files(root)
		got, incomplete := product(*bin, root, names)
		var here struct{ files, untrusted, other, composite, unknown, linter, checker int }
		for _, name := range names {
			src, err := os.ReadFile(filepath.Join(root, name))
			must(err)
			if why := incomplete[name]; strings.HasPrefix(why, "skipped:") {
				fmt.Fprintf(os.Stderr, "%s %s %s\n", why, filepath.Base(root), name)
				continue
			}
			want := native(name, src)
			inWorkflow := path.Dir(name) == ".github/workflows"
			if inWorkflow {
				here.linter += linted(name, src)
			}
			if len(want) == 0 && len(got[name]) == 0 {
				continue
			}
			here.files++
			for _, s := range want {
				if s.entries != "" && s.entries != "?" {
					here.untrusted++
					if inWorkflow {
						here.checker += len(strings.Split(s.entries, ","))
					}
				} else {
					here.other++
				}
				if !inWorkflow {
					here.composite++
				}
			}
			for _, f := range got[name] {
				if strings.HasPrefix(f.Value, "unknown:") {
					here.unknown++
					fmt.Fprintf(os.Stderr, "unknown %s %s:%d %s\n", filepath.Base(root), name, f.Line, f.Value)
				}
				fmt.Fprintf(digest, "%s %s %d %s\n", filepath.Base(root), name, f.Line, f.Value)
			}
			for _, line := range compare(name, want, got[name]) {
				failed = true
				why := incomplete[name]
				fmt.Printf("DIFF %s %s %s\n", filepath.Base(root), line, why)
			}
		}
		head, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
		must(err)
		fmt.Printf("%s %s files=%d untrusted=%d other=%d composite=%d unknown=%d linter_reports=%d checker_reports=%d\n",
			filepath.Base(root), strings.TrimSpace(string(head)), here.files, here.untrusted, here.other, here.composite, here.unknown, here.linter, here.checker)
		total.untrusted += here.untrusted
		total.other += here.other
		total.composite += here.composite
		total.unknown += here.unknown
	}
	fmt.Printf("total untrusted=%d other=%d composite=%d unknown=%d digest=%x\n",
		total.untrusted, total.other, total.composite, total.unknown, digest.Sum(nil))
	if failed || total.untrusted < 60 || total.other < 500 || total.unknown*50 > total.untrusted+total.other {
		fmt.Println("FAIL")
		os.Exit(1)
	}
	fmt.Println("PASS")
}

// writeFixtures records what the linter reports on each hand written fixture.
func writeFixtures(dir string) {
	names, err := filepath.Glob(filepath.Join(dir, "*.yml"))
	must(err)
	slices.Sort(names)
	var out strings.Builder
	for _, name := range names {
		src, err := os.ReadFile(name)
		must(err)
		linter, err := actionlint.NewLinter(io.Discard, &actionlint.LinterOptions{})
		must(err)
		errs, err := linter.Lint(".github/workflows/fixture.yml", src, nil)
		must(err)
		reports := 0
		for _, e := range errs {
			if strings.Contains(e.Message, "potentially untrusted") {
				reports++
			}
		}
		checked := 0
		for _, s := range native(".github/workflows/fixture.yml", src) {
			if s.entries != "" && s.entries != "?" {
				checked += len(strings.Split(s.entries, ","))
				fmt.Fprintf(&out, "%s %d %s\n", filepath.Base(name), s.line, s.entries)
			}
		}
		// An object filter is one report that names several entries.
		if reports > checked || (reports == 0) != (checked == 0) {
			must(fmt.Errorf("%s: linter %d reports, checker %d entries", name, reports, checked))
		}
	}
	must(os.WriteFile(filepath.Join(dir, "actionlint.txt"), []byte(out.String()), 0o644))
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

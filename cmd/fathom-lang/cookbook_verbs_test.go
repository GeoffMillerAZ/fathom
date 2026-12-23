package main

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// cookbookVerbRecipes maps every fathom-lang verb in the usage text to the cookbook recipe that
// TestAgentCookbook runs for it (LX-7). A verb with no entry here and none in cookbookPendingVerbs fails
// TestCookbookCoversEveryVerb, so a verb cannot land without a recipe.
var cookbookVerbRecipes = map[string]string{
	"extract":                "rows",
	"keys":                   "keys",
	"lockfile":               "lockfile",
	"mutants":                "mutants",
	"agent-config":           "agent-config",
	"owners":                 "owners",
	"at":                     "at-line",
	"outline":                "outline",
	"links":                  "links",
	"inventory":              "inventory",
	"find":                   "find",
	"occurrences":            "occurrences",
	"dossier":                "dossier",
	"pack":                   "pack",
	"treedelta":              "treedelta",
	"schema":                 "schema",
	"rows":                   "rows-sql-kit",
	"dialects":               "dialects",
	"capabilities":           "capabilities",
	"resources":              "resources",
	"deps":                   "deps",
	"pathfilters":            "pathfilters",
	"boundaries":             "boundaries",
	"contract":               "catalog-contract",
	"rollup":                 "rollup-dependents",
	"catalog":                "catalog-contract",
	"window":                 "window",
	"delta":                  "delta",
	"facts":                  "facts",
	"sbom":                   "sbom",
	"closure":                "closure",
	"cycles":                 "cycles",
	"paths":                  "paths",
	"review":                 "review",
	"needs":                  "needs",
	"prepare-package-record": "prepare-package-record",
	"annotate":               "annotate-hits",
	"check":                  "check-file",
	"serve":                  "serve",
	"interface":              "interface",
	"callkeys":               "callkeys",
}

// cookbookPendingVerbs names the verbs the plan promises that are in neither the usage text nor the dispatch switch
// of this tree, with the open row each waits on. When the verb reaches either it must move to cookbookVerbRecipes in
// the same change, with a recipe TestAgentCookbook runs: a pending verb that is published fails the guard. facts and
// sbom are verbs of their own (the usage text and the dispatch switch name both), so each has a recipe above and no
// entry here.
var cookbookPendingVerbs = map[string]string{}

var usageVerb = regexp.MustCompile(`(?m)^  fathom-lang ([a-z][a-z0-9-]*)`)

// dispatchCase matches a case line of main.go's verb switch, with one or several quoted names.
var dispatchCase = regexp.MustCompile(`(?m)^\tcase ((?:"[^"]+"(?:, *)?)+):`)
var quotedName = regexp.MustCompile(`"([^"]+)"`)

// dispatchVerbs returns the verbs of main.go's dispatch switch: every quoted name on a case line, so an alias
// list counts, minus the help spellings.
func dispatchVerbs(src string) []string {
	var out []string
	for _, m := range dispatchCase.FindAllStringSubmatch(src, -1) {
		for _, q := range quotedName.FindAllStringSubmatch(m[1], -1) {
			if q[1] == "help" || strings.HasPrefix(q[1], "-") {
				continue
			}
			out = append(out, q[1])
		}
	}
	return out
}

// verbGuardInput is everything the verb coverage guard decides from, so a control can hand it synthetic text.
type verbGuardInput struct {
	Usage       []string                   // verbs in the usage text
	Dispatch    []string                   // verbs in main.go's dispatch switch
	VerbRecipes map[string]string          // verb -> recipe name
	Pending     map[string]string          // verb -> open plan row
	Recipes     map[string]string          // recipe name -> body
	Plan        string                     // the plan text
	Executed    map[string]map[string]bool // recipe name -> verbs the recipe actually ran; nil when the recipes did not run
}

// verbGuardProblems is the coverage rule. A verb in the usage text or the dispatch switch is published, and a
// published verb has a recipe that ran it: the verb is never pending, maps to a recipe the cookbook has and, when
// the recipes ran, that recipe invoked it (Executed, from the wrapper log of TestAgentCookbook). Text in a recipe
// body is never evidence: a comment, an echo or a quoted string runs nothing. A pending verb is one absent from
// both the usage text and the dispatch switch, and waits on a plan row that is still open.
func verbGuardProblems(in verbGuardInput) []string {
	var probs []string
	published := map[string]bool{}
	inUsage := map[string]bool{}
	for _, v := range in.Usage {
		published[v], inUsage[v] = true, true
	}
	inDispatch := map[string]bool{}
	if len(in.Dispatch) == 0 {
		probs = append(probs, "no verb found in main.go's dispatch switch: the dispatch half of the guard reads nothing, so update dispatchCase for the new switch shape")
	}
	for _, v := range in.Dispatch {
		published[v], inDispatch[v] = true, true
		if !inUsage[v] {
			probs = append(probs, fmt.Sprintf("verb %q is dispatched in main.go and missing from the usage text", v))
		}
	}
	for _, v := range in.Usage {
		if len(in.Dispatch) > 0 && !inDispatch[v] {
			probs = append(probs, fmt.Sprintf("verb %q is in the usage text and not dispatched in main.go (or the dispatch reader missed it)", v))
		}
	}
	for v := range published {
		name, mapped := in.VerbRecipes[v]
		pendingRow, pending := in.Pending[v]
		switch {
		case pending:
			probs = append(probs, fmt.Sprintf("verb %q is published (usage text or dispatch) and still pending on %s: move it to cookbookVerbRecipes with a recipe that runs it", v, pendingRow))
		case !mapped:
			probs = append(probs, fmt.Sprintf("verb %q is published and has no cookbook recipe: add a recipe run by TestAgentCookbook", v))
		case in.Recipes[name] == "":
			probs = append(probs, fmt.Sprintf("verb %q maps to recipe %q, which the cookbook does not have", v, name))
		case in.Executed != nil && !in.Executed[name][v]:
			probs = append(probs, fmt.Sprintf("verb %q maps to recipe %q, which never ran `fathom-lang %s` (a mention in a comment, echo or string is not an invocation)", v, name, v))
		}
	}
	for v, row := range in.Pending {
		if !strings.Contains(in.Plan, "- [ ] "+row+" ") {
			probs = append(probs, fmt.Sprintf("pending verb %q waits on %s, which is not an open row in the plan: move it to cookbookVerbRecipes", v, row))
		}
	}
	for v := range in.VerbRecipes {
		if !published[v] {
			probs = append(probs, fmt.Sprintf("cookbookVerbRecipes names %q, which is not published", v))
		}
	}
	sort.Strings(probs)
	return probs
}

// findingsVerbs exit 1 when they report findings, which is their answer and not a failure.
var findingsVerbs = map[string]bool{"boundaries": true, "pathfilters": true}

// executedFromLog reads the wrapper log of TestAgentCookbook, one `RECIPE VERB STATUS HELP` line per invocation, and
// returns recipe -> verbs it ran. Only a real run counts: an exit status of 0 (1 for a findings verb) and no help
// argument. A call that failed, a `-h` call or a call made outside a recipe is not coverage.
func executedFromLog(log string) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(log), "\n") {
		f := strings.Fields(line)
		if len(f) != 4 {
			continue // outside any recipe, or malformed
		}
		recipe, verb, status, help := f[0], f[1], f[2], f[3]
		if help != "0" || !(status == "0" || (status == "1" && findingsVerbs[verb])) {
			continue
		}
		if out[recipe] == nil {
			out[recipe] = map[string]bool{}
		}
		out[recipe][verb] = true
	}
	return out
}

func submatches(re *regexp.Regexp, text string) []string {
	var out []string
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		out = append(out, m[1])
	}
	return out
}

func readMain(t *testing.T) string {
	t.Helper()
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	return string(src)
}

func TestCookbookCoversEveryVerb(t *testing.T) {
	usageVerbs, dispatched := publishedVerbs(readMain(t))
	if len(usageVerbs) == 0 {
		t.Fatal("no verbs found in the usage text")
	}
	plan, err := os.ReadFile("../../docs/plans/library-excellence.md")
	if err != nil {
		t.Fatal(err)
	}
	// Static half: every published verb maps to a recipe the cookbook has. The executed half runs at the end of
	// TestAgentCookbook, which runs the recipes and passes what they invoked.
	for _, p := range verbGuardProblems(verbGuardInput{
		Usage: usageVerbs, Dispatch: dispatched,
		VerbRecipes: cookbookVerbRecipes, Pending: cookbookPendingVerbs, Recipes: parseCookbook(t), Plan: string(plan),
	}) {
		t.Error(p)
	}
}

// synthetic guard inputs for the controls below.
func guardControlInput() verbGuardInput {
	return verbGuardInput{
		Usage:       []string{"schema", "inventory"},
		Dispatch:    []string{"schema", "inventory"},
		VerbRecipes: map[string]string{"schema": "schema", "inventory": "inventory"},
		Pending:     map[string]string{"window": "LX-6"},
		Recipes:     map[string]string{"schema": "fathom-lang schema inventory\n", "inventory": "fathom-lang inventory\n"},
		Plan:        "- [ ] LX-6 window\n",
		Executed:    map[string]map[string]bool{"schema": {"schema": true}, "inventory": {"inventory": true}},
	}
}

// TestCookbookGuardControls: each control drives the guard with a state it must reject, and one with a state it
// must accept. A guard that passes a control below would let a verb ship without an executed recipe.
func TestCookbookGuardControls(t *testing.T) {
	if got := verbGuardProblems(guardControlInput()); len(got) != 0 {
		t.Fatalf("the clean synthetic input must pass, got %v", got)
	}
	cases := []struct {
		name string
		edit func(in *verbGuardInput)
		want string // a substring of a problem naming the verb
	}{
		{"published-verb-still-pending", func(in *verbGuardInput) {
			in.Usage = append(in.Usage, "window")
		}, `"window"`},
		{"dispatched-verb-still-pending", func(in *verbGuardInput) {
			in.Dispatch = append(in.Dispatch, "window")
			in.Usage = append(in.Usage, "window")
		}, `"window"`},
		{"dispatched-verb-not-in-usage", func(in *verbGuardInput) {
			in.Dispatch = append(in.Dispatch, "window")
		}, `"window"`},
		{"published-verb-with-no-recipe-and-no-row", func(in *verbGuardInput) {
			in.Usage = append(in.Usage, "facts")
		}, `"facts"`},
		{"comment-only-mention", func(in *verbGuardInput) {
			in.Usage = append(in.Usage, "window")
			delete(in.Pending, "window")
			in.VerbRecipes["window"] = "schema"
			in.Recipes["schema"] = "# fathom-lang window\nfathom-lang schema inventory\n"
		}, `"window"`},
		{"echo-only-mention", func(in *verbGuardInput) {
			in.Usage = append(in.Usage, "window")
			delete(in.Pending, "window")
			in.VerbRecipes["window"] = "schema"
			in.Recipes["schema"] = "echo fathom-lang window\nfathom-lang schema inventory\n"
		}, `"window"`},
		{"quoted-string-mention", func(in *verbGuardInput) {
			in.Usage = append(in.Usage, "window")
			delete(in.Pending, "window")
			in.VerbRecipes["window"] = "schema"
			in.Recipes["schema"] = "printf '%s\\n' 'fathom-lang window'\nfathom-lang schema inventory\n"
		}, `"window"`},
		{"recipe-never-ran-its-verb", func(in *verbGuardInput) {
			in.Executed["inventory"] = map[string]bool{}
		}, `"inventory"`},
		{"verb-ran-in-a-different-recipe", func(in *verbGuardInput) {
			in.Executed["inventory"] = map[string]bool{}
			in.Executed["schema"]["inventory"] = true
		}, `"inventory"`},
		{"dispatch-reader-found-nothing", func(in *verbGuardInput) {
			in.Dispatch = nil
		}, `dispatch`},
		{"usage-verb-not-dispatched", func(in *verbGuardInput) {
			in.Dispatch = []string{"schema"}
		}, `"inventory"`},
		{"recipes-did-not-run-is-not-a-pass-for-published-pending", func(in *verbGuardInput) {
			in.Executed = nil
			in.Usage = append(in.Usage, "window")
		}, `"window"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := guardControlInput()
			c.edit(&in)
			got := verbGuardProblems(in)
			for _, p := range got {
				if strings.Contains(p, c.want) {
					return
				}
			}
			t.Errorf("the guard accepted a bad state (want a problem naming %s), problems: %v", c.want, got)
		})
	}
}

// TestExecutedLogControls: a call counts only when it ran to a real answer.
func TestExecutedLogControls(t *testing.T) {
	cases := []struct {
		name, log string
		counted   bool
	}{
		{"clean-run", "r window 0 0\n", true},
		{"help-flag-run", "r window 0 1\n", false},
		{"usage-error-run", "r find 2 0\n", false},
		{"failed-run", "r window 1 0\n", false},
		{"findings-verb-exit-1", "r boundaries 1 0\n", true},
		{"findings-verb-exit-2", "r boundaries 2 0\n", false},
		{"call-outside-a-recipe", " window 0 0\n", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var verb string
			if f := strings.Fields(c.log); len(f) >= 2 {
				verb = f[len(f)-3]
			}
			got := false
			for _, vs := range executedFromLog(c.log) {
				got = got || vs[verb]
			}
			if got != c.counted {
				t.Errorf("log %q counted=%v, want %v", c.log, got, c.counted)
			}
		})
	}
}

// TestDispatchVerbsReader: the dispatch reader follows alias lists and hyphenated verbs, so a refactor to those
// shapes cannot silently switch the dispatch half of the guard off.
func TestDispatchVerbsReader(t *testing.T) {
	src := "func run() {\n\tswitch v {\n\tcase \"window\", \"w\":\n\t\tx()\n\tcase \"deps-rows\":\n\tcase \"-h\", \"-help\", \"--help\", \"help\":\n\t}\n}\n"
	got := dispatchVerbs(src)
	sort.Strings(got)
	if want := []string{"deps-rows", "w", "window"}; !reflect.DeepEqual(got, want) {
		t.Errorf("dispatch verbs %v, want %v", got, want)
	}
	if got := submatches(usageVerb, "  fathom-lang deps-rows [-x]\n"); !reflect.DeepEqual(got, []string{"deps-rows"}) {
		t.Errorf("usage verbs %v", got)
	}
}

// numberWords is the cookbook intro's count of jobs.
var numberWords = map[int]string{8: "Eight", 9: "Nine", 10: "Ten", 11: "Eleven", 12: "Twelve", 13: "Thirteen", 14: "Fourteen", 15: "Fifteen", 16: "Sixteen", 17: "Seventeen", 18: "Eighteen", 19: "Nineteen", 20: "Twenty", 21: "Twenty-one", 22: "Twenty-two", 23: "Twenty-three", 24: "Twenty-four", 25: "Twenty-five", 26: "Twenty-six", 27: "Twenty-seven", 28: "Twenty-eight", 29: "Twenty-nine", 30: "Thirty", 31: "Thirty-one", 32: "Thirty-two", 33: "Thirty-three", 34: "Thirty-four", 35: "Thirty-five", 36: "Thirty-six", 37: "Thirty-seven", 38: "Thirty-eight", 39: "Thirty-nine", 40: "Forty", 41: "Forty-one", 42: "Forty-two", 43: "Forty-three", 44: "Forty-four", 45: "Forty-five"}

func TestCookbookIntroCountsItsJobs(t *testing.T) {
	b, err := os.ReadFile(cookbookDoc)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	n := len(regexp.MustCompile(`(?m)^## \d+\. `).FindAllString(text, -1))
	word, ok := numberWords[n]
	if !ok {
		t.Fatalf("%d numbered recipes: extend numberWords", n)
	}
	if !strings.Contains(text, "\n"+word+" jobs a coding agent does") {
		t.Errorf("the intro does not say %q jobs, and the cookbook has %d numbered recipes", word, n)
	}
}

func cookbookDecode(t *testing.T, what, out string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(out), v); err != nil {
		t.Fatalf("%s output is not JSON: %v\n%s", what, err, out)
	}
}

// checkCookbookLinks: recipe 9. The kustomization links the file that exists, cannot place the one that does not,
// and the remote action is unknown, so the answer carries all three statuses.
func checkCookbookLinks(t *testing.T, out string) {
	t.Helper()
	var d struct {
		Links []struct {
			Family string `json:"family"`
			From   struct{ Path string }
			To     *struct{ Path string }
			Status string  `json:"status"`
			Reason *string `json:"reason"`
		} `json:"links"`
		Skipped []struct{ Path, Reason string } `json:"skipped"`
	}
	cookbookDecode(t, "links", out, &d)
	got := map[string]string{}
	for _, l := range d.Links {
		to, reason := "", ""
		if l.To != nil {
			to = l.To.Path
		}
		if l.Reason != nil {
			reason = *l.Reason
		}
		got[l.Family+" "+l.From.Path+" -> "+to+" "+l.Status+" "+reason] = ""
	}
	for _, want := range []string{
		"kustomize deploy/kustomization.yaml -> deploy/deployment.yaml linked ",
		"kustomize deploy/kustomization.yaml ->  unknown target-not-in-tree",
		"github-actions .github/workflows/ci.yml ->  unknown remote",
		"github-actions .github/workflows/ci.yml -> .github/actions/setup/action.yml linked ",
	} {
		if _, ok := got[want]; !ok {
			t.Errorf("links lack %q, have %v", want, got)
		}
	}
	if len(d.Links) != 5 || !onlyGitSkipped(d.Skipped) {
		t.Errorf("links %d, skipped %d, want 5 links and only the .git skip: %s", len(d.Links), len(d.Skipped), out)
	}
}

// checkCookbookLinkOperands: recipe 29. The local action's link carries one
// path operand whose range reads the path inside its quotes; the remote
// steps carry none.
func checkCookbookLinkOperands(t *testing.T, root, out string) {
	t.Helper()
	var d struct {
		Links []struct {
			From     struct{ Path string }
			To       *struct{ Path string }
			Reason   string `json:"reason"`
			Operands []struct {
				Role  string `json:"role"`
				Range *struct {
					Start int `json:"start_byte"`
					End   int `json:"end_byte"`
				} `json:"range"`
				Withheld string `json:"withheld"`
			} `json:"operands"`
		} `json:"links"`
	}
	cookbookDecode(t, "link-operands", out, &d)
	src, err := os.ReadFile(root + "/.github/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	ranged := 0
	for _, l := range d.Links {
		if l.Reason == "remote" {
			if l.Operands != nil {
				t.Errorf("a remote link carries operands: %s", out)
			}
			continue
		}
		if l.To == nil || l.To.Path != ".github/actions/setup/action.yml" || len(l.Operands) != 1 ||
			l.Operands[0].Role != "path" || l.Operands[0].Range == nil {
			t.Fatalf("local action link: %s", out)
		}
		r := l.Operands[0].Range
		if got := string(src[r.Start:r.End]); got != "./.github/actions/setup" || src[r.Start-1] != '\'' || src[r.End] != '\'' {
			t.Errorf("the operand range reads %q", got)
		}
		ranged++
	}
	if ranged != 1 {
		t.Errorf("%d ranged operands, want 1: %s", ranged, out)
	}
}

// checkCookbookInventory: recipe 10.
func checkCookbookInventory(t *testing.T, out string) {
	t.Helper()
	var d struct {
		Inputs []struct {
			Reference string `json:"reference"`
			PinClass  string `json:"pin_class"`
			Source    struct {
				Path string `json:"path"`
				Line int    `json:"line"`
			} `json:"source"`
		} `json:"inputs"`
		Skipped []struct{ Path, Reason string } `json:"skipped"`
	}
	cookbookDecode(t, "inventory", out, &d)
	got := map[string]string{}
	for _, in := range d.Inputs {
		got[in.Reference] = in.PinClass + " " + in.Source.Path
	}
	want := map[string]string{
		"golang:1.22":         "tag Dockerfile",
		"example/web:1.0":     "tag deploy/deployment.yaml",
		"alpine":              "untagged Dockerfile",
		"x/y@refs/heads/main": "branch .github/workflows/ci.yml",
		"actions/checkout@v4": "unknown .github/workflows/ci.yml",
	}
	if !reflect.DeepEqual(got, want) || !onlyGitSkipped(d.Skipped) {
		t.Errorf("inventory %v, skipped %d, want %v", got, len(d.Skipped), want)
	}
}

// checkCookbookTreedelta: recipe 11. The three files the fixture changed after its commit are the only change.
func checkCookbookTreedelta(t *testing.T, out string) {
	t.Helper()
	var d struct {
		Complete  bool `json:"complete"`
		Counts    struct{ Added, Removed, Changed, Moved int }
		Entries   []struct{ Path, Status string }
		Residuals []any `json:"residuals"`
	}
	cookbookDecode(t, "treedelta", out, &d)
	var changed []string
	for _, e := range d.Entries {
		if e.Status != "changed" {
			t.Errorf("unexpected %s entry %s", e.Status, e.Path)
		}
		changed = append(changed, e.Path)
	}
	if !d.Complete || !reflect.DeepEqual(changed, []string{"app.py", "pkg/a.go", "util.py"}) || d.Counts.Changed != 3 ||
		d.Counts.Added+d.Counts.Removed+d.Counts.Moved != 0 || len(d.Residuals) != 0 {
		t.Errorf("treedelta: complete %v, changed %v, counts %+v, residuals %d", d.Complete, changed, d.Counts, len(d.Residuals))
	}
}

// checkCookbookResources: recipe 12.
func checkCookbookResources(t *testing.T, out string) {
	t.Helper()
	var d struct {
		Files []struct {
			Path   string `json:"path"`
			Error  string `json:"error"`
			Result struct {
				Resources []struct {
					Type  string `json:"type"`
					Name  string `json:"name"`
					Attrs []struct{ Path, Class string }
				} `json:"resources"`
				Evidence struct{ Unread []any } `json:"evidence"`
			} `json:"result"`
		} `json:"files"`
	}
	cookbookDecode(t, "resources", out, &d)
	if len(d.Files) != 1 || d.Files[0].Error != "" || len(d.Files[0].Result.Resources) != 1 {
		t.Fatalf("resources: %s", out)
	}
	r := d.Files[0].Result.Resources[0]
	class := map[string]string{}
	for _, a := range r.Attrs {
		class[a.Path] = a.Class
	}
	if r.Type != "aws_s3_bucket" || r.Name != "logs" || !reflect.DeepEqual(class, map[string]string{"bucket": "literal", "acl": "reference"}) ||
		len(d.Files[0].Result.Evidence.Unread) != 0 {
		t.Errorf("resource %s.%s classes %v", r.Type, r.Name, class)
	}
	if strings.Contains(out, "example-logs") {
		t.Errorf("a value was printed without -values")
	}
}

// checkCookbookPathfilters: recipe 13. The workflow filter holds web/index.ts and not web/lib.ts, which it imports.
func checkCookbookPathfilters(t *testing.T, out string) {
	t.Helper()
	var d struct {
		Results []struct {
			Event, Verdict string
			Missed         []string
			Unknowns       []any
		} `json:"results"`
		UnusedPatterns []any `json:"unused_patterns"`
	}
	cookbookDecode(t, "pathfilters", out, &d)
	if len(d.Results) != 1 || d.Results[0].Event != "push" || d.Results[0].Verdict != "missed" ||
		!reflect.DeepEqual(d.Results[0].Missed, []string{"web/lib.ts"}) || len(d.Results[0].Unknowns) != 0 || len(d.UnusedPatterns) != 0 {
		t.Errorf("pathfilters: %s", out)
	}
}

// checkCookbookContract: recipe 14.
func checkCookbookContract(t *testing.T, out string) {
	t.Helper()
	var d struct {
		Contract struct {
			Source           string `json:"source"`
			Version          string `json:"version"`
			Type             string `json:"type"`
			ReplacementFacts string `json:"replacement_facts"`
			Attributes       []struct {
				Path        string  `json:"path"`
				Optional    bool    `json:"optional"`
				Deprecated  bool    `json:"deprecated"`
				Replacement *string `json:"replacement"`
			} `json:"attributes"`
		} `json:"contract"`
	}
	cookbookDecode(t, "contract", out, &d)
	c := d.Contract
	if c.Type != "widget_thing" || c.Version != "1.2.0" || c.ReplacementFacts != "absent" || len(c.Attributes) != 1 ||
		c.Attributes[0].Path != "old" || !c.Attributes[0].Optional || !c.Attributes[0].Deprecated || c.Attributes[0].Replacement != nil {
		t.Errorf("contract: %s", out)
	}
}

type cookbookCapDoc struct {
	Dialects []struct {
		ID           string `json:"id"`
		Level        string `json:"level"`
		Grade        string `json:"grade"`
		Capabilities []struct {
			Name  string `json:"name"`
			State string `json:"state"`
		} `json:"capabilities"`
	} `json:"dialects"`
}

func (d cookbookCapDoc) state(dialect, capability string) string {
	for _, di := range d.Dialects {
		if di.ID == dialect {
			for _, c := range di.Capabilities {
				if c.Name == capability {
					return c.State
				}
			}
		}
	}
	return ""
}

// checkCookbookCapabilities: recipe 15. The matrix uses the five states the recipe names, and Go's read is proven
// while its deps are not.
func checkCookbookCapabilities(t *testing.T, out string) {
	t.Helper()
	var d cookbookCapDoc
	cookbookDecode(t, "capabilities", out, &d)
	states := map[string]bool{}
	for _, di := range d.Dialects {
		for _, c := range di.Capabilities {
			states[c.State] = true
		}
	}
	for s := range states {
		switch s {
		case "proven", "partial", "unmeasured", "ceiling", "not-applicable":
		default:
			t.Errorf("the cookbook does not name capability state %q", s)
		}
	}
	for _, s := range []string{"proven", "partial", "unmeasured", "ceiling"} {
		if !states[s] {
			t.Errorf("no capability is %q: the cookbook describes a state the matrix does not use", s)
		}
	}
	if d.state("go", "read") != "proven" || d.state("go", "deps") != "partial" {
		t.Errorf("go read %q, deps %q", d.state("go", "read"), d.state("go", "deps"))
	}
}

func checkCookbookDialects(t *testing.T, out string) {
	t.Helper()
	var d cookbookCapDoc
	cookbookDecode(t, "dialects", out, &d)
	for _, di := range d.Dialects {
		if di.ID == "go" && di.Level != "" && di.Grade != "" {
			return
		}
	}
	t.Errorf("dialects has no go entry with a level and grade")
}

// checkCookbookSchema: recipe 16. The schema is JSON Schema draft 2020-12 and the inventory output of recipe 10
// validates against it.
func checkCookbookSchema(t *testing.T, root, out string) {
	t.Helper()
	var s struct {
		Schema string `json:"$schema"`
	}
	cookbookDecode(t, "schema", out, &s)
	if !strings.Contains(s.Schema, "2020-12") {
		t.Errorf("schema is not draft 2020-12: %q", s.Schema)
	}
	inv, errOut, code := runIn(root, "fathom-lang", "inventory")
	if code != 0 {
		t.Fatalf("inventory: exit %d: %s", code, errOut)
	}
	if err := schemaChecker(t, "inventory", []byte(out))([]byte(inv)); err != nil {
		t.Errorf("the inventory output does not validate against the schema recipe 16 prints: %v", err)
	}
}

// onlyGitSkipped is true when a run skipped exactly the repository's own .git directory and notes.xyz, the one
// file no dialect reads (unclassified).
func onlyGitSkipped(s []struct{ Path, Reason string }) bool {
	return len(s) == 2 && s[0].Path == ".git" && s[0].Reason == "vcs-metadata" && s[1].Path == "notes.xyz" && s[1].Reason == "unclassified"
}

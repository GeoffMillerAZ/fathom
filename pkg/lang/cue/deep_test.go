package cue_test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/internal/extractor/cuelang"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/cue"
)

// The CUE parser is recursive descent, and Go reports a stack overflow as a
// fatal error that recover cannot catch, so a file nested deep enough inside the
// 2 MiB limit ends the caller's process. Each case runs in a subprocess, so a
// fatal fails the case and not the whole run. The shapes are not only brackets:
// a run of prefix operators, of field labels (`a: a: a:`), and a chain of
// selectors, calls, indexes or binary operators nest the tree one level each,
// and a closing bracket in a comment or a string must not hide any of it.
const deepLimit = 2<<20 - 256

type deepCase struct {
	name string
	src  func() string
}

func rep(s string, n int) string { return strings.Repeat(s, n) }

// lines is head, then as many lines of unit repeated per line as fit in the limit.
func lines(head, unit string, per int) string {
	line := rep(unit, per) + "\n"
	return head + rep(line, (deepLimit-len(head))/len(line))
}

// oneLine is head, then unit repeated to fill the limit on a single line, after
// a head of short lines: the minified-file check reads only the first 64 KiB, so
// a file that opens with blank lines gets through it.
func oneLine(head, unit string) string {
	pad := rep("\n", 66_000)
	return pad + head + rep(unit, (deepLimit-len(pad)-len(head))/len(unit))
}

var deepCases = []deepCase{
	{"brackets", func() string { return "a: " + rep("[\n", deepLimit/2-2) }},
	{"braces", func() string { return "a: " + rep("{\n", deepLimit/2-2) }},
	{"parens", func() string { return "a: " + rep("(\n", deepLimit/2-2) }},
	{"not", func() string { return "a: " + rep("!\n", deepLimit/2-2) }},
	{"minus", func() string { return "a: " + rep("-\n", deepLimit/2-2) }},
	{"labels on one line", func() string { return oneLine("", "a: ") }},
	{"labels on lines", func() string { return rep("a:\n", deepLimit/3) }},
	{"selectors", func() string { return oneLine("a: b", ".a") }},
	{"selectors on lines", func() string { return "a: b.\n" + rep("a.\n", deepLimit/3-2) }},
	{"indexes", func() string { return oneLine("a: b", "[0]") }},
	{"calls", func() string { return oneLine("a: b", "()") }},
	{"binary operators", func() string { return "a: 1 +\n" + rep("1 +\n", deepLimit/4-2) }},
	{"binary operators on a line", func() string { return oneLine("a: 1", " + 1") }},
	{"disjunction", func() string { return "a: 1 |\n" + rep("1 |\n", deepLimit/4-2) }},
	{"interpolations", func() string { return oneLine("a: ", `"\(`) }},
	{"structs on a line", func() string { return oneLine("a: ", "{a: ") }},
	{"brackets on a line", func() string { return oneLine("a: ", "[") }},
	{"a closer in a comment", func() string { return rep("a: [\n// ]\n", deepLimit/10) }},
	{"a closer in a string", func() string { return rep("a: [\n\"]\"\n", deepLimit/9) }},
	{"a stray closer", func() string { return rep("a: [{ ] \n", deepLimit/9) }},
	// The attribute scanner calls itself once per bracket in an attribute and once
	// per `@` that follows another, which no guard that drives that scanner survives
	// (the guard scans a copy in which an @ is an operator), and the parser's error
	// list is searched linearly for each error it adds.
	{"attribute per line", func() string { return rep("@a(\n", deepLimit/4) }},
	{"bare at per line", func() string { return rep("@\n", deepLimit/2) }},
	{"brackets in an attribute", func() string { return "@a(" + rep(rep("(", 200)+"\n", deepLimit/201) }},
	{"attribute with no paren", func() string { return rep("@a\n", deepLimit/3) }},
	{"illegal tokens", func() string { return "a: " + rep("^\n", deepLimit/2) }},
	{"an unmatched interpolation", func() string { return rep("a: \"\\([ )\"\n[\n", deepLimit/14) }},
}

const deepChildEnv = "FATHOM_DEEP_CUE_CASE"

func TestDeepNestingIsRefusedNotFatal(t *testing.T) {
	for _, tc := range deepCases {
		t.Run(tc.name, func(t *testing.T) {
			// A reader that is slow where it should refuse is a failure too. The deadline
			// and the kill count wall time, and a case needs about two seconds of processor
			// time, so a try that ended on either after less than ten was waiting for a
			// processor. It says nothing about the reader and is made again.
			for try := 1; ; try++ {
				out, cpu, late, err := deepTry(tc.name)
				if err == nil {
					return
				}
				if late && cpu < 10*time.Second && try < 8 {
					t.Logf("try %d: the machine was busy, %v of processor time", try, cpu)
					continue
				}
				if len(out) > 1500 {
					out = out[:1500]
				}
				t.Fatalf("the reader did not refuse the nesting: %v, %v of processor time\n%s", err, cpu, out)
			}
		})
	}
}

// deepTry runs one case in its own process for at most two minutes. late says that
// a clock ended it: the read deadline or the two minutes.
func deepTry(name string) (out string, cpu time.Duration, late bool, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestDeepNestingChild$", "-test.count=1")
	cmd.Env = append(os.Environ(), deepChildEnv+"="+name)
	b, err := cmd.CombinedOutput()
	if cmd.ProcessState != nil {
		cpu = cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
	}
	return string(b), cpu, ctx.Err() != nil || strings.Contains(string(b), "skipped ("+lang.SkipDeadline+")"), err
}

// TestDeepNestingChild is one case of the test above, run alone in its own
// process; without the variable it does nothing.
func TestDeepNestingChild(t *testing.T) {
	name := os.Getenv(deepChildEnv)
	if name == "" {
		t.Skip("run by TestDeepNestingIsRefusedNotFatal")
	}
	for _, tc := range deepCases {
		if tc.name != name {
			continue
		}
		r := newReader(t, cue.Option())
		src := tc.src()
		if len(src) > 2<<20 {
			t.Fatalf("the input is %d bytes, over the 2 MiB limit", len(src))
		}
		ok := extract(t, r, "x.cue", cueSrc, "x.cue")
		if ok.Skipped != "" || ok.Incomplete || len(ok.Notes) != 0 {
			t.Fatalf("control: skipped %q incomplete=%v notes=%v", ok.Skipped, ok.Incomplete, ok.Notes)
		}
		got := extract(t, r, "x.cue", src, "x.cue")
		if got.Skipped != "" {
			t.Fatalf("skipped (%s), so no reader was reached", got.Skipped)
		}
		if !got.Incomplete || !strings.Contains(strings.Join(got.Notes, " "), "not read") {
			t.Fatalf("incomplete=%v notes=%v", got.Incomplete, got.Notes)
		}
		return
	}
	t.Fatalf("no case %q", name)
}

// A file that is long but flat reads whole: a closer in a comment or a string,
// a long run of fields, interpolations and a wide disjunction are not nesting.
func TestFlatCUEIsNotRefused(t *testing.T) {
	r := newReader(t, cue.Option())
	var b strings.Builder
	b.WriteString("package p\n\n" + rep("// ]]]]]]]]]]\n", 12_000) + "s: \"x ((((\"\n")
	for i := 0; i < 20_000; i++ {
		b.WriteString("k")
		b.WriteString(strings.Repeat("a", i%7))
		b.WriteString(": [1, 2, {x: \"\\(1)-\\(2)\"}]\n")
	}
	b.WriteString("d: ")
	for i := 0; i < 5_000; i++ {
		b.WriteString("\"v\" |\n")
	}
	b.WriteString("\"w\"\n")
	got := extract(t, r, "p/x.cue", b.String(), "p/x.cue")
	if got.Skipped != "" || got.Incomplete || len(got.Symbols) == 0 {
		t.Fatalf("skipped %q incomplete=%v notes=%v symbols=%d", got.Skipped, got.Incomplete, got.Notes, len(got.Symbols))
	}
}

func init() {
	// The keywords the CUE parser nests on as it does on an operator: a run of one
	// of them on a line is one level each.
	for _, kw := range []string{"if", "else", "for", "in", "let", "try", "fallback", "otherwise", "func"} {
		kw := kw
		deepCases = append(deepCases, deepCase{"keyword " + kw, func() string { return oneLine("a: ", kw+" ") }})
	}
}

// The module file a CUE module declares is read through the parser too, by the
// file resolver, and it is handed the same guard.
func TestModulePathReadIsGuarded(t *testing.T) {
	if got := cuelang.CUEModulePath([]byte(rep("@a(", (2<<20)/3))); got != "" {
		t.Errorf("a file of attributes declares the module %q", got)
	}
	if got := cuelang.CUEModulePath([]byte("module: \"example.com/m@v0\"\nlanguage: version: \"v0.9.0\"\n")); got != "example.com/m" {
		t.Errorf("a real module file reads %q", got)
	}
}

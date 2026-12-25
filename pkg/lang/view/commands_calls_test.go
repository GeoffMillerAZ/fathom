package view_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func callLines(report view.CommandCallsReport) []string {
	var out []string
	for _, c := range report.Calls {
		out = append(out, fmt.Sprintf("%s:%d %s %s %s %s %s", c.File, c.Line, c.Tool, c.Name, c.Dir, c.Status, c.Reason))
	}
	return out
}

// The fixture's steps come from GitHub's workflow parser, its calls from
// mvdan/sh and its command lists from npm, task and make, recorded by
// calibration/oracles/lang-library/lp2-74b/oracle.py record.
func TestCommandCallsAgreeWithShellParser(t *testing.T) {
	src, err := os.ReadFile("testdata/commandcalls.native.json")
	if err != nil {
		t.Fatal(err)
	}
	var native []struct {
		File, Tool, Name string
		Line             int
		Dir, Status      *string
	}
	if err := json.Unmarshal(src, &native); err != nil {
		t.Fatal(err)
	}
	report := view.ReadCommandCalls(context.Background(), os.DirFS("testdata/commandcalls"), view.TreeOptions{})
	left := slices.Clone(report.Calls)
	definite := 0
	for _, want := range native {
		at := slices.IndexFunc(left, func(c view.CommandCall) bool {
			return c.File == want.File && c.Line == want.Line && c.Tool == want.Tool && c.Name == want.Name
		})
		if at < 0 {
			t.Errorf("not listed: %s:%d %s %s", want.File, want.Line, want.Tool, want.Name)
			continue
		}
		got := left[at]
		left = slices.Delete(left, at, at+1)
		if got.Dir != "" && (want.Dir == nil || *want.Dir != got.Dir) {
			t.Errorf("%s:%d %s runs in %q, the parser read another directory", got.File, got.Line, got.Name, got.Dir)
		}
		if got.Status == view.CallUnknown {
			continue
		}
		definite++
		if want.Status == nil || *want.Status != got.Status {
			t.Errorf("%s:%d %s %s is %s, the native list disagrees", got.File, got.Line, got.Tool, got.Name, got.Status)
		}
	}
	if len(left) != 0 {
		t.Errorf("extra calls: %+v", left)
	}
	if definite < 15 {
		t.Errorf("%d definite statuses, want the fixture's 15 or more", definite)
	}
}

func TestReadCommandCalls(t *testing.T) {
	workflow := func(steps string) string {
		return "jobs:\n  a:\n    steps:\n" + steps
	}
	report := view.ReadCommandCalls(context.Background(), commandTree(map[string]string{
		"Makefile":      "a:\n%.o:\n",
		"part/Makefile": "include $(X)\nb:\n",
		"Taskfile.yml":  "tasks:\n  t: {aliases: [u]}\n  n:default: echo\n  w:*: echo\n",
		"package.json":  `{"scripts":{"start":"yarn tsc && npm run -w x y","s":"npm stop"}}`,
		".github/workflows/w.yaml": workflow("      - run: make a x.o gone\n      - run: task u n w:1\n"+
			"      - run: make -C part gone\n      - run: \"make -C ..\\n\"\n      - run: if true; then cd part; fi; make a\n"+
			"      - run: 'make a'\n        shell: bash -e {0}\n      - run: |\n          make (\n") +
			"  b:\n    steps:\n      - uses: actions/checkout@v4\n        with: {path: x}\n      - run: make a\n",
		".github/workflows/bad.yml": "a: [",
	}), view.TreeOptions{})
	want := []string{
		".github/workflows/w.yaml:4 make a . linked ",
		".github/workflows/w.yaml:4 make gone . missing ",
		".github/workflows/w.yaml:4 make x.o . unknown pattern-target",
		".github/workflows/w.yaml:5 task n . missing ",
		".github/workflows/w.yaml:5 task u . linked ",
		".github/workflows/w.yaml:5 task w:1 . unknown wildcard-task",
		".github/workflows/w.yaml:6 make gone part unknown partial-list",
		".github/workflows/w.yaml:7 make   unknown outside-tree",
		".github/workflows/w.yaml:8 make a  unknown directory-changed",
		".github/workflows/w.yaml:9 make a . linked ",
		".github/workflows/w.yaml:17 make a  unknown checkout-elsewhere",
		"package.json:1 npm stop . missing ",
		"package.json:1 npm y . unknown workspace-selection",
		"package.json:1 yarn tsc . unknown may-be-binary",
	}
	if got := callLines(report); !slices.Equal(got, want) {
		t.Errorf("calls:\n%s", strings.Join(got, "\n"))
	}
	var gaps []string
	for _, gap := range report.CallGaps {
		gaps = append(gaps, gap.File+" "+gap.Reason)
	}
	if want := []string{".github/workflows/bad.yml invalid-yaml", ".github/workflows/w.yaml shell-parse-error"}; !slices.Equal(gaps, want) {
		t.Errorf("gaps: %v", gaps)
	}
	var unmatched []string
	for _, c := range report.Unmatched {
		unmatched = append(unmatched, c.Entry+" "+c.Name)
	}
	if want := []string{"Makefile %.o", "Taskfile.yml n:default", "Taskfile.yml w:*",
		"package.json s", "package.json start", "part/Makefile b"}; !slices.Equal(unmatched, want) {
		t.Errorf("unmatched: %v", unmatched)
	}
}

func TestReadCommandCallsLeavesAGapForWhatItCannotRead(t *testing.T) {
	lines := []string{
		"yarn --registry https://r.example install", // 4
		"pnpm --otp 123456 publish",
		"npm --otp 1 run b",
		"npm run --otp 1 b",
		"npm --silent run b --otp 1",
		"$MAKE b", // 9
		"${{ inputs.cmd }} b",
		"timeout 5 make b",
		"echo b | xargs make",
		"bash -c 'make b'",
		"eval \"$CMD\"",
		"pnpm exec make b",
		"/usr/bin/make b", // 16
		"echo make b",
		"apt-get install -y make",
		"bash -c 'ls'",
		"bash ./make.sh",
	}
	steps := ""
	for _, line := range lines {
		steps += "      - run: |-\n          " + line + "\n"
	}
	report := view.ReadCommandCalls(context.Background(), commandTree(map[string]string{
		"package.json":             `{"scripts":{"b":"x"}}`,
		".github/workflows/w.yaml": "jobs:\n  a:\n    steps:\n" + steps,
	}), view.TreeOptions{})
	var got []string
	for _, c := range report.Calls {
		got = append(got, fmt.Sprintf("%d %s %q %s %s", c.Line, c.Tool, c.Name, c.Status, c.Reason))
	}
	want := []string{
		`5 yarn "" unknown unread-option`,
		`7 pnpm "" unknown unread-option`,
		`9 npm "" unknown unread-option`,
		`11 npm "" unknown unread-option`,
		`13 npm "b" linked `,
	}
	if !slices.Equal(got, want) {
		t.Errorf("calls:\n%s", strings.Join(got, "\n"))
	}
	var gaps []string
	for _, g := range report.CallGaps {
		gaps = append(gaps, fmt.Sprintf("%d %s", g.Line, g.Reason))
	}
	want = []string{"15 computed-command", "17 computed-command", "19 wrapped-call", "21 wrapped-call",
		"23 wrapped-call", "25 wrapped-call", "27 wrapped-call", "29 wrapped-call"}
	if !slices.Equal(gaps, want) {
		t.Errorf("gaps: %q", gaps)
	}
}

func TestCommandCallsMapACheckoutPathAndNameACatchAll(t *testing.T) {
	job := func(name, checkout, steps string) string {
		return "  " + name + ":\n    steps:\n" + checkout + steps
	}
	own := "      - uses: actions/checkout@v4\n        with: {path: src/x}\n"
	report := view.ReadCommandCalls(context.Background(), commandTree(map[string]string{
		"Makefile":      "a:\n",
		"part/Makefile": "b:\n%:\n",
		"both/Makefile": "include $(X)\n%:\n",
		"some/Makefile": "%.o:\n%:\n",
		"star/Makefile": ".PHONY: *\n%:\n",
		"star/here":     "",
		"open/Makefile": ".PHONY: $(X)\n%:\n",
		".github/workflows/w.yaml": "jobs:\n" +
			job("a", own, "      - run: make a\n        working-directory: ./src/x\n"+
				"      - run: make b gone\n        working-directory: src/x/part\n"+
				"      - run: cd src/x && make a\n      - run: make a\n") +
			job("b", own+"      - uses: actions/checkout@v4\n", "      - run: make two\n") +
			job("c", "      - uses: actions/checkout@v4\n        with: {path: x, repository: o/r}\n", "      - run: make other\n") +
			job("d", "      - uses: actions/checkout@v4\n        with: {path: '${{ matrix.p }}'}\n", "      - run: make expr\n") +
			job("e", "", "      - run: make -C both gone\n      - run: make -C some x.o\n      - run: make -C star gone here\n      - run: make -C open gone\n"),
	}), view.TreeOptions{})
	var got []string
	for _, c := range report.Calls {
		got = append(got, strings.Join([]string{c.Name, c.Dir, c.Status, c.Reason}, " "))
	}
	want := []string{
		"a . linked ", "b part linked ", "gone part unknown catch-all", "a . linked ", "a  unknown checkout-elsewhere",
		"two  unknown checkout-elsewhere", "other  unknown checkout-elsewhere", "expr  unknown checkout-elsewhere",
		"gone both unknown partial-list", "x.o some unknown partial-list",
		"gone star unknown catch-all", "here star unknown partial-list", "gone open unknown partial-list",
	}
	if !slices.Equal(got, want) {
		t.Errorf("calls:\n%s", strings.Join(got, "\n"))
	}
}

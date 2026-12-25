package view_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestShellCallNamesAgreeWithBash(t *testing.T) {
	recorded, err := os.ReadFile("testdata/shell-calls/bash.txt")
	if err != nil {
		t.Fatal(err)
	}
	loaded, anywhere := map[string]bool{}, map[string]bool{}
	var builtins []string
	for _, line := range strings.Split(strings.TrimSpace(string(recorded)), "\n") {
		switch f := strings.Fields(line); f[0] {
		case "function":
			loaded[f[1]+" "+f[2]], anywhere[f[2]] = true, true
		case "builtin":
			builtins = append(builtins, f[1])
		}
	}
	tree := os.DirFS("testdata/shell-calls/tree")
	report := view.ReadShellCalls(t.Context(), tree, view.TreeOptions{})
	if len(report.Gaps) != 0 {
		t.Fatalf("gaps: %v", report.Gaps)
	}
	files, renamed := map[string]bool{}, map[string]bool{}
	for _, c := range report.Calls {
		files[c.File] = true
		switch {
		case c.Status == view.ShellCallDefined && !loaded[c.File+" "+c.Name]:
			t.Errorf("%s:%d %s reads defined, bash does not hold it", c.File, c.Line, c.Name)
		case c.Status == view.ShellCallOutside && anywhere[c.Name]:
			t.Errorf("%s:%d %s reads outside, bash holds it", c.File, c.Line, c.Name)
		case c.Status == view.ShellCallUnknown:
			t.Errorf("%s:%d %s is unknown: %s", c.File, c.Line, c.Name, c.Reason)
		}
		if strings.HasPrefix(c.Name, "old_") {
			renamed[c.Name] = true
			if c.Status == view.ShellCallDefined {
				t.Errorf("%s:%d renamed %s reads defined", c.File, c.Line, c.Name)
			}
		}
	}
	// Every file of the seeded tree is a script.
	scripts := 0
	if err := fs.WalkDir(tree, ".", func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			scripts++
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if scripts < 12 || len(report.Calls) < 60 || len(renamed) != 10 {
		t.Errorf("%d scripts, %d calls, %d renamed", scripts, len(report.Calls), len(renamed))
	}
	// Every builtin bash lists, called as a command, is left out.
	var body strings.Builder
	for _, name := range builtins {
		if strings.Trim(name, "abcdefghijklmnopqrstuvwxyz") == "" && !strings.Contains(" if then else elif fi case esac for select while until do done in function time coproc ", " "+name+" ") {
			body.WriteString("f() { " + name + " x; }\n")
		}
	}
	for _, c := range view.ReadShellCalls(t.Context(), fstest.MapFS{"b.sh": {Data: []byte(body.String())}}, view.TreeOptions{}).Calls {
		if c.Name != "x" {
			t.Errorf("builtin %s is listed", c.Name)
		}
	}

	cases := []struct {
		name  string
		files map[string]string
		want  string // every call of a.sh as name=status/reason
	}{
		{"renamed in lib", map[string]string{"a.sh": `. "$(dirname "$0")/lib.sh"` + "\nold\n", "lib.sh": "new() { :; }\n"}, "dirname=outside/ old=outside/"},
		{"not sourced", map[string]string{"a.sh": "g\n", "lib.sh": "g() { :; }\n"}, "g=not-sourced/"},
		{"computed source", map[string]string{"a.sh": ". \"$X\"\nf() { :; }\nf; g\n"}, "f=defined/ g=unknown/computed-path"},
		{"eval", map[string]string{"a.sh": "eval \"$X\"\ng\n"}, "g=unknown/eval"},
		{"eval in a sourced file", map[string]string{"a.sh": ". ./lib.sh\ng\n", "lib.sh": "h() { eval x; }\n"}, "g=unknown/eval"},
		{"parse error", map[string]string{"a.sh": "g\nif\n"}, "g=unknown/parse-error"},
		{"source not in tree", map[string]string{"a.sh": ". ./gone.sh\ng\n"}, "g=unknown/target-not-in-tree"},
		{"source not read", map[string]string{"a.sh": ". ./env.conf\ng\n", "env.conf": "g() { :; }\n"}, "g=unknown/unread-source"},
		{"unread file elsewhere", map[string]string{"a.sh": "g\n", "z.sh": "\x00\x01\x02"}, "g=unknown/unread-shell-file"},
		{"computed and wrapped words", map[string]string{"a.sh": "$CMD a; ./x.sh; command p; exec q; env A=1 r\n"}, "env=outside/"},
		{"source in a trap", map[string]string{"a.sh": "trap \". ./l.sh\" EXIT\nh\n", "l.sh": "h() { :; }\n"}, "h=unknown/trap-source"},
		{"wrapped source in a trap", map[string]string{"a.sh": "trap 'builtin source ./l.sh' EXIT\nh\n", "l.sh": "h() { :; }\n"}, "h=unknown/trap-source"},
		{"source in a sourced file's trap", map[string]string{"a.sh": ". ./b.sh\nh\n", "b.sh": "trap '. ./l.sh' EXIT\n", "l.sh": "h() { :; }\n"}, "h=unknown/trap-source"},
		{"trap", map[string]string{"a.sh": "fn() { :; }\ntrap fn EXIT\ntrap - INT\ntrap '' HUP\ntrap \"$x\" TERM\n"}, "fn=defined/"},
	}
	for _, tc := range cases {
		tree := fstest.MapFS{}
		for name, body := range tc.files {
			tree[name] = &fstest.MapFile{Data: []byte(body)}
		}
		var got []string
		for _, c := range view.ReadShellCalls(t.Context(), tree, view.TreeOptions{}).Calls {
			if c.File == "a.sh" {
				got = append(got, c.Name+"="+c.Status+"/"+c.Reason)
			}
		}
		if strings.Join(got, " ") != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, strings.Join(got, " "), tc.want)
		}
	}
}

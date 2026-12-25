package extractor

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// The ends in testdata/ts_interface_ends.json were recorded from the
// TypeScript compiler 6.0.3, which accepts every case.
func TestTSInterfaceEndsAgreeWithCompiler(t *testing.T) {
	b, err := os.ReadFile("testdata/ts_interface_ends.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Path, Source string
		Ends               map[string]int
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	x, err := NewTSExtractor("typescript")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			nodes, out, _, err := x.ExtractDoor("svc", c.Path, []byte(c.Source), DoorWant{Syntax: true})
			if err != nil {
				t.Fatal(err)
			}
			if out.Syntax.Count != 0 {
				t.Errorf("syntax errors = %d, want 0", out.Syntax.Count)
			}
			got := map[string]int{}
			for _, n := range nodes {
				got[n.Name] = n.EndLine
			}
			for name, want := range c.Ends {
				if got[name] != want {
					t.Errorf("%s ends at %d, want %d", name, got[name], want)
				}
			}
		})
	}
}

func TestTSInterfaceEndsKeepABrokenFilesCount(t *testing.T) {
	x, err := NewTSExtractor("typescript")
	if err != nil {
		t.Fatal(err)
	}
	const broken = "interface G {\n  <A>(a: A): Array<A>\n  <B>(b: B): Array<B>\n}\nconst = ;\n"
	_, out, _, err := x.ExtractDoor("svc", "a.ts", []byte(broken), DoorWant{Syntax: true})
	if err != nil {
		t.Fatal(err)
	}
	target, err := ProbeTargetFor("typescript", "a.ts")
	if err != nil {
		t.Fatal(err)
	}
	p, err := tsengine.NewParser(context.Background(), target.Blob, target.EntryPoint)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	res, err := ProbeParse(p, target, []byte(broken))
	if err != nil {
		t.Fatal(err)
	}
	res.Tree.Close()
	if res.WrittenErrors == 0 || out.Syntax.Count != res.WrittenErrors {
		t.Errorf("syntax errors = %d, want the %d of the file as written", out.Syntax.Count, res.WrittenErrors)
	}
}

func TestTSInterfaceEndsStepKeepsTheShape(t *testing.T) {
	for _, src := range []string{
		"interface M {\n  foo\n  <T>(t: T): T\n}\n",
		"type T =\n  <U>(u: U) => U\n",
		"const a = b\n  < c\n",
		"interface N {\n<A>(a: A): A\n<B>(b: B): B\n}\n",
	} {
		if got := tsSeparateCallSignatures([]byte(src)); got != nil {
			t.Errorf("%q rewritten as %q", src, got[0])
		}
	}
	const src = "interface G {\r\n<A>(a: A): A\r\n<B>(b: B): B\r\n}\r\n"
	got := tsSeparateCallSignatures([]byte(src))
	if len(got) != 1 || len(got[0]) != len(src) || strings.Count(string(got[0]), "\n") != strings.Count(src, "\n") {
		t.Fatalf("rewrite of %q = %q", src, got)
	}
}

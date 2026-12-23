package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
)

// parserBombs are hostile files generated here, so none is committed. Each deep.* bomb is just under the
// reader's 2 MiB file limit and uses short lines, so the parser gets it.
func parserBombs() map[string]string {
	const size = 2<<20 - 4096
	deep := func(head, open string) string {
		row := strings.Repeat(open, 40) + "\n" // short lines, so the minified gate lets the parser have it
		return head + strings.Repeat(row, (size-len(head))/len(row))
	}
	bombs := map[string]string{
		"deep.go":   deep("package p\nvar x = ", "("),
		"deep.java": deep("class C { int x = ", "("),
		"deep.c":    deep("int x = ", "("),
		"deep.cpp":  deep("int x = ", "("),
		"deep.cs":   deep("class C { int x = ", "("),
		"deep.py":   deep("x = ", "["),
		"deep.js":   deep("x = ", "["),
		"deep.ts":   deep("let x: ", "A<"),
		"deep.rs":   deep("fn f() { let x = ", "("),
		"line.go":   "package p\nvar x = \"" + strings.Repeat("a", 20<<20) + "\"\n",
	}
	// Balanced and 10,000 deep, so no size or nesting limit stops it before the read deadline does.
	bombs["balanced.js"] = "x = " + strings.Repeat(strings.Repeat("[", 40)+"\n", 250) + strings.Repeat(strings.Repeat("]", 40)+"\n", 250)
	bombs["longline.py"] = "x = " + strings.Repeat("[", 1_000_000)
	var y strings.Builder
	y.WriteString("a0: &a0 [x, x, x, x, x, x, x, x, x, x]\n")
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&y, "a%d: &a%d [%s*a%d]\n", i, i, strings.Repeat(fmt.Sprintf("*a%d, ", i-1), 9), i-1)
	}
	bombs["alias.yaml"] = y.String()
	bombs[".github/workflows/alias.yml"] = "on: push\n" + y.String() + "jobs: *a30\n"
	bombs["manifest.yaml"] = "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: m\n" + y.String() + "data: *a30\n"
	return bombs
}

// parserBombGaps are the bombs that do not read Incomplete today, each with the skip reason it reads instead
// ("" for a complete read). They miss the LP2-32 bar (docs/bench/readings/library-platform/lp2-32-bombs.md). This
// pins them, so a change in either direction is seen.
var parserBombGaps = map[string]string{
	"line.go":       "oversize",
	"alias.yaml":    "unclassified",
	"manifest.yaml": "",
	"longline.py":   "generated",
}

// Every bomb outside parserBombGaps ends Incomplete. Every bomb ends in time and leaves the parent alive to read
// the next file.
func TestParserBomb(t *testing.T) {
	shortTimings(t)
	root := t.TempDir()
	write(t, root, "after.go", "package p\n\nfunc F() {}\n")
	for name, src := range parserBombs() {
		t.Run(name, func(t *testing.T) {
			write(t, root, name, src)
			start := time.Now()
			deadline := "5s"
			if name == "balanced.js" {
				deadline = "1s" // well under what the read takes, so a fast machine still passes it
			}
			files, code, raw, stderr := runBatch(t, "-root", root, "-deadline", deadline, "-max-memory", "512MiB", name, "after.go")
			if took := time.Since(start); took > 15*time.Second {
				t.Errorf("%s took %v", name, took)
			}
			if code != 0 || len(files) != 2 || files[0].Result == nil || files[1].Result == nil {
				t.Fatalf("exit %d, %d files: %s", code, len(files), stderr)
			}
			var doc struct {
				Files []struct {
					Result struct {
						Skipped string `json:"skipped"`
					} `json:"result"`
				} `json:"files"`
			}
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			r, skipped := files[0].Result, doc.Files[0].Result.Skipped
			if want, gap := parserBombGaps[name]; gap {
				if r.Incomplete || skipped != want {
					t.Errorf("%s reads incomplete=%t skipped=%q, want the recorded gap %q: update the gap and the reading", name, r.Incomplete, skipped, want)
				}
			} else if !r.Incomplete {
				t.Errorf("%s does not read Incomplete (skipped=%q)", name, skipped)
			}
			if name == "balanced.js" && (skipped != lang.SkipDeadline || len(r.Notes) != 1 || !strings.HasPrefix(r.Notes[0], "read-deadline:")) {
				t.Errorf("%s did not end on the read deadline: skipped=%q, %d notes", name, skipped, len(r.Notes))
			}
			if after := files[1].Result; after.Incomplete || len(after.Symbols) != 1 {
				t.Errorf("the file after %s did not read: %+v", name, files[1])
			}
		})
	}
}

// LP2-33: the LP2-32 corpus through the library API, under the same bar and the same recorded gaps.
func TestSupervisedLibraryParserBomb(t *testing.T) {
	after := lang.File{Path: "after.go", Src: []byte("package p\n\nfunc F() {}\n")}
	for name, src := range parserBombs() {
		t.Run(name, func(t *testing.T) {
			deadline := 5 * time.Second
			if name == "balanced.js" {
				deadline = time.Second
			}
			s, err := supervise.NewSupervised(supervise.Options{Deadline: deadline, MaxMemory: 512 << 20})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			start := time.Now()
			r, err := s.Extract(t.Context(), lang.File{Path: name, Src: []byte(src)})
			if err != nil {
				t.Fatal(err)
			}
			if want, gap := parserBombGaps[name]; gap {
				if r.Incomplete || r.Skipped != want {
					t.Errorf("%s reads incomplete=%t skipped=%q, want the recorded gap %q", name, r.Incomplete, r.Skipped, want)
				}
			} else if !r.Incomplete {
				t.Errorf("%s does not read Incomplete (skipped=%q)", name, r.Skipped)
			}
			next, err := s.Extract(t.Context(), after)
			if err != nil || next.Incomplete || len(next.Symbols) != 1 {
				t.Errorf("the file after %s did not read: %v", name, err)
			}
			if took := time.Since(start); took > 15*time.Second {
				t.Errorf("%s took %v", name, took)
			}
		})
	}
}

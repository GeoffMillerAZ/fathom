package main

import (
	"encoding/json"
	"fmt"
	"slices"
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
	storm := aliasStorm(30)
	bombs["alias.yaml"] = storm
	bombs[".github/workflows/alias.yml"] = "on: push\n" + storm + "jobs: *a30\n"
	bombs["manifest.yaml"] = stormManifest(30)
	// The LP2-80 bombs.
	const configMap = "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: m\ndata: "
	bombs["deepflow.yaml"] = deep(configMap, "[")
	bombs["deep.json"] = deep("{\"x\": ", "[")
	bombs["fanout.yaml"], _ = fanOut()
	bombs["template.js"] = "x = `" + strings.Repeat("${a} text\n", size/10) + "`\n"
	bombs["Dockerfile"] = "FROM scratch\nRUN a \\\n" + strings.Repeat("&& a \\\n", size/8) + "&& a\n"
	bombs["deep.tf"] = deep("", "a {\n")
	var md strings.Builder
	for i := 0; i < 125; i++ { // 40 levels to a line, each line indented under the last: 5,000 levels
		md.WriteString(strings.Repeat(" ", 80*i) + strings.Repeat("- ", 40) + "x\n")
	}
	bombs["nested.md"] = md.String()
	return bombs
}

// aliasStorm is YAML anchors a0 to a<depth>, each a list naming the one before ten times.
func aliasStorm(depth int) string {
	var y strings.Builder
	y.WriteString("a0: &a0 [x, x, x, x, x, x, x, x, x, x]\n")
	for i := 1; i <= depth; i++ {
		fmt.Fprintf(&y, "a%d: &a%d [%s*a%d]\n", i, i, strings.Repeat(fmt.Sprintf("*a%d, ", i-1), 9), i-1)
	}
	return y.String()
}

func stormManifest(depth int) string {
	return "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: m\n" + aliasStorm(depth) + fmt.Sprintf("data: *a%d\n", depth)
}

// writtenStormManifest is stormManifest with every alias written out. It grows tenfold with each level.
func writtenStormManifest(depth int) string {
	list := "[" + strings.Repeat("x, ", 9) + "x]"
	var y strings.Builder
	y.WriteString("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: m\na0: " + list + "\n")
	for i := 1; i <= depth; i++ {
		list = "[" + strings.Repeat(list+",\n ", 9) + list + "]" // short lines, so the minified gate lets it be read
		fmt.Fprintf(&y, "a%d: %s\n", i, list)
	}
	fmt.Fprintf(&y, "data: %s\n", list)
	return y.String()
}

// fanOut is a Deployment that names one anchored container many times, under the reader's alias expansion limit,
// and the same file with every alias written out.
func fanOut() (aliased, written string) {
	const n = 4000
	const head = "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: m\n"
	const container = "{name: c, image: \"r/i:1\", securityContext: {privileged: true}}"
	const spec = "spec:\n  template:\n    spec:\n      containers:\n"
	aliased = head + "x: &c " + container + "\n" + spec + strings.Repeat("        - *c\n", n)
	written = head + "x: " + container + "\n" + spec + strings.Repeat("        - "+container+"\n", n)
	return aliased, written
}

// parserBombGaps are the bombs that do not read Incomplete, each with the skip reason it reads instead ("" for a
// complete read, which TestParserBomb compares with the written-out file). This pins them, so a change in either
// direction is seen.
var parserBombGaps = map[string]string{
	"line.go":       "oversize",
	"alias.yaml":    "unclassified",
	"manifest.yaml": "",
	"fanout.yaml":   "",
	"longline.py":   "generated",
	"nested.md":     "generated",
}

// bombFacts is what a complete read of src returns, without positions: writing an alias out moves lines.
func bombFacts(t *testing.T, root, name, src string) []string {
	t.Helper()
	write(t, root, name, src)
	files, code, _, stderr := runBatch(t, "-root", root, "-max-memory", "512MiB", name)
	if code != 0 || len(files) != 1 || files[0].Result == nil || files[0].Result.Incomplete {
		t.Fatalf("%s did not read complete: exit %d: %s", name, code, stderr)
	}
	var out []string
	for _, s := range files[0].Result.Symbols {
		out = append(out, fmt.Sprint("symbol ", s.(map[string]any)["key"], " ", s.(map[string]any)["kind"]))
	}
	for _, f := range files[0].Result.Facts {
		m := f.(map[string]any)
		out = append(out, fmt.Sprint("fact ", m["entity"], " ", m["key"], " ", m["value"]))
	}
	slices.Sort(out)
	return out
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
			deadline, bound := "5s", 5*time.Second+hangLimit
			switch name {
			case "balanced.js":
				deadline = "1s" // well under what the read takes, so a fast machine still passes it
			case "deep.tf":
				// The memory cap must end this read, and a slow machine needs more than 5s to reach it. 30s is the most a read may take.
				deadline, bound = "30s", 30*time.Second+hangLimit
			default:
				// A recorded gap reads complete, which takes a slow machine more than 5s too.
				if _, gap := parserBombGaps[name]; gap {
					deadline, bound = "30s", 30*time.Second+hangLimit
				}
			}
			files, code, raw, stderr := runBatch(t, "-root", root, "-deadline", deadline, "-max-memory", "512MiB", name, "after.go")
			if took := time.Since(start); took > bound {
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
			if name == "deep.tf" && (len(r.Notes) != 1 || !strings.Contains(r.Notes[0], "passed its memory limit of 536870912 bytes")) {
				t.Errorf("%s did not end on the child's memory cap: %q", name, r.Notes)
			}
			if after := files[1].Result; after.Incomplete || len(after.Symbols) != 1 {
				t.Errorf("the file after %s did not read: %+v", name, files[1])
			}
		})
	}

	// A complete read of an alias bomb returns what the file with its aliases written out returns. The 30-level
	// storm cannot be written out, so it is compared with a 3-level one that can.
	t.Run("written-out", func(t *testing.T) {
		aliased, written := fanOut()
		storm := bombFacts(t, root, "manifest.yaml", stormManifest(30))
		for _, c := range []struct {
			name      string
			got, want []string
		}{
			{"fanout.yaml", bombFacts(t, root, "fanout.yaml", aliased), bombFacts(t, root, "fanout.yaml", written)},
			{"manifest.yaml", storm, bombFacts(t, root, "manifest.yaml", writtenStormManifest(3))},
		} {
			if len(c.want) == 0 || !slices.Equal(c.got, c.want) {
				t.Errorf("%s: %d symbols and facts aliased, %d written out", c.name, len(c.got), len(c.want))
			}
		}
	})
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
			if took := time.Since(start); took > 5*time.Second+hangLimit {
				t.Errorf("%s took %v", name, took)
			}
		})
	}
}

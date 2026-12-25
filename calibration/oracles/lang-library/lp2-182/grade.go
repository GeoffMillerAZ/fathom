//go:build ignore

// grade compares what delta lists for the Java files of recorded commits with
// javac's declarations and scanner tokens (Decls.java). From the repository
// root, with E the --add-exports flags of java-fingerprints/compare.go:
//
//	javac $E -d workspace/tmp/decls calibration/oracles/lang-library/lp2-182/Decls.java
//	go run calibration/oracles/lang-library/lp2-182/grade.go CLONE PIN COMMITS OUT java $E -cp workspace/tmp/decls Decls
//
// The commits are the newest COMMITS non-merge commits below PIN that touch a
// .java file. Each commit is saved under OUT, so a second start goes on.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type decl struct {
	kind, own, heads, id string
	start, end           int
}

type parsed struct {
	bad   bool
	decls []decl
}

type wrong struct {
	Commit, Path, Kind, Name, Why string
	Line                          int
}

type tally struct {
	Files, Rejected, Partial, Entries, Changed, Listed int
	Unknown                                            map[string]int
	Missed                                             map[string]int
	Wrong                                              []wrong
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	clone, pin, count, out, judge := os.Args[1], os.Args[2], os.Args[3], os.Args[4], os.Args[5:]
	git := func(args ...string) []byte {
		b, err := exec.Command("git", append([]string{"-C", clone, "-c", "core.quotePath=false"}, args...)...).Output()
		must(err)
		return b
	}
	reader, err := lang.New()
	must(err)
	defer reader.Close()
	must(os.MkdirAll(out, 0o755))
	total := tally{Unknown: map[string]int{}, Missed: map[string]int{}}
	commits := strings.Fields(string(git("log", "--no-merges", "-n", count, "--format=%H", pin, "--", "*.java")))
	for _, commit := range commits {
		saved := filepath.Join(out, commit+".json")
		var t tally
		if b, err := os.ReadFile(saved); err == nil {
			must(json.Unmarshal(b, &t))
		} else {
			t = grade(reader, git, judge, out, commit)
			b, err := json.Marshal(t)
			must(err)
			must(os.WriteFile(saved, b, 0o600))
		}
		total.Files += t.Files
		total.Rejected += t.Rejected
		total.Partial += t.Partial
		total.Entries += t.Entries
		total.Changed += t.Changed
		total.Listed += t.Listed
		for k, v := range t.Unknown {
			total.Unknown[k] += v
		}
		for k, v := range t.Missed {
			total.Missed[k] += v
		}
		total.Wrong = append(total.Wrong, t.Wrong...)
	}
	b, err := json.MarshalIndent(map[string]any{"commits": len(commits), "total": total}, "", " ")
	must(err)
	fmt.Println(string(b))
}

func grade(reader *lang.Reader, git func(...string) []byte, judge []string, out, commit string) tally {
	t := tally{Unknown: map[string]int{}, Missed: map[string]int{}}
	work, err := os.MkdirTemp(out, "work")
	must(err)
	defer os.RemoveAll(work)
	type file struct {
		path   string
		src    [2][]byte
		judged [2]string
	}
	var files []file
	var list []string
	for _, line := range strings.Split(string(git("diff-tree", "-r", "--root", "--no-commit-id", "--no-renames", "--name-status", commit, "--", "*.java")), "\n") {
		status, path, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		f := file{path: path}
		for side, rev := range []string{commit + "^", commit} {
			if side == 0 && status == "A" || side == 1 && status == "D" {
				continue
			}
			f.src[side] = git("cat-file", "blob", rev+":"+path)
			f.judged[side] = filepath.Join(work, fmt.Sprintf("%d-%d.java", len(files), side))
			must(os.WriteFile(f.judged[side], f.src[side], 0o600))
			list = append(list, f.judged[side])
		}
		files = append(files, f)
	}
	listFile, result := filepath.Join(work, "list"), filepath.Join(work, "decls")
	must(os.WriteFile(listFile, []byte(strings.Join(list, "\n")+"\n"), 0o600))
	cmd := exec.Command(judge[0], append(judge[1:], listFile, result)...)
	cmd.Stderr = os.Stderr
	must(cmd.Run())
	raw, err := os.ReadFile(result)
	must(err)
	javac := map[string]*parsed{}
	var current *parsed
	for _, line := range strings.Split(string(raw), "\n") {
		p := strings.Split(line, "\t")
		switch p[0] {
		case "F":
			current = &parsed{bad: p[2] == "true"}
			javac[p[1]] = current
		case "D":
			start, _ := strconv.Atoi(p[2])
			end, _ := strconv.Atoi(p[3])
			current.decls = append(current.decls, decl{kind: p[1], start: start, end: end, own: p[4], heads: p[5], id: p[1] + " " + p[6]})
		}
	}
	for _, f := range files {
		t.Files++
		var sides [2]parsed
		for i := range sides {
			if p := javac[f.judged[i]]; p != nil {
				sides[i] = *p
			}
		}
		if sides[0].bad || sides[1].bad {
			t.Rejected++
			continue
		}
		var results [2]lang.Result
		for i, src := range f.src {
			if len(src) != 0 {
				results[i], err = reader.Extract(context.Background(), lang.File{Path: f.path, Src: src})
				must(err)
			}
		}
		doc := view.Delta(f.path, results[0], results[1], view.Sources{Before: append([]byte{}, f.src[0]...), After: append([]byte{}, f.src[1]...)})
		if doc.Partial {
			t.Partial++
		}
		for _, r := range doc.Residuals {
			if r.Record == "symbol" {
				t.Unknown[r.Reason] += max(r.Before, r.After)
			}
		}
		check(&t, commit, f.path, sides, doc)
	}
	return t
}

// check grades one file. A declaration is unmatched when the other side has
// no declaration of its identity with equal tokens left to match it.
func check(t *tally, commit, path string, sides [2]parsed, doc view.DeltaDoc) {
	type key struct{ id, own string }
	var unmatched [2][]bool
	var headed [2]map[[3]string]int
	for side := range sides {
		other := map[key]int{}
		for _, d := range sides[1-side].decls {
			other[key{d.id, d.own}]++
		}
		unmatched[side] = make([]bool, len(sides[side].decls))
		headed[side] = map[[3]string]int{}
		for i, d := range sides[side].decls {
			headed[side][[3]string{d.id, d.own, d.heads}]++
			if other[key{d.id, d.own}] > 0 {
				other[key{d.id, d.own}]--
			} else {
				unmatched[side][i] = true
			}
		}
	}
	listed := map[string][2]int{}
	for _, e := range doc.Entries {
		t.Entries++
		kind := map[string]string{"JavaMethod": "method", "JavaField": "field"}[e.Identity.Kind]
		if kind == "" {
			kind = "type"
		}
		name := e.Identity.Name[strings.LastIndex(e.Identity.Name, ".")+1:]
		var at [2]int
		ok, why := true, ""
		for side, s := range []*lang.Symbol{e.Before, e.After} {
			at[side] = -1
			if s == nil {
				continue
			}
			for i, d := range sides[side].decls {
				// javac names a constructor <init>.
				if d.kind == kind && d.start == s.Node.StartByte && d.end == s.Node.EndByte &&
					(strings.HasSuffix(d.id, name) || strings.HasSuffix(d.id, "<init>")) {
					at[side] = i
				}
			}
			if at[side] < 0 {
				ok, why = false, "no javac declaration at the range"
			}
		}
		if ok {
			// differs: javac has more of this declaration, headers included, on
			// this side than on the other.
			differs := func(side int) bool {
				d := sides[side].decls[at[side]]
				k := [3]string{d.id, d.own, d.heads}
				return headed[side][k] > headed[1-side][k]
			}
			switch e.Kind {
			case "added":
				ok, why = unmatched[1][at[1]] || differs(1), "javac has it on both sides"
			case "removed":
				ok, why = unmatched[0][at[0]] || differs(0), "javac has it on both sides"
			default:
				ok, why = differs(0) && differs(1), "javac tokens and headers are equal"
			}
		}
		if !ok {
			line := 0
			if e.After != nil {
				line = e.After.Line
			} else {
				line = e.Before.Line
			}
			t.Wrong = append(t.Wrong, wrong{commit, path, e.Kind, e.Identity.Name, why, line})
			continue
		}
		for side, i := range at {
			if i >= 0 && unmatched[side][i] {
				id := sides[side].decls[i].id
				n := listed[id]
				n[side]++
				listed[id] = n
			}
		}
	}
	// A changed declaration is one unit: of each identity, the larger of the
	// unmatched counts of the two sides.
	units := map[string][2]int{}
	for side := range sides {
		for i, d := range sides[side].decls {
			if unmatched[side][i] {
				n := units[d.id]
				n[side]++
				units[d.id] = n
			}
		}
	}
	for id, n := range units {
		changed, got := max(n[0], n[1]), max(listed[id][0], listed[id][1])
		t.Changed += changed
		t.Listed += min(changed, got)
		if changed > got {
			kind, _, _ := strings.Cut(id, " ")
			t.Missed[kind] += changed - got
		}
	}
}

//go:build ignore

// grade compares the reader's C# values and delta entries with Roslyn
// (judge/). From the repository root:
//
//	dotnet build calibration/oracles/lang-library/lp2-184/judge --artifacts-path BUILD
//	J="dotnet BUILD/bin/Judge/debug/Judge.dll"
//	G=calibration/oracles/lang-library/lp2-184/grade.go
//	go run $G overlay SCRATCH
//	go run -overlay SCRATCH/overlay.json $G values CLONE PIN $J
//	go run $G commits CLONE PIN COMMITS OUT $J   (without the overlay)
//
// overlay writes a build overlay in which a value is its token texts, not their
// digest, so values can set them beside Roslyn's. The commits are the newest
// COMMITS non-merge commits below PIN that touch a .cs file. Each commit is
// saved under OUT, so a second start goes on. commits needs a view.Delta that
// compares C#. The LP2-184 reading closed that, so this tree has none and
// commits reads no C# entry.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type decl struct {
	K, N, ID, H string
	S, E        int
	T           []string
	own         string
}

type parsed struct {
	Path             string
	Bad, Conditional bool
	Decls            []decl
}

type wrong struct {
	Commit, Path, Kind, Name, Why string
	Line                          int
}

type tally struct {
	Files, Rejected, Conditional, Partial, Entries, Changed, Listed int
	Unknown                                                         map[string]int
	Missed                                                          map[string]int
	Wrong                                                           []wrong
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func gitIn(clone string) func(...string) []byte {
	return func(args ...string) []byte {
		b, err := exec.Command("git", append([]string{"-C", clone, "-c", "core.quotePath=false"}, args...)...).Output()
		must(err)
		return b
	}
}

func judge(command []string, work string, list []string) map[string]*parsed {
	listFile, result := filepath.Join(work, "list"), filepath.Join(work, "decls")
	must(os.WriteFile(listFile, []byte(strings.Join(list, "\n")+"\n"), 0o600))
	cmd := exec.Command(command[0], append(command[1:], listFile, result)...)
	cmd.Stderr = os.Stderr
	must(cmd.Run())
	raw, err := os.ReadFile(result)
	must(err)
	out := map[string]*parsed{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line == "" {
			continue
		}
		p := &parsed{}
		must(json.Unmarshal([]byte(line), p))
		for i := range p.Decls {
			p.Decls[i].own = strings.Join(p.Decls[i].T, "\x00")
		}
		out[p.Path] = p
	}
	return out
}

func main() {
	switch os.Args[1] {
	case "overlay":
		overlay(os.Args[2])
	case "values":
		values(os.Args[2], os.Args[3], os.Args[4:])
	case "commits":
		commits(os.Args[2], os.Args[3], os.Args[4], os.Args[5], os.Args[6:])
	}
}

func overlay(dir string) {
	source, err := filepath.Abs("internal/extractor/gofingerprint.go")
	must(err)
	raw, err := os.ReadFile(source)
	must(err)
	const head = "func EncodeFingerprintTokens(toks iter.Seq2[string, string]) string {\n"
	const texts = "\tif true {\n\t\tout := \"T:\"\n\t\tfor _, text := range toks {\n\t\t\tout += \"\\x00\" + text\n\t\t}\n\t\treturn out\n\t}\n"
	if !strings.Contains(string(raw), head) {
		panic("EncodeFingerprintTokens moved")
	}
	patched := filepath.Join(dir, "gofingerprint.go")
	must(os.MkdirAll(dir, 0o755))
	must(os.WriteFile(patched, []byte(strings.Replace(string(raw), head, head+texts, 1)), 0o600))
	b, err := json.Marshal(map[string]any{"Replace": map[string]string{source: patched}})
	must(err)
	must(os.WriteFile(filepath.Join(dir, "overlay.json"), b, 0o600))
}

// values sets each valued declaration's signature and body tokens beside
// Roslyn's tokens for the declaration with the same byte range.
func values(clone, pin string, command []string) {
	git := gitIn(clone)
	if strings.TrimSpace(string(git("rev-parse", "HEAD"))) != pin {
		panic("clone is not at the pin")
	}
	var list []string
	for _, path := range strings.Split(strings.TrimRight(string(git("ls-files", "-z", "--", "*.cs")), "\x00"), "\x00") {
		abs, err := filepath.Abs(filepath.Join(clone, path))
		must(err)
		if info, err := os.Lstat(abs); err == nil && info.Mode().IsRegular() {
			list = append(list, abs)
		}
	}
	work, err := os.MkdirTemp("", "lp2-184")
	must(err)
	defer os.RemoveAll(work)
	judged := judge(command, work, list)
	reader, err := lang.New()
	must(err)
	defer reader.Close()
	n := map[string]int{}
	for _, path := range list {
		src, err := os.ReadFile(path)
		must(err)
		res, err := reader.Extract(context.Background(), lang.File{Path: filepath.Base(path), Src: src})
		must(err)
		p := judged[path]
		n["files"]++
		if p.Bad {
			n["files-rejected"]++
		}
		if p.Conditional {
			n["files-conditional"]++
		}
		ranges := map[[2]int]string{}
		for _, d := range p.Decls {
			ranges[[2]int{d.S, d.E}] = d.own
		}
		for _, s := range res.Symbols {
			if s.Kind == "CSharpNamespace" {
				continue
			}
			n["symbols"]++
			if s.SignatureFingerprint == "" {
				n["withheld:"+s.FingerprintWithheld]++
				continue
			}
			if !strings.HasPrefix(s.SignatureFingerprint, "T:") {
				panic("run with the overlay")
			}
			n["valued"]++
			got := strings.TrimPrefix(s.SignatureFingerprint+strings.TrimPrefix(s.BodyFingerprint, "T:"), "T:\x00")
			switch want, ok := ranges[[2]int{s.Node.StartByte, s.Node.EndByte}]; {
			case p.Bad || p.Conditional:
				n["WRONG-valued-on-unreadable"]++
			case !ok:
				n["WRONG-no-declaration"]++
			case got != want:
				n["WRONG-tokens"]++
				fmt.Fprintf(os.Stderr, "%s:%d %s\n", path, s.Line, s.Name)
			default:
				n["agree"]++
			}
		}
	}
	b, err := json.MarshalIndent(n, "", " ")
	must(err)
	fmt.Println(string(b))
}

func commits(clone, pin, count, out string, command []string) {
	git := gitIn(clone)
	reader, err := lang.New()
	must(err)
	defer reader.Close()
	must(os.MkdirAll(out, 0o755))
	total := tally{Unknown: map[string]int{}, Missed: map[string]int{}}
	list := strings.Fields(string(git("log", "--no-merges", "-n", count, "--format=%H", pin, "--", "*.cs")))
	for _, commit := range list {
		saved := filepath.Join(out, commit+".json")
		var t tally
		if b, err := os.ReadFile(saved); err == nil {
			must(json.Unmarshal(b, &t))
		} else {
			t = grade(reader, git, command, out, commit)
			b, err := json.Marshal(t)
			must(err)
			must(os.WriteFile(saved, b, 0o600))
		}
		total.Files += t.Files
		total.Rejected += t.Rejected
		total.Conditional += t.Conditional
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
	b, err := json.MarshalIndent(map[string]any{"commits": len(list), "total": total}, "", " ")
	must(err)
	fmt.Println(string(b))
}

func grade(reader *lang.Reader, git func(...string) []byte, command []string, out, commit string) tally {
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
	for _, line := range strings.Split(string(git("diff-tree", "-r", "--root", "--no-commit-id", "--no-renames", "--name-status", commit, "--", "*.cs")), "\n") {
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
			f.judged[side] = filepath.Join(work, fmt.Sprintf("%d-%d.cs", len(files), side))
			must(os.WriteFile(f.judged[side], f.src[side], 0o600))
			list = append(list, f.judged[side])
		}
		files = append(files, f)
	}
	roslyn := judge(command, work, list)
	for _, f := range files {
		t.Files++
		var sides [2]parsed
		for i := range sides {
			if p := roslyn[f.judged[i]]; p != nil {
				sides[i] = *p
			}
		}
		if sides[0].Bad || sides[1].Bad {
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
		// A conditional file is not eligible, and nothing of it may be listed.
		if sides[0].Conditional || sides[1].Conditional {
			t.Conditional++
			for _, e := range doc.Entries {
				t.Wrong = append(t.Wrong, wrong{commit, f.path, e.Kind, e.Identity.Name, "listed in a conditional file", 0})
			}
			continue
		}
		check(&t, commit, f.path, sides, doc)
	}
	return t
}

// check grades one file. A declaration is changed when the other side has no
// declaration of its identity with equal tokens left to match it.
func check(t *tally, commit, path string, sides [2]parsed, doc view.DeltaDoc) {
	type key struct{ id, own string }
	id := func(d decl) string { return d.K + " " + d.ID }
	var unmatched [2][]bool
	var headed [2]map[[3]string]int
	for side := range sides {
		other := map[key]int{}
		for _, d := range sides[1-side].Decls {
			other[key{id(d), d.own}]++
		}
		unmatched[side] = make([]bool, len(sides[side].Decls))
		headed[side] = map[[3]string]int{}
		for i, d := range sides[side].Decls {
			headed[side][[3]string{id(d), d.own, d.H}]++
			if k := (key{id(d), d.own}); other[k] > 0 {
				other[k]--
			} else {
				unmatched[side][i] = true
			}
		}
	}
	listed := map[string][2]int{}
	for _, e := range doc.Entries {
		t.Entries++
		name := e.Identity.Name[strings.LastIndex(e.Identity.Name, ".")+1:]
		at := [2]int{-1, -1}
		why := ""
		for side, s := range []*lang.Symbol{e.Before, e.After} {
			if s == nil {
				continue
			}
			at[side] = slices.IndexFunc(sides[side].Decls, func(d decl) bool {
				return d.S == s.Node.StartByte && d.E == s.Node.EndByte && (d.N == name || d.K == "conversion")
			})
			if at[side] < 0 {
				why = "no Roslyn declaration at the range"
			}
		}
		if why == "" {
			// differs: Roslyn has more of this declaration, context included,
			// on this side than on the other.
			differs := func(side int) bool {
				d := sides[side].Decls[at[side]]
				k := [3]string{id(d), d.own, d.H}
				return headed[side][k] > headed[1-side][k]
			}
			switch {
			case e.Kind == "added" && !differs(1), e.Kind == "removed" && !differs(0):
				why = "Roslyn has it on both sides"
			case e.Kind == "changed" && !(differs(0) && differs(1)):
				why = "Roslyn tokens and context are equal"
			case e.Kind == "changed" && id(sides[0].Decls[at[0]]) != id(sides[1].Decls[at[1]]):
				why = "two declarations joined"
			}
		}
		if why != "" {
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
				k := id(sides[side].Decls[i])
				n := listed[k]
				n[side]++
				listed[k] = n
			}
		}
	}
	// A changed declaration is one unit: of each identity, the larger of the
	// unmatched counts of the two sides.
	units := map[string][2]int{}
	for side := range sides {
		for i, d := range sides[side].Decls {
			if unmatched[side][i] {
				n := units[id(d)]
				n[side]++
				units[id(d)] = n
			}
		}
	}
	for k, n := range units {
		changed, got := max(n[0], n[1]), max(listed[k][0], listed[k][1])
		t.Changed += changed
		t.Listed += min(changed, got)
		if changed > got {
			kind, _, _ := strings.Cut(k, " ")
			t.Missed[kind] += changed - got
		}
	}
}

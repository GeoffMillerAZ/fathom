//go:build ignore

// grade proves LP2-209 against the TypeScript compiler (judge.js). From the
// repository root, with TS the path of a typescript package:
//
//	go run calibration/oracles/lang-library/lp2-209/grade.go values TS CLONE PIN OUT
//	go run calibration/oracles/lang-library/lp2-209/grade.go commits TS CLONE PIN COMMITS OUT
//	go run calibration/oracles/lang-library/lp2-209/grade.go groups VALUES.json...
//
// values reads every .ts and .tsx file at PIN: no two declarations with equal
// values have different tokens, then it edits one token of a sample of
// declarations and changes the parameters of generic ones, and delta must see
// each. commits grades the entries of the newest COMMITS non-merge commits
// below PIN that touch such a file. Each file or commit is saved under OUT, so
// a second start goes on. groups reads the printed results of values runs and
// counts the value pairs that have different tokens over all of them.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type token struct {
	T    string
	K    int
	S, E int
}

type decl struct {
	Kind, Name         string
	Counted, Generic   bool
	Start, End, At     int
	Own, Bare, Heads   []string
	Tokens             []token
	TypeParams, Params int
}

type parsed struct {
	Bad   bool
	Decls []decl
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

var reader *lang.Reader
var tsPath string

// groups joins the value notes of several values runs.
func groups(files []string) {
	sums := map[string]map[string]bool{}
	values := 0
	for _, file := range files {
		raw, err := os.ReadFile(file)
		must(err)
		var run struct{ Notes []string }
		must(json.Unmarshal(raw, &run))
		for _, note := range run.Notes {
			rest, ok := strings.CutPrefix(note, "value ")
			if !ok {
				continue
			}
			at := strings.LastIndexByte(rest, ' ')
			key := rest[:at]
			if sums[key] == nil {
				sums[key] = map[string]bool{}
			}
			sums[key][rest[at+1:]] = true
			values++
		}
	}
	collisions := 0
	for _, tokens := range sums {
		if len(tokens) > 1 {
			collisions++
		}
	}
	b, err := json.Marshal(map[string]int{"runs": len(files), "values": values, "pairs": len(sums), "collisions": collisions})
	must(err)
	fmt.Println(string(b))
}

func main() {
	if os.Args[1] == "groups" {
		groups(os.Args[2:])
		return
	}
	var err error
	reader, err = lang.New()
	must(err)
	defer reader.Close()
	mode, clone, pin, out := os.Args[1], os.Args[3], os.Args[4], os.Args[len(os.Args)-1]
	tsPath = os.Args[2]
	must(os.MkdirAll(out, 0o755))
	git := func(args ...string) []byte {
		b, err := exec.Command("git", append([]string{"-C", clone, "-c", "core.quotePath=false"}, args...)...).Output()
		must(err)
		return b
	}
	var units []string
	if mode == "values" {
		for _, p := range strings.Split(string(git("ls-tree", "-r", "--name-only", pin)), "\n") {
			if strings.HasSuffix(p, ".ts") || strings.HasSuffix(p, ".tsx") {
				units = append(units, p)
			}
		}
	} else {
		units = strings.Fields(string(git("log", "--no-merges", "-n", os.Args[5], "--format=%H", pin, "--", "*.ts", "*.tsx")))
	}
	total := map[string]int{}
	var notes []string
	for _, unit := range units {
		saved := filepath.Join(out, fmt.Sprintf("%x.json", sha256.Sum256([]byte(unit))))
		var t tally
		if b, err := os.ReadFile(saved); err == nil {
			must(json.Unmarshal(b, &t))
		} else {
			work, err := os.MkdirTemp(out, "work")
			must(err)
			t = tally{Counts: map[string]int{}}
			if mode == "values" {
				t.values(work, unit, git("cat-file", "blob", pin+":"+unit))
			} else {
				t.commit(work, unit, git)
			}
			must(os.RemoveAll(work))
			b, err := json.Marshal(t)
			must(err)
			must(os.WriteFile(saved, b, 0o600))
		}
		for k, v := range t.Counts {
			total[k] += v
		}
		notes = append(notes, t.Notes...)
	}
	slices.Sort(notes)
	b, err := json.MarshalIndent(map[string]any{"units": len(units), "total": total, "notes": notes}, "", " ")
	must(err)
	fmt.Println(string(b))
}

type tally struct {
	Counts map[string]int
	Notes  []string
}

func judge(work string, srcs map[string][]byte) map[string]parsed {
	var list []string
	for name, src := range srcs {
		p := filepath.Join(work, name)
		must(os.WriteFile(p, src, 0o600))
		list = append(list, p)
	}
	listFile, result := filepath.Join(work, "list"), filepath.Join(work, "decls")
	must(os.WriteFile(listFile, []byte(strings.Join(list, "\n")), 0o600))
	cmd := exec.Command("node", "calibration/oracles/lang-library/lp2-209/judge.js", tsPath, listFile, result)
	cmd.Stderr = os.Stderr
	must(cmd.Run())
	raw, err := os.ReadFile(result)
	must(err)
	got := map[string]parsed{}
	must(json.Unmarshal(raw, &got))
	named := map[string]parsed{}
	for p, v := range got {
		named[filepath.Base(p)] = v
	}
	return named
}

func compare(path string, before, after []byte) view.DeltaDoc {
	var results [2]lang.Result
	for i, src := range [][]byte{before, after} {
		if len(src) != 0 {
			var err error
			results[i], err = reader.Extract(context.Background(), lang.File{Path: path, Src: src})
			must(err)
		}
	}
	return view.Delta(path, results[0], results[1], view.Sources{Before: append([]byte{}, before...), After: append([]byte{}, after...)})
}

// match is the judge's declaration of a listed symbol: its name, its name's
// offset in the range, and the same end but for a terminator.
func match(s *lang.Symbol, decls []decl) int {
	name := s.Name[strings.LastIndex(s.Name, ".")+1:]
	best, far := -1, 3
	for i, d := range decls {
		if d.Name != name && strings.Trim(d.Name, "#[]\"'") != strings.Trim(name, "#[]\"'") {
			continue
		}
		off := d.End - s.Node.EndByte
		if off < 0 {
			off = -off
		}
		if d.At >= s.Node.StartByte && d.At < s.Node.EndByte && off < far {
			best, far = i, off
		}
	}
	return best
}

func (t *tally) values(work, path string, src []byte) {
	ext := filepath.Ext(path)
	sides := judge(work, map[string][]byte{"f" + ext: src})["f"+ext]
	t.Counts["files"]++
	if sides.Bad {
		t.Counts["rejected"]++
		return
	}
	doc := compare(path, nil, src)
	// The tokens of each value pair, over this file. Across files the pair is
	// kept as a digest of the tokens.
	groups := map[string]string{}
	for _, e := range doc.Entries {
		s := e.After
		t.Counts["valued"]++
		i := match(s, sides.Decls)
		if i < 0 {
			t.Counts["unjudged"]++
			continue
		}
		t.Counts["judged"]++
		key := s.SignatureFingerprint + " " + s.BodyFingerprint
		sum := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(sides.Decls[i].Bare, "\x00"))))
		if prior, ok := groups[key]; ok && prior != sum {
			t.Counts["equal-values-different-tokens"]++
			t.Notes = append(t.Notes, fmt.Sprintf("collision %s:%d", path, s.Line))
		}
		groups[key] = sum
		t.Notes = append(t.Notes, "value "+key+" "+sum)
	}
	for _, r := range doc.Residuals {
		if r.Record == "symbol" {
			t.Counts["unknown "+r.Reason] += r.After
		}
	}
	// Seeded by the path: one token edit on a tenth of the declarations, and a
	// parameter change on the generic functions and methods.
	sum := sha256.Sum256([]byte(path))
	listed := map[[2]string]bool{}
	for _, e := range doc.Entries {
		if i := match(e.After, sides.Decls); i >= 0 {
			listed[[2]string{strconv.Itoa(sides.Decls[i].Start), sides.Decls[i].Name}] = true
		}
	}
	for i, d := range sides.Decls {
		if !d.Counted || len(d.Tokens) == 0 || !listed[[2]string{strconv.Itoa(d.Start), d.Name}] {
			continue
		}
		seed := int(sum[i%32]) + i
		// At most ten of each kind in one file: a large file costs seconds a read.
		if seed%5 == 0 && t.Counts["token edits"] < 10 {
			if edited, ok := editToken(src, d, seed); ok {
				t.edit(work, path, src, edited, d, "token")
			}
		}
		if d.Generic && d.Params >= 0 && seed%2 == 0 && t.Counts["signature edits"] < 10 {
			var edited []byte
			if seed%4 == 0 && d.TypeParams >= 0 {
				edited = splice(src, d.TypeParams, d.TypeParams, "ZzQ, ")
			} else {
				edited = splice(src, d.Params, d.Params, "zzq: number, ")
			}
			t.edit(work, path, src, edited, d, "signature")
		}
	}
}

func splice(src []byte, from, to int, text string) []byte {
	return append(append(append([]byte{}, src[:from]...), text...), src[to:]...)
}

// editToken changes one token from the seed on: a name, a number, the inside
// of a string, template or JSX text, or an operator.
func editToken(src []byte, d decl, seed int) ([]byte, bool) {
	swap := map[string]string{"===": "!==", "!==": "===", "+": "-", "-": "+", "&&": "||", "||": "&&", "??": "||",
		">": ">=", "<=": ">=", "*": "/", "true": "false", "false": "true", "const": "let", ".": "?."}
	for n := range d.Tokens {
		x := d.Tokens[(seed+n)%len(d.Tokens)]
		if x.T == d.Name {
			continue
		}
		switch {
		case x.T[0] == '"' || x.T[0] == '\'' || x.T[0] == '`':
			return splice(src, x.S+1, x.S+1, " z"), true
		case x.T[0] >= '0' && x.T[0] <= '9':
			return splice(src, x.S, x.S, "1"), true
		case swap[x.T] != "":
			return splice(src, x.S, x.E, swap[x.T]), true
		case x.T[0] >= 'a' && x.T[0] <= 'z' && len(x.T) > 6 || x.T[0] >= 'A' && x.T[0] <= 'Z':
			return splice(src, x.E, x.E, "Zz"), true
		}
	}
	return nil, false
}

func (t *tally) edit(work, path string, src, edited []byte, d decl, kind string) {
	ext := filepath.Ext(path)
	after := judge(work, map[string][]byte{"e" + ext: edited})["e"+ext]
	if after.Bad {
		return
	}
	i := slices.IndexFunc(after.Decls, func(o decl) bool { return o.Start == d.Start && o.Name == d.Name })
	if i < 0 || slices.Equal(after.Decls[i].Own, d.Own) {
		return
	}
	t.Counts[kind+" edits"]++
	doc := compare(path, src, edited)
	for _, e := range doc.Entries {
		if e.After != nil && match(e.After, after.Decls) == i {
			if kind == "token" || e.Before != nil && e.Before.SignatureFingerprint != e.After.SignatureFingerprint {
				t.Counts[kind+" seen"]++
				return
			}
		}
	}
	for _, r := range doc.Residuals {
		if r.Record == "symbol" {
			t.Counts[kind+" unknown"]++
			return
		}
	}
	t.Counts[kind+" missed"]++
	t.Notes = append(t.Notes, fmt.Sprintf("%s missed %s byte %s", kind, path, strconv.Itoa(d.Start)))
}

func (t *tally) commit(work, commit string, git func(...string) []byte) {
	for _, line := range strings.Split(string(git("diff-tree", "-r", "--root", "--no-commit-id", "--no-renames", "--name-status", commit, "--", "*.ts", "*.tsx")), "\n") {
		status, path, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		var src [2][]byte
		srcs := map[string][]byte{}
		ext := filepath.Ext(path)
		for side, rev := range []string{commit + "^", commit} {
			if side == 0 && status == "A" || side == 1 && status == "D" {
				continue
			}
			src[side] = git("cat-file", "blob", rev+":"+path)
			srcs[fmt.Sprintf("%d%s", side, ext)] = src[side]
		}
		t.Counts["files"]++
		judged := judge(work, srcs)
		sides := [2]parsed{judged["0"+ext], judged["1"+ext]}
		if sides[0].Bad || sides[1].Bad {
			t.Counts["rejected"]++
			continue
		}
		doc := compare(path, src[0], src[1])
		for _, r := range doc.Residuals {
			if r.Record == "symbol" {
				t.Counts["unknown "+r.Reason] += max(r.Before, r.After)
			}
		}
		t.check(commit, path, sides, doc)
	}
}

func (t *tally) check(commit, path string, sides [2]parsed, doc view.DeltaDoc) {
	id := func(d decl) string { return d.Kind + " " + strings.Join(d.Heads, "/") + " " + d.Name }
	full := func(d decl) string { return id(d) + "\x00" + strings.Join(d.Own, "\x00") }
	// The unit of a change is a kind, owner chain and name. Owner names are
	// in the heads with the modifiers, so a gained export is a change.
	unit := func(d decl) string { return d.Kind + " " + d.Name }
	var unmatched [2][]bool
	var have [2]map[string]int
	for side := range sides {
		other := map[string]int{}
		for _, d := range sides[1-side].Decls {
			other[full(d)]++
		}
		have[side] = map[string]int{}
		unmatched[side] = make([]bool, len(sides[side].Decls))
		for i, d := range sides[side].Decls {
			have[side][full(d)]++
			if other[full(d)] > 0 {
				other[full(d)]--
			} else {
				unmatched[side][i] = true
			}
		}
	}
	listed := map[string][2]int{}
	for _, e := range doc.Entries {
		t.Counts["entries"]++
		at := [2]int{-1, -1}
		why := ""
		for side, s := range []*lang.Symbol{e.Before, e.After} {
			if s != nil {
				if at[side] = match(s, sides[side].Decls); at[side] < 0 {
					why = "no compiler declaration at the range"
				}
			}
		}
		differs := func(side int) bool {
			k := full(sides[side].Decls[at[side]])
			return have[side][k] > have[1-side][k]
		}
		if why == "" {
			switch {
			case e.Before == nil && !differs(1), e.After == nil && !differs(0):
				why = "compiler has it on both sides"
			case e.Before != nil && e.After != nil && !(differs(0) && differs(1)):
				why = "compiler tokens and headers are equal"
			}
		}
		if why != "" {
			s := e.After
			if s == nil {
				s = e.Before
			}
			t.Counts["wrong"]++
			t.Notes = append(t.Notes, fmt.Sprintf("wrong %s %s:%d %s %s", commit[:10], path, s.Line, e.Kind, why))
			continue
		}
		for side, i := range at {
			if i >= 0 && unmatched[side][i] && sides[side].Decls[i].Counted {
				k := unit(sides[side].Decls[i])
				n := listed[k]
				n[side]++
				listed[k] = n
			}
		}
	}
	units := map[string][2]int{}
	for side := range sides {
		for i, d := range sides[side].Decls {
			if unmatched[side][i] && d.Counted {
				n := units[unit(d)]
				n[side]++
				units[unit(d)] = n
			}
		}
	}
	for k, n := range units {
		changed, got := max(n[0], n[1]), max(listed[k][0], listed[k][1])
		t.Counts["changed"] += changed
		t.Counts["listed"] += min(changed, got)
		if changed > got {
			kind, _, _ := strings.Cut(k, " ")
			t.Counts["missed "+kind] += changed - got
			t.Notes = append(t.Notes, fmt.Sprintf("miss %s %s %s", commit[:10], path, kind))
		}
	}
}

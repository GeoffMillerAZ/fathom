//go:build ignore

// grade compares the token values and the delta entries of PHP files with
// PhpToken::tokenize and the declarations of nikic/PHP-Parser (Dump.php). From
// the repository root:
//
//	go run calibration/oracles/lang-library/lp2-199/grade.go values  OUT CLONE...
//	go run calibration/oracles/lang-library/lp2-199/grade.go commits OUT CLONE PIN COUNT
//
// with JUDGE="php -d memory_limit=-1 .../Dump.php <PHP-Parser>/lib/PhpParser". values reads every .php file
// of each clone at its checkout, then edits one token of up to 600 sampled
// declarations of each clone, chosen by a digest of path and name. commits
// takes the newest COUNT non-merge commits below PIN that touch a .php file and
// saves each under OUT, so a second start goes on.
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

type decl struct {
	name, own, heads, id string
	line                 int
}

type parsed struct {
	bad    bool
	all    string
	decls  []decl
	ranges map[[2]int]string
}

type wrong struct {
	Commit, Path, Kind, Name, Why string
	Line                          int
}

type tally struct {
	Files, Rejected, Partial, Entries, Changed, Listed, HeadsOnly, Reformat int
	Unknown                                                                 map[string]int
	Missed                                                                  map[string]int
	Wrong                                                                   []wrong
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

var reader *lang.Reader

func judge(work string, paths []string) map[string]*parsed {
	list, result := filepath.Join(work, "list"), filepath.Join(work, "decls")
	must(os.WriteFile(list, []byte(strings.Join(paths, "\n")+"\n"), 0o600))
	args := strings.Fields(os.Getenv("JUDGE"))
	cmd := exec.Command(args[0], append(args[1:], list, result)...)
	cmd.Stderr = os.Stderr
	must(cmd.Run())
	raw, err := os.ReadFile(result)
	must(err)
	out := map[string]*parsed{}
	var current *parsed
	for _, line := range strings.Split(string(raw), "\n") {
		p := strings.Split(line, "\t")
		switch p[0] {
		case "F":
			current = &parsed{bad: p[2] == "true", all: p[3], ranges: map[[2]int]string{}}
			out[p[1]] = current
		case "D":
			n, _ := strconv.Atoi(p[2])
			current.decls = append(current.decls, decl{name: p[1], line: n, own: p[3], heads: p[4], id: p[5]})
		case "R":
			from, _ := strconv.Atoi(p[1])
			to, _ := strconv.Atoi(p[2])
			current.ranges[[2]int{from, to}] = p[3]
		}
	}
	return out
}

func extract(path string, src []byte) lang.Result {
	if len(src) == 0 {
		return lang.Result{}
	}
	res, err := reader.Extract(context.Background(), lang.File{Path: path, Src: src})
	must(err)
	return res
}

// find is the judge's declaration of a symbol: one of its simple name on its
// line, or none.
func find(p *parsed, s lang.Symbol) int {
	name := s.Name[strings.LastIndexAny(s.Name, `.\`)+1:]
	name = strings.TrimPrefix(name, "$")
	at := -1
	for i, d := range p.decls {
		if d.line == s.Line && d.name == name {
			if at >= 0 {
				return -1
			}
			at = i
		}
	}
	return at
}

func main() {
	var err error
	reader, err = lang.New()
	must(err)
	defer reader.Close()
	mode, out := os.Args[1], os.Args[2]
	must(os.MkdirAll(out, 0o755))
	var result any
	if mode == "values" {
		result = values(out, os.Args[3:])
	} else {
		result = commits(out, os.Args[3], os.Args[4], os.Args[5])
	}
	b, err := json.MarshalIndent(result, "", " ")
	must(err)
	fmt.Println(string(b))
}

type project struct {
	Project                                                       string
	Files, Rejected, Declarations, Valued, Matched, Unmatched     int
	Withheld                                                      map[string]int
	Edits, EditsUnchangedByLexer, EditsSeen, EditsEqual, Unvalued int
}

type pick struct {
	key, path, name  string
	kind             string
	line, start, end int
	value            string
}

func values(out string, clones []string) any {
	seen := map[string]map[string]bool{}
	var projects []project
	for _, clone := range clones {
		p := project{Project: filepath.Base(clone), Withheld: map[string]int{}}
		ls, err := exec.Command("git", "-C", clone, "ls-files", "-z", "*.php").Output()
		must(err)
		var paths []string
		for _, f := range strings.Split(strings.TrimSuffix(string(ls), "\x00"), "\x00") {
			paths = append(paths, filepath.Join(clone, f))
		}
		work, err := os.MkdirTemp(out, "work")
		must(err)
		var results []lang.Result
		var ranges strings.Builder
		for _, path := range paths {
			src, err := os.ReadFile(path)
			must(err)
			rel, _ := filepath.Rel(clone, path)
			res := extract(rel, src)
			results = append(results, res)
			for _, s := range res.Symbols {
				if s.Node != nil {
					fmt.Fprintf(&ranges, "%s\t%d\t%d\n", path, s.Node.StartByte, s.Node.EndByte)
				}
			}
		}
		must(os.WriteFile(filepath.Join(work, "list.ranges"), []byte(ranges.String()), 0o600))
		judged := judge(work, paths)
		must(os.Remove(filepath.Join(work, "list.ranges")))
		var picks []pick
		for at, path := range paths {
			rel, _ := filepath.Rel(clone, path)
			p.Files++
			j := judged[path]
			if j.bad {
				p.Rejected++
			}
			for _, s := range results[at].Symbols {
				p.Declarations++
				if s.SignatureFingerprint == "" {
					p.Withheld[s.FingerprintWithheld]++
					continue
				}
				p.Valued++
				if j.bad || s.Node == nil {
					p.Unmatched++
					continue
				}
				// A declaration the judge does not name is compared by its range.
				tokens := j.ranges[[2]int{s.Node.StartByte, s.Node.EndByte}]
				if i := find(j, s); i >= 0 {
					p.Matched++
					tokens = j.decls[i].own
				} else {
					p.Unmatched++
				}
				value := s.SignatureFingerprint + s.BodyFingerprint
				if seen[value] == nil {
					seen[value] = map[string]bool{}
				}
				seen[value][tokens] = true
				key := fmt.Sprintf("%x", sha256.Sum256([]byte(rel+"\x00"+s.Name+"\x00"+strconv.Itoa(s.Line))))
				picks = append(picks, pick{key, path, s.Name, s.Kind, s.Line, s.Node.StartByte, s.Node.EndByte, value})
			}
		}
		edit(&p, work, clone, picks, judged)
		must(os.RemoveAll(work))
		projects = append(projects, p)
	}
	collisions := 0
	for _, own := range seen {
		if len(own) > 1 {
			collisions++
		}
	}
	return map[string]any{"projects": projects, "distinct_values": len(seen), "values_with_different_tokens": collisions}
}

// tokenAt changes the word, number or operator that starts at or after at.
func tokenAt(src []byte, at, end int) ([]byte, bool) {
	word := func(b byte) bool {
		return b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
	}
	swaps := map[byte]string{'+': "-", '-': "+", '<': ">", '?': "", '!': "", '.': "+", ':': "::", '=': "+=", '*': "/", ',': ";"}
	for i := at; i < end; i++ {
		if word(src[i]) && (i == 0 || !word(src[i-1])) {
			j := i
			for j < end && word(src[j]) {
				j++
			}
			add := "Z"
			if src[i] >= '0' && src[i] <= '9' {
				add = "1"
				j = i + 1
				return slices.Concat(src[:j], []byte(add), src[j:]), true
			}
			return slices.Concat(src[:j], []byte(add), src[j:]), true
		}
		if s, ok := swaps[src[i]]; ok {
			return slices.Concat(src[:i], []byte(s), src[i+1:]), true
		}
	}
	return nil, false
}

func edit(p *project, work, clone string, picks []pick, judged map[string]*parsed) {
	slices.SortFunc(picks, func(a, b pick) int { return strings.Compare(a.key, b.key) })
	type edited struct {
		pick
		file string
		src  []byte
	}
	var edits []edited
	var files []string
	for _, c := range picks[:min(len(picks), 600)] {
		src, err := os.ReadFile(c.path)
		must(err)
		n, _ := strconv.ParseUint(c.key[:8], 16, 64)
		changed, ok := tokenAt(src, c.start+int(n%uint64(c.end-c.start)), c.end)
		if !ok {
			continue
		}
		file := filepath.Join(work, fmt.Sprintf("edit%d.php", len(edits)))
		must(os.WriteFile(file, changed, 0o600))
		edits = append(edits, edited{c, file, changed})
		files = append(files, file)
	}
	after := judge(work, files)
	for _, e := range edits {
		old := judged[e.path]
		rel, _ := filepath.Rel(clone, e.path)
		symbols := extract(rel, e.src).Symbols
		// The edit may rename it, so it is found by kind and line.
		same := func(s lang.Symbol) bool { return s.Kind == e.kind && s.Line == e.line }
		i := slices.IndexFunc(symbols, same)
		if i >= 0 && slices.ContainsFunc(symbols[i+1:], same) {
			i = slices.IndexFunc(symbols, func(s lang.Symbol) bool { return same(s) && s.Name == e.name })
		}
		if !after[e.file].bad && old.all == after[e.file].all {
			p.EditsUnchangedByLexer++
			continue
		}
		p.Edits++
		switch {
		case i < 0 || symbols[i].SignatureFingerprint == "":
			p.Unvalued++
		case symbols[i].SignatureFingerprint+symbols[i].BodyFingerprint == e.value:
			p.EditsEqual++
		default:
			p.EditsSeen++
		}
	}
}

func commits(out, clone, pin, count string) any {
	git := func(args ...string) []byte {
		b, err := exec.Command("git", append([]string{"-C", clone, "-c", "core.quotePath=false"}, args...)...).Output()
		must(err)
		return b
	}
	total := tally{Unknown: map[string]int{}, Missed: map[string]int{}}
	list := strings.Fields(string(git("log", "--no-merges", "-n", count, "--format=%H", pin, "--", "*.php")))
	for _, commit := range list {
		saved := filepath.Join(out, commit+".json")
		var t tally
		if b, err := os.ReadFile(saved); err == nil {
			must(json.Unmarshal(b, &t))
		} else {
			t = grade(git, out, commit)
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
		total.HeadsOnly += t.HeadsOnly
		total.Reformat += t.Reformat
		for k, v := range t.Unknown {
			total.Unknown[k] += v
		}
		for k, v := range t.Missed {
			total.Missed[k] += v
		}
		total.Wrong = append(total.Wrong, t.Wrong...)
	}
	return map[string]any{"commits": len(list), "total": total}
}

func grade(git func(...string) []byte, out, commit string) tally {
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
	for _, line := range strings.Split(string(git("diff-tree", "-r", "--root", "--no-commit-id", "--no-renames", "--name-status", commit, "--", "*.php")), "\n") {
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
			f.judged[side] = filepath.Join(work, fmt.Sprintf("%d-%d.php", len(files), side))
			must(os.WriteFile(f.judged[side], f.src[side], 0o600))
			list = append(list, f.judged[side])
		}
		files = append(files, f)
	}
	judged := judge(work, list)
	for _, f := range files {
		t.Files++
		var sides [2]parsed
		for i := range sides {
			if p := judged[f.judged[i]]; p != nil {
				sides[i] = *p
			}
		}
		if sides[0].bad || sides[1].bad {
			t.Rejected++
			continue
		}
		results := [2]lang.Result{extract(f.path, f.src[0]), extract(f.path, f.src[1])}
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
		var at [2]int
		ok, why, line := true, "", 0
		for side, s := range []*lang.Symbol{e.Before, e.After} {
			at[side] = -1
			if s == nil {
				continue
			}
			line = s.Line
			if at[side] = find(&sides[side], *s); at[side] < 0 {
				ok, why = false, "no judge declaration of the name on the line"
			}
		}
		if ok {
			// differs: the judge has more of this declaration, headers
			// included, on this side than on the other.
			differs := func(side int) bool {
				d := sides[side].decls[at[side]]
				k := [3]string{d.id, d.own, d.heads}
				return headed[side][k] > headed[1-side][k]
			}
			switch e.Kind {
			case "added":
				ok, why = unmatched[1][at[1]] || differs(1), "the judge has it on both sides"
			case "removed":
				ok, why = unmatched[0][at[0]] || differs(0), "the judge has it on both sides"
			default:
				ok, why = differs(0) && differs(1), "judge tokens and headers are equal"
				if ok && !unmatched[0][at[0]] && !unmatched[1][at[1]] {
					t.HeadsOnly++
				}
			}
		}
		if !ok {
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

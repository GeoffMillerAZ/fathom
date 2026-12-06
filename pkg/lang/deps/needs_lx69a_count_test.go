package deps_test

// LX-69a phase 1 (issue 440): the count C1 to C7 before any product code. A
// test-only harness, opt-in: FATHOM_LX69A_COUNT names a JSON spec of scratch
// trees (a copy of the tracked tree, and the same with a whole mirror from
// the repository's public history) with the reasons kit-closure.sh --reasons
// printed for each kit. The harness carries its own reading of the design
// note's W1 to W4 (a walk of the tree outside the provider and the excluded
// paths, the W2 occurrence, the W3 and W4 classes), compares it with the
// script's reason (c), and writes the counts to the spec's output path,
// provider paths relative to the mirror. The reading is
// docs/bench/readings/library-excellence/lx-69a-written-paths.md.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

type lx69aKit struct {
	Name    string   `json:"name"`
	Cmd     string   `json:"cmd"`
	Reasons string   `json:"reasons"`
	Keep    string   `json:"keep"`
	Whole   string   `json:"whole"`   // the tree with the whole mirror (C5)
	Exclude []string `json:"exclude"` // third_party and SCAN_EXCLUDE, testdata directories expanded
}

type lx69aSpec struct {
	Out  string     `json:"out"`
	Tree string     `json:"tree"`
	Kits []lx69aKit `json:"kits"`
}

// The W2 byte classes.
func lx69aStop(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '\v', '\f', '\r', ']', '[', '"', '\'', '`', '(', ')', ':', ',', ';', '<', '>', '|', '#', '{', '}', '$', '\\':
		return true
	}
	return false
}

func lx69aPathByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_' || b == '-' || b == '.' || b == '/'
}

type lx69aOcc struct {
	text string
	file string
	line int
	cut  byte
}

// lx69aScan finds the W2 occurrences of prefix in data.
func lx69aScan(data []byte, prefix, file string) []lx69aOcc {
	var out []lx69aOcc
	p := []byte(prefix + "/")
	for from := 0; ; {
		i := bytes.Index(data[from:], p)
		if i < 0 {
			return out
		}
		i += from
		from = i + 1
		if i > 0 && lx69aPathByte(data[i-1]) {
			continue
		}
		j := i + len(p)
		for j < len(data) && !lx69aStop(data[j]) {
			j++
		}
		if j == i+len(p) {
			continue
		}
		var cut byte
		if j < len(data) {
			cut = data[j]
		}
		text := strings.TrimRight(string(data[i:j]), "./")
		out = append(out, lx69aOcc{text: text, file: file, line: 1 + bytes.Count(data[:i], []byte("\n")), cut: cut})
	}
}

// lx69aScript is the script's reason (c) scan of one file: no boundary, the
// trailing dots then the trailing slashes removed.
func lx69aScript(data []byte, prefix string) map[string][]int {
	out := map[string][]int{}
	p := []byte(prefix + "/")
	for from := 0; ; {
		i := bytes.Index(data[from:], p)
		if i < 0 {
			return out
		}
		i += from
		j := i + len(p)
		for j < len(data) && !lx69aStop(data[j]) {
			j++
		}
		if j == i+len(p) {
			from = i + 1
			continue
		}
		from = j
		text := strings.TrimRight(strings.TrimRight(string(data[i:j]), "."), "/")
		out[text] = append(out[text], i)
	}
}

// The W3 and W4 classes.
const (
	lx69aKept     = "kept"
	lx69aGo       = "go"
	lx69aDir      = "directory"
	lx69aPattern  = "pattern"
	lx69aMissing  = "missing"
	lx69aLink     = "link"
	lx69aIrregule = "irregular"
)

func lx69aClass(fsys fs.FS, provider string, o lx69aOcc) (string, string) {
	if strings.ContainsAny(o.text, "*?") || o.cut == '[' || o.cut == '{' || o.cut == '$' {
		return lx69aPattern, ""
	}
	if slices.Contains(strings.Split(o.text, "/"), "..") {
		return lx69aPattern, ""
	}
	clean := path.Clean(o.text)
	if clean == provider {
		return lx69aDir, clean
	}
	rest := strings.Split(strings.TrimPrefix(clean, provider+"/"), "/")
	cur := provider
	for i, seg := range rest {
		cur += "/" + seg
		info, err := fs.Lstat(fsys, cur)
		if err != nil {
			return lx69aMissing, clean
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return lx69aLink, clean
		}
		if i < len(rest)-1 && !info.IsDir() {
			return lx69aMissing, clean
		}
		if i == len(rest)-1 {
			switch {
			case info.IsDir():
				return lx69aDir, clean
			case !info.Mode().IsRegular():
				return lx69aIrregule, clean
			case strings.HasSuffix(clean, ".go"):
				return lx69aGo, clean
			}
		}
	}
	return lx69aKept, clean
}

type lx69aRead struct {
	occ     []lx69aOcc
	unread  map[string]string // file -> reason
	read    map[string]bool
	files   int
	bytes   int64
	elapsed time.Duration
}

// lx69aWalk is W1: every regular file under the root outside the provider
// and the excluded paths, .git directories skipped, no symlink followed, a
// file over the byte limit or holding a NUL byte unread.
func lx69aWalk(t *testing.T, fsys fs.FS, provider string, exclude []string) *lx69aRead {
	start := time.Now()
	r := &lx69aRead{unread: map[string]string{}, read: map[string]bool{}}
	excluded := func(p string) bool {
		if p == provider {
			return true
		}
		for _, e := range exclude {
			if p == e {
				return true
			}
		}
		return false
	}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			r.unread[p] = "unreadable"
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p != "." && (d.Name() == ".git" || excluded(p)) {
				return fs.SkipDir
			}
			return nil
		}
		if excluded(p) || !d.Type().IsRegular() {
			return nil
		}
		if r.files >= deps.DefaultNeedsMaxFiles {
			r.unread[p] = "max_files"
			return nil
		}
		r.files++
		f, err := fsys.Open(p)
		if err != nil {
			r.unread[p] = "unreadable"
			return nil
		}
		data, err := io.ReadAll(io.LimitReader(f, deps.NeedsMaxFileBytes+1))
		_ = f.Close()
		r.bytes += int64(len(data))
		switch {
		case err != nil:
			r.unread[p] = "unreadable"
		case len(data) > deps.NeedsMaxFileBytes:
			r.unread[p] = "max_file_bytes"
		case bytes.IndexByte(data, 0) >= 0:
			r.unread[p] = "nul byte"
		default:
			r.read[p] = true
			r.occ = append(r.occ, lx69aScan(data, provider, p)...)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	r.elapsed = time.Since(start)
	return r
}

type lx69aResult struct {
	byClass map[string][]lx69aOcc
	kept    map[string][]lx69aOcc // provider file -> occurrences that keep it
}

func lx69aClassify(fsys fs.FS, provider string, r *lx69aRead) *lx69aResult {
	res := &lx69aResult{byClass: map[string][]lx69aOcc{}, kept: map[string][]lx69aOcc{}}
	for _, o := range r.occ {
		c, clean := lx69aClass(fsys, provider, o)
		res.byClass[c] = append(res.byClass[c], o)
		if c == lx69aKept {
			res.kept[clean] = append(res.kept[clean], o)
		}
	}
	return res
}

func lx69aRel(provider, p string) string { return strings.TrimPrefix(p, provider+"/") }

func TestLX69aCount(t *testing.T) {
	specPath := os.Getenv("FATHOM_LX69A_COUNT")
	if specPath == "" {
		t.Skip("FATHOM_LX69A_COUNT names the phase 1 spec (issue 440); opt-in")
	}
	var spec lx69aSpec
	b, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &spec); err != nil {
		t.Fatal(err)
	}
	var w strings.Builder
	root, err := os.OpenRoot(spec.Tree)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	fsys := root.FS()
	for _, k := range spec.Kits {
		lx69aCountKit(t, &w, fsys, k)
	}
	// C6: no exclusion at all, both keep lists.
	keepLists := []string{}
	for _, k := range spec.Kits {
		keepLists = append(keepLists, k.Keep)
	}
	for _, k := range spec.Kits {
		provider := "third_party/" + k.Name
		start := time.Now()
		r := lx69aWalk(t, fsys, provider, nil)
		res := lx69aClassify(fsys, provider, r)
		withEx := lx69aClassify(fsys, provider, lx69aWalk(t, fsys, provider, k.Exclude))
		var byKeep, onlyKeep, onlyKeepNew int
		for f, occs := range res.kept {
			named, other := false, false
			for _, o := range occs {
				if slices.Contains(keepLists, o.file) {
					named = true
				} else {
					other = true
				}
			}
			if named {
				byKeep++
			}
			if named && !other {
				onlyKeep++
				if withEx.kept[f] == nil {
					onlyKeepNew++
				}
			}
		}
		fmt.Fprintf(&w, "## C6 %s (no exclusion)\n\nkept=%d named-by-a-keep-list=%d kept-only-by-the-keep-lists=%d of-those-not-kept-with-the-exclusions=%d (with the exclusions kept=%d) seconds=%.2f\n\n",
			k.Name, len(res.kept), byKeep, onlyKeep, onlyKeepNew, len(withEx.kept), time.Since(start).Seconds())
	}
	if err := os.WriteFile(spec.Out, []byte(w.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func lx69aCountKit(t *testing.T, w *strings.Builder, fsys fs.FS, k lx69aKit) {
	provider := "third_party/" + k.Name
	r := lx69aWalk(t, fsys, provider, k.Exclude)
	res := lx69aClassify(fsys, provider, r)
	fmt.Fprintf(w, "## %s\n\nexclude: %s\n\n", k.Name, strings.Join(k.Exclude, " "))
	// C1.
	fmt.Fprintf(w, "C1 occurrences=%d files-read=%d", len(r.occ), r.files)
	for _, c := range []string{lx69aKept, lx69aGo, lx69aDir, lx69aPattern, lx69aMissing, lx69aLink, lx69aIrregule} {
		fmt.Fprintf(w, " %s=%d", c, len(res.byClass[c]))
	}
	fmt.Fprintf(w, " distinct-kept-files=%d\n", len(res.kept))
	unreadBy := map[string][]string{}
	for f, why := range r.unread {
		unreadBy[why] = append(unreadBy[why], f)
	}
	for _, why := range slices.Sorted(maps.Keys(unreadBy)) {
		files := unreadBy[why]
		slices.Sort(files)
		fmt.Fprintf(w, "  unread %s=%d\n", why, len(files))
		for _, f := range files {
			fmt.Fprintf(w, "    %s\n", f)
		}
	}
	for _, c := range []string{lx69aGo, lx69aDir, lx69aPattern, lx69aMissing, lx69aLink, lx69aIrregule} {
		occs := res.byClass[c]
		sort.Slice(occs, func(i, j int) bool {
			if occs[i].text != occs[j].text {
				return occs[i].text < occs[j].text
			}
			if occs[i].file != occs[j].file {
				return occs[i].file < occs[j].file
			}
			return occs[i].line < occs[j].line
		})
		for _, o := range occs {
			cut := ""
			if o.cut != 0 && (o.cut == '[' || o.cut == '{' || o.cut == '$') {
				cut = " cut at " + string(o.cut)
			}
			fmt.Fprintf(w, "  %s %s at %s:%d%s\n", c, lx69aRel(provider, o.text), o.file, o.line, cut)
		}
	}
	// The script's reasons by path.
	reasons := map[string]map[string]bool{}
	cLines := map[string][]string{} // path -> naming files of its (c) lines
	for _, l := range lx68Lines(t, k.Reasons) {
		f := strings.Split(l, "\t")
		if len(f) < 3 {
			t.Fatalf("reasons line %q", l)
		}
		if reasons[f[1]] == nil {
			reasons[f[1]] = map[string]bool{}
		}
		reasons[f[1]][f[0]] = true
		if f[0] == "c" {
			cLines[f[1]] = append(cLines[f[1]], f[2])
		}
	}
	scriptRefs := map[string]map[string][]int{}
	contents := map[string][]byte{}
	refsOf := func(src string) map[string][]int {
		if m, ok := scriptRefs[src]; ok {
			return m
		}
		data, err := fs.ReadFile(fsys, src)
		if err != nil {
			t.Fatal(err)
		}
		contents[src] = data
		scriptRefs[src] = lx69aScript(data, provider)
		return scriptRefs[src]
	}
	// C2.
	var exact, notExact []string
	for p, srcs := range cLines {
		ok := true
		for _, src := range srcs {
			if _, hit := refsOf(src)[p]; !hit {
				ok = false
			}
		}
		if ok {
			exact = append(exact, p)
		} else {
			notExact = append(notExact, p)
		}
	}
	slices.Sort(exact)
	slices.Sort(notExact)
	missBy := map[string][]string{}
	keptC2 := 0
	for _, p := range exact {
		if res.kept[p] != nil {
			keptC2++
			continue
		}
		class, detail := lx69aMiss(p, cLines[p], r, refsOf, contents)
		missBy[class] = append(missBy[class], lx69aRel(provider, p)+detail)
	}
	fmt.Fprintf(w, "C2 c-paths=%d exact=%d not-exact=%d kept-by-W3=%d missed=%d\n", len(cLines), len(exact), len(notExact), keptC2, len(exact)-keptC2)
	for _, c := range slices.Sorted(maps.Keys(missBy)) {
		fmt.Fprintf(w, "  miss %s=%d\n", c, len(missBy[c]))
		for _, p := range missBy[c] {
			fmt.Fprintf(w, "    %s\n", p)
		}
	}
	for _, p := range notExact {
		fmt.Fprintf(w, "  not-exact %s (W3 keeps: %v)\n", lx69aRel(provider, p), res.kept[p] != nil)
	}
	// C3.
	var c3 []string
	for p := range res.kept {
		if !reasons[p]["c"] {
			c3 = append(c3, p)
		}
	}
	slices.Sort(c3)
	fmt.Fprintf(w, "C3 kept-without-c=%d\n", len(c3))
	for _, p := range c3 {
		var at []string
		for _, o := range res.kept[p] {
			at = append(at, fmt.Sprintf("%s:%d", o.file, o.line))
		}
		fmt.Fprintf(w, "  %s reasons=%s named at %s\n", lx69aRel(provider, p), strings.Join(slices.Sorted(mapKeys(reasons[p])), ","), strings.Join(at, " "))
	}
	// C4: the adoption script's declared file and the check.
	var decl strings.Builder
	for _, p := range slices.Sorted(maps.Keys(reasons)) {
		rs := reasons[p]
		if !lx69aOnlyAB(rs) {
			fmt.Fprintf(&decl, "%s\tkit-closure.sh: %s\n", p, strings.Join(slices.Sorted(mapKeys(rs)), ","))
		}
	}
	rep, err := deps.Needs(context.Background(), fsys, deps.NeedsOptions{
		Provider: provider, Entries: []string{provider + "/" + k.Cmd}, Check: true, Declared: []byte(decl.String()),
	})
	if err != nil {
		t.Fatal(err)
	}
	var c4Go int
	var c4Proved []string
	stay := map[string][]string{}
	for _, d := range rep.Check.Declared {
		if strings.HasSuffix(d.Path, ".go") {
			c4Go++
		}
		if res.kept[d.Path] != nil {
			c4Proved = append(c4Proved, d.Path)
			continue
		}
		rs := maps.Clone(reasons[d.Path])
		delete(rs, "c")
		key := strings.Join(slices.Sorted(mapKeys(rs)), ",")
		if key == "" {
			key = "c only"
		}
		stay[key] = append(stay[key], d.Path)
	}
	fmt.Fprintf(w, "C4 verdict=%s declared-lines=%d declared-unproven=%d (Go %d) W3-proves=%d stay=%d redundant-before=%d\n",
		rep.Check.Verdict, strings.Count(decl.String(), "\n"), len(rep.Check.Declared), c4Go, len(c4Proved), len(rep.Check.Declared)-len(c4Proved), rep.Check.Counts.Redundant)
	for _, key := range slices.Sorted(maps.Keys(stay)) {
		goN := 0
		for _, p := range stay[key] {
			if strings.HasSuffix(p, ".go") {
				goN++
			}
		}
		fmt.Fprintf(w, "  stay remaining-reasons=%s %d (Go %d)\n", key, len(stay[key]), goN)
		if key == "c only" {
			for _, p := range stay[key] {
				fmt.Fprintf(w, "    %s\n", lx69aRel(provider, p))
			}
		}
	}
	// C5: the whole mirror.
	if k.Whole != "" {
		wroot, err := os.OpenRoot(k.Whole)
		if err != nil {
			t.Fatal(err)
		}
		defer wroot.Close()
		wfs := wroot.FS()
		wr := lx69aWalk(t, wfs, provider, k.Exclude)
		wres := lx69aClassify(wfs, provider, wr)
		keep := map[string]bool{}
		kb, err := fs.ReadFile(fsys, k.Keep)
		if err != nil {
			t.Fatal(err)
		}
		for l := range strings.SplitSeq(strings.TrimSpace(string(kb)), "\n") {
			keep[l] = true
		}
		var removed []string
		for p := range wres.kept {
			if !keep[p] {
				removed = append(removed, p)
			}
		}
		slices.Sort(removed)
		fmt.Fprintf(w, "C5 whole-mirror kept=%d removed-by-the-reduction-and-kept=%d\n", len(wres.kept), len(removed))
		for _, p := range removed {
			var at []string
			for _, o := range wres.kept[p] {
				at = append(at, fmt.Sprintf("%s:%d", o.file, o.line))
			}
			fmt.Fprintf(w, "  %s named at %s\n", lx69aRel(provider, p), strings.Join(at, " "))
		}
	}
	// C7.
	fmt.Fprintf(w, "C7 files-read=%d bytes-read=%d seconds=%.2f\n\n", r.files, r.bytes, r.elapsed.Seconds())
}

func lx69aOnlyAB(rs map[string]bool) bool {
	for r := range rs {
		if r != "a" && r != "b" {
			return false
		}
	}
	return len(rs) > 0
}

// lx69aMiss classes a C2 file W3 does not keep: a Go file, a relative
// spelling, a prefix other than the tree root, named only in an excluded or
// unread file, or other.
func lx69aMiss(p string, srcs []string, r *lx69aRead, refsOf func(string) map[string][]int, contents map[string][]byte) (string, string) {
	if strings.HasSuffix(p, ".go") {
		return "go file (W3b)", ""
	}
	var rel, other []string
	allExcluded := true
	for _, src := range srcs {
		if r.read[src] {
			allExcluded = false
		}
		for _, at := range refsOf(src)[p] {
			data := contents[src]
			j := at
			for j > 0 && lx69aPathByte(data[j-1]) {
				j--
			}
			pre := string(data[j:at])
			if pre == "" {
				continue
			}
			if strings.Trim(pre, "./") == "" {
				rel = append(rel, fmt.Sprintf("%s %q", src, pre))
			} else {
				other = append(other, fmt.Sprintf("%s %q", src, pre))
			}
		}
	}
	switch {
	case len(rel) > 0 && len(other) == 0:
		return "relative spelling", " (" + strings.Join(slices.Compact(rel), "; ") + ")"
	case len(other) > 0:
		return "prefix other than the tree root", " (" + strings.Join(slices.Compact(other), "; ") + ")"
	case allExcluded:
		var why []string
		for _, src := range srcs {
			why = append(why, src+" "+lx69aOr(r.unread[src], "excluded"))
		}
		return "named only in an excluded or unread file", " (" + strings.Join(why, "; ") + ")"
	}
	return "other", " (" + strings.Join(srcs, "; ") + ")"
}

func lx69aOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

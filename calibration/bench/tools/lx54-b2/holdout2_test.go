package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/scanner"
	"go/token"
	"maps"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type holdoutPin struct {
	Name    string `json:"name"`
	Ref     string `json:"ref"`
	Tag     string `json:"tag_object"`
	Commit  string `json:"commit"`
	GoFiles int    `json:"go_files"`
}

type sourceBlob struct {
	path  string
	src   []byte
	nodes []declaration
	facts map[span]lang.Symbol
}

type nodeSite struct {
	file, node int
}

type barTally struct {
	pool, matched, sameStream, ungraded, excluded int
}

type holdoutTally struct {
	b2, b3, b5, b6                     barTally
	b5Files, b6Insertions, b6LongSkips int
	misses                             map[string]int
}

func (a barTally) plus(b barTally) barTally {
	return barTally{a.pool + b.pool, a.matched + b.matched, a.sameStream + b.sameStream, a.ungraded + b.ungraded, a.excluded + b.excluded}
}

func (a holdoutTally) plus(b holdoutTally) holdoutTally {
	combined := maps.Clone(a.misses)
	for shape, count := range b.misses {
		combined[shape] += count
	}
	return holdoutTally{a.b2.plus(b.b2), a.b3.plus(b.b3), a.b5.plus(b.b5), a.b6.plus(b.b6),
		a.b5Files + b.b5Files, a.b6Insertions + b.b6Insertions, a.b6LongSkips + b.b6LongSkips, combined}
}

func loadHoldout(ctx context.Context, root string, pin holdoutPin) ([]sourceBlob, error) {
	_, dir, ok := strings.Cut(pin.Name, "/")
	if !ok || dir == "" {
		return nil, fmt.Errorf("invalid holdout subject name")
	}
	git := func(args ...string) ([]byte, error) {
		return command(ctx, nil, "git", append([]string{"-C", filepath.Join(root, dir)}, args...)...)
	}
	tag := pin.Tag
	if tag == "" {
		tag = pin.Commit
	}
	for ref, expected := range map[string]string{"refs/tags/" + pin.Ref: tag, "refs/tags/" + pin.Ref + "^{commit}": pin.Commit} {
		got, err := git("rev-parse", ref)
		if err != nil || strings.TrimSpace(string(got)) != expected {
			return nil, fmt.Errorf("release ref did not match the pin")
		}
	}
	tree, err := git("ls-tree", "-r", "-z", pin.Commit)
	if err != nil {
		return nil, fmt.Errorf("pinned tree unavailable")
	}
	var blobs []sourceBlob
	for _, entry := range bytes.Split(tree, []byte{0}) {
		meta, path, ok := strings.Cut(string(entry), "\t")
		if !ok || !strings.HasSuffix(path, ".go") {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) != 3 || fields[1] != "blob" || (fields[0] != "100644" && fields[0] != "100755") {
			continue
		}
		blobs = append(blobs, sourceBlob{path: path, src: []byte(fields[2])})
	}
	if len(blobs) != pin.GoFiles {
		return nil, fmt.Errorf("whole Go tree count %d differs from registered %d", len(blobs), pin.GoFiles)
	}
	for i := range blobs {
		blob := &blobs[i]
		blob.src, err = git("cat-file", "blob", string(blob.src))
		if err != nil {
			return nil, fmt.Errorf("a pinned Go blob was unavailable")
		}
		blob.nodes, err = declarations(blob.src)
		if err != nil {
			return nil, fmt.Errorf("a pinned Go blob failed the native parse")
		}
	}
	return blobs, nil
}

type locatedToken struct {
	lexeme
	start, end int
}

func locations(src []byte) []locatedToken {
	file := token.NewFileSet().AddFile("", -1, len(src))
	var s scanner.Scanner
	s.Init(file, src, nil, scanner.ScanComments)
	var out []locatedToken
	for {
		pos, kind, text := s.Scan()
		if kind == token.EOF {
			return out
		}
		if kind == token.SEMICOLON && text == "\n" {
			continue
		}
		start := file.Offset(pos)
		width := len(text)
		if width == 0 {
			width = len(kind.String())
		}
		// The native scanner strips carriage returns in raw literal and
		// comment text. Count them in the physical span.
		for end := start; end < start+width && end < len(src); end++ {
			if src[end] == '\r' && (kind == token.COMMENT || kind == token.STRING) {
				width++
			}
		}
		out = append(out, locatedToken{lexeme{kind, text}, start, start + width})
	}
}

func substitute(old []byte, start, end int, text string) []byte {
	out := make([]byte, 0, len(old)+len(text)-(end-start))
	out = append(out, old[:start]...)
	out = append(out, text...)
	return append(out, old[end:]...)
}

func tokenMutation(site locatedToken) (string, bool) {
	switch site.kind {
	case token.IDENT:
		return site.text + "x", true
	case token.STRING:
		if len(site.text) >= 2 {
			return site.text[:1] + "x" + site.text[1:], true
		}
	case token.INT:
		last := len(site.text) - 1
		if last >= 0 && site.text[last] >= '0' && site.text[last] <= '9' {
			return site.text[:last] + strconv.Itoa(int(site.text[last]-'0'+1)%10), true
		}
	}
	return "", false
}

func oneTokenChanged(a, b []lexeme) bool {
	if len(a) != len(b) {
		return false
	}
	differences := 0
	for i, old := range a {
		if old.kind != b[i].kind {
			return false
		}
		if old.text != b[i].text {
			differences++
		}
	}
	return differences == 1
}

func identicalValues(a, b lang.Symbol) bool {
	return a.SignatureFingerprint == b.SignatureFingerprint && a.BodyFingerprint == b.BodyFingerprint
}

func gradeMutation(ctx context.Context, reader *lang.Reader, f sourceBlob, n declaration, rng *rand.Rand) (out barTally) {
	regions := []span{n.signature}
	if n.hasBody {
		regions = append(regions, n.body)
	}
	for _, j := range rng.Perm(len(regions)) {
		region := regions[j]
		old := f.src[region.start:region.end]
		tokens := locations(old)
		beforeStream, _, _ := scan(old)
		for _, i := range rng.Perm(len(tokens)) {
			site := tokens[i]
			text, ok := tokenMutation(site)
			if !ok || site.end > len(old) {
				continue
			}
			mut := substitute(f.src, region.start+site.start, region.start+site.end, text)
			if _, err := declarations(mut); err != nil {
				continue
			}
			delta := len(text) - (site.end - site.start)
			afterStream, _, err := scan(mut[region.start : region.end+delta])
			if err != nil {
				continue
			}
			out.pool = 1
			if slices.Equal(beforeStream, afterStream) {
				out.sameStream = 1
				return
			}
			if !oneTokenChanged(beforeStream, afterStream) {
				out.ungraded = 1
				return
			}
			mutated, err := read(ctx, reader, f.path, mut)
			original := f.facts[n.span]
			next := mutated[span{n.start, n.end + delta}]
			if err != nil || !valid(original, n) || !valid(next, n) {
				out.ungraded = 1
				return
			}
			if j == 0 && original.SignatureFingerprint != next.SignatureFingerprint ||
				j == 1 && original.BodyFingerprint != next.BodyFingerprint {
				out.matched = 1
			}
			return
		}
	}
	return
}

func lineStarts(src []byte) []int {
	var sites []int
	tokens := locations(src)
	cursor := 0
	hasBOM := bytes.HasPrefix(src, []byte{0xef, 0xbb, 0xbf})
	for start := 0; start < len(src); {
		for cursor < len(tokens) && tokens[cursor].end <= start {
			cursor++
		}
		if (start != 0 || !hasBOM) && (cursor == len(tokens) || start <= tokens[cursor].start) {
			sites = append(sites, start)
		}
		relativeEnd := bytes.IndexByte(src[start:], '\n')
		if relativeEnd < 0 {
			break
		}
		start += relativeEnd + 1
	}
	return sites
}

func gradeDirectives(ctx context.Context, reader *lang.Reader, f sourceBlob, sites []int, rng *rand.Rand) barTally {
	indices := rng.Perm(len(sites))[:20]
	chosen := make([]int, len(indices))
	for i, j := range indices {
		chosen[i] = sites[j]
	}
	slices.Sort(chosen)
	type injection struct {
		at   int
		text string
	}
	var edits []injection
	mut := f.src
	for i := len(chosen) - 1; i >= 0; i-- {
		e := injection{chosen[i], fmt.Sprintf("//line generated_%d.go:%d\n", i, 1000+i)}
		edits = append(edits, e)
		mut = substitute(mut, e.at, e.at, e.text)
	}
	inserted, err := read(ctx, reader, f.path, mut)
	restored := mut
	for i := len(edits) - 1; i >= 0; i-- {
		e := edits[i]
		restored = substitute(restored, e.at, e.at+len(e.text), "")
	}
	removed, restoreErr := read(ctx, reader, f.path, restored)
	out := barTally{pool: len(f.nodes)}
	if err != nil || restoreErr != nil || !bytes.Equal(f.src, restored) {
		out.ungraded = out.pool
		return out
	}
	for _, n := range f.nodes {
		key := n.span
		for _, e := range edits {
			if e.at <= n.start {
				key.start += len(e.text)
			}
			if e.at < n.end {
				key.end += len(e.text)
			}
		}
		a, b, c := f.facts[n.span], inserted[key], removed[n.span]
		if !valid(a, n) || !valid(b, n) || !valid(c, n) {
			out.ungraded++
		} else if identicalValues(a, b) && identicalValues(a, c) {
			out.matched++
		}
	}
	return out
}

func gradeComments(ctx context.Context, reader *lang.Reader, f sourceBlob, n declaration) (out barTally, insertions int) {
	out.pool = 1
	original := f.facts[n.span]
	if !valid(original, n) {
		out.ungraded = 1
		return
	}
	nodeText := f.src[n.start:n.end]
	before, _, err := scan(nodeText)
	if err != nil {
		out.ungraded = 1
		return
	}
	var boundaries []int
	for _, site := range locations(nodeText) {
		if site.kind != token.COMMENT && site.end < len(nodeText) {
			boundaries = append(boundaries, site.end)
		}
	}
	allEqual := len(boundaries) > 0
	for _, at := range boundaries {
		comment := "/*c*/"
		if nodeText[at-1] == '/' {
			comment = " /*c*/"
		}
		variant := substitute(nodeText, at, at, comment)
		after, _, err := scan(variant)
		insertions++
		if err != nil || !slices.Equal(before, after) {
			out.ungraded = 1
			allEqual = false
			continue
		}
		full := n.start + at
		mut := substitute(f.src, full, full, comment)
		facts, err := read(ctx, reader, f.path, mut)
		next := facts[span{n.start, n.end + len(comment)}]
		if err != nil || !valid(next, n) {
			out.ungraded = 1
			allEqual = false
		} else if !identicalValues(original, next) {
			allEqual = false
		}
	}
	if allEqual {
		out.matched = 1
	}
	return
}

func selectedFileLines(blobs []sourceBlob) int {
	eligible := 0
	for _, f := range blobs {
		if len(f.nodes) >= 20 && len(lineStarts(f.src)) >= 20 {
			eligible++
		}
	}
	return eligible
}

// gradeSymbolReformat applies the T35 guard to each declaration span.
func gradeSymbolReformat(ctx context.Context, reader *lang.Reader, printer string, f sourceBlob) (barTally, bool) {
	var result barTally
	_, sites, err := scan(f.src)
	if err != nil {
		return result, false
	}
	unformatted := unformat(f.src, sites)
	printed, err := command(ctx, unformatted, printer)
	if err != nil {
		return result, false
	}
	before, err := declarations(unformatted)
	if err != nil {
		return result, false
	}
	after, err := declarations(printed)
	if err != nil || len(before) != len(after) || len(before) != len(f.nodes) {
		return result, false
	}
	left, leftErr := read(ctx, reader, f.path, unformatted)
	right, rightErr := read(ctx, reader, f.path, printed)
	for i, a := range before {
		b, orig := after[i], f.nodes[i]
		if a.kind != b.kind || a.name != b.name || a.hasBody != b.hasBody ||
			orig.kind != a.kind || orig.name != a.name || orig.hasBody != a.hasBody {
			return result, false
		}
		unformattedText := unformatted[a.start:a.end]
		printedText := printed[b.start:b.end]
		if bytes.Equal(unformattedText, printedText) {
			continue
		}
		result.pool++
		sourceTokens, _, sourceErr := scan(f.src[orig.start:orig.end])
		unformattedTokens, _, unformattedErr := scan(unformattedText)
		printedTokens, _, printedErr := scan(printedText)
		if sourceErr != nil || unformattedErr != nil || printedErr != nil || !slices.Equal(sourceTokens, unformattedTokens) {
			result.ungraded++
			continue
		}
		if !slices.Equal(sourceTokens, printedTokens) {
			result.excluded++
			continue
		}
		x, y := left[a.span], right[b.span]
		if leftErr != nil || rightErr != nil || !valid(x, a) || !valid(y, b) {
			result.ungraded++
		} else if identicalValues(x, y) {
			result.matched++
		}
	}
	return result, true
}

type commentSampler struct {
	blobs []sourceBlob
	nodes []nodeSite
	order []int
	next  int
}

func (s *commentSampler) take(ctx context.Context, reader *lang.Reader, total *holdoutTally, quota int) {
	for total.b6.pool < quota && s.next < len(s.order) {
		site := s.nodes[s.order[s.next]]
		s.next++
		f := s.blobs[site.file]
		n := f.nodes[site.node]
		if countWrittenTokens(f.src[n.start:n.end]) > 2000 {
			total.b6LongSkips++
			continue
		}
		got, insertions := gradeComments(ctx, reader, f, n)
		if got.ungraded != 0 {
			got.pool = 0
			total.misses["B6 ungraded block comment inside "+n.kind]++
		} else if got.matched != got.pool {
			total.misses["B6 changed value after a block comment inside "+n.kind]++
		}
		total.b6 = total.b6.plus(got)
		total.b6Insertions += insertions
	}
}

func countWrittenTokens(src []byte) int {
	count := 0
	for _, site := range locations(src) {
		if site.kind != token.COMMENT {
			count++
		}
	}
	return count
}

func gradeHoldout(ctx context.Context, reader *lang.Reader, printer string, blobs []sourceBlob, b5Quota int) (holdoutTally, commentSampler) {
	out := holdoutTally{misses: make(map[string]int)}
	var nodes []nodeSite
	for i := range blobs {
		f := &blobs[i]
		got, complete := gradeSymbolReformat(ctx, reader, printer, *f)
		out.b2 = out.b2.plus(got)
		if !complete {
			out.misses["B2 file stopped before complete span matching"]++
		}
		if missed := got.pool - got.matched - got.excluded; missed > 0 {
			out.misses["B2 comparable span missing or unequal"] += missed
		}
		f.facts, _ = read(ctx, reader, f.path, f.src)
		for j := range f.nodes {
			nodes = append(nodes, nodeSite{i, j})
		}
	}

	rng := rand.New(rand.NewSource(54))
	for _, i := range rng.Perm(len(nodes)) {
		if out.b3.pool >= 500 {
			break
		}
		site := nodes[i]
		f := blobs[site.file]
		n := f.nodes[site.node]
		got := gradeMutation(ctx, reader, f, n, rng)
		out.b3 = out.b3.plus(got)
		if got.pool > got.matched+got.sameStream {
			out.misses["B3 M1 regional check on "+n.kind]++
		}
	}

	rng = rand.New(rand.NewSource(54))
	for _, i := range rng.Perm(len(blobs)) {
		if out.b5Files == b5Quota {
			break
		}
		f := blobs[i]
		sites := lineStarts(f.src)
		if len(f.nodes) < 20 || len(sites) < 20 {
			continue
		}
		got := gradeDirectives(ctx, reader, f, sites, rng)
		out.b5 = out.b5.plus(got)
		if got.pool > got.matched {
			out.misses["B5 symbol in a file with line-directive edits"] += got.pool - got.matched
		}
		out.b5Files++
	}

	rng = rand.New(rand.NewSource(54))
	return out, commentSampler{blobs: blobs, nodes: nodes, order: rng.Perm(len(nodes))}
}

func TestGoFingerprintHoldout2(t *testing.T) {
	root := os.Getenv("FATHOM_LX54_HOLDOUT2")
	if root == "" {
		t.Skip("set FATHOM_LX54_HOLDOUT2 to the registered T35 bare clones for the authorized replay")
	}
	if runtime.Version() != "go1.27.3" {
		t.Fatalf("need pinned Go 1.27.3, have %s", runtime.Version())
	}
	pinData, err := os.ReadFile("holdout2-pins.json")
	if err != nil {
		t.Fatal(err)
	}
	var pins []holdoutPin
	if err := json.Unmarshal(pinData, &pins); err != nil || len(pins) != 2 {
		t.Fatalf("need exactly the two registered pins: %v", err)
	}
	ctx := context.Background()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	printer := filepath.Join(runtime.GOROOT(), "bin", "gofmt")
	binary, err := os.ReadFile(printer)
	if err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(binary))
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" && digest != printerSHA {
		t.Fatalf("unexpected pinned printer digest %s", digest)
	}
	t.Logf("printer %s %s/%s %s", runtime.Version(), runtime.GOOS, runtime.GOARCH, digest)
	first, err := loadHoldout(ctx, root, pins[0])
	if err != nil {
		t.Fatalf("%s: %v", pins[0].Name, err)
	}
	second, err := loadHoldout(ctx, root, pins[1])
	if err != nil {
		t.Fatalf("%s: %v", pins[1].Name, err)
	}
	capacityFirst, capacitySecond := selectedFileLines(first), selectedFileLines(second)
	n1, n2 := min(5, capacityFirst), min(5, capacitySecond)
	for n1+n2 < 10 && n1 < capacityFirst {
		n1++
	}
	for n1+n2 < 10 && n2 < capacitySecond {
		n2++
	}
	type runResult struct {
		tally   holdoutTally
		sampler commentSampler
	}
	firstResult := make(chan runResult, 1)
	grade := func(files []sourceBlob, quota int) runResult {
		tally, sampler := gradeHoldout(ctx, reader, printer, files, quota)
		sampler.take(ctx, reader, &tally, 150)
		return runResult{tally, sampler}
	}
	go func() { firstResult <- grade(first, n1) }()
	secondResult := grade(second, n2)
	firstDone := <-firstResult
	a, b := firstDone.tally, secondResult.tally
	firstDone.sampler.take(ctx, reader, &a, 300-b.b6.pool)
	secondResult.sampler.take(ctx, reader, &b, 300-a.b6.pool)
	for _, row := range []struct {
		name  string
		tally holdoutTally
	}{{pins[0].Name, a}, {pins[1].Name, b}, {"pooled", a.plus(b)}} {
		g := row.tally
		t.Logf("%s B2=%+v B3=%+v B5=%+v files=%d B6=%+v insertions=%d overLimit=%d",
			row.name, g.b2, g.b3, g.b5, g.b5Files, g.b6, g.b6Insertions, g.b6LongSkips)
		for _, shape := range slices.Sorted(maps.Keys(g.misses)) {
			t.Logf("%s misses=%d %s", row.name, g.misses[shape], shape)
		}
	}
}

func TestHoldoutHarnessControls(t *testing.T) {
	ctx := t.Context()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	src := []byte("package p\nfunc f() string {\n" + strings.Repeat("\tx := 1\n\t_ = x / 2\n", 14) +
		"\treturn `raw\nline\ntext`\n}\n")
	nodes, err := declarations(src)
	if err != nil || len(nodes) != 1 {
		t.Fatalf("fixture has %d native declarations, parse error %v", len(nodes), err)
	}
	facts, err := read(ctx, reader, "fixture.go", src)
	if err != nil {
		t.Fatal(err)
	}
	f := sourceBlob{"fixture.go", src, nodes, facts}
	for _, at := range lineStarts(src) {
		if bytes.HasPrefix(src[at:], []byte("line\ntext`")) || bytes.HasPrefix(src[at:], []byte("text`")) {
			t.Fatal("line directive insertion site split a raw literal")
		}
	}
	rng := rand.New(rand.NewSource(54))
	for name, got := range map[string]barTally{
		"mutation":  gradeMutation(ctx, reader, f, nodes[0], rng),
		"directive": gradeDirectives(ctx, reader, f, lineStarts(src), rng),
	} {
		if got != (barTally{pool: 1, matched: 1}) {
			t.Errorf("%s control: %+v", name, got)
		}
	}
	comments, insertions := gradeComments(ctx, reader, f, nodes[0])
	if comments != (barTally{pool: 1, matched: 1}) || insertions < 50 {
		t.Errorf("comment control: %+v with %d insertions", comments, insertions)
	}
}

func TestHoldout2PerSymbolReformatControl(t *testing.T) {
	if runtime.Version() != "go1.27.3" {
		t.Skip("uses the pinned Go 1.27.3 formatter")
	}
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	src := []byte("package p\nfunc tokenChange() { _ = 1; }\nfunc whitespace() {\n\t_ = 2\n}\n")
	nodes, err := declarations(src)
	if err != nil {
		t.Fatal(err)
	}
	f := sourceBlob{path: "fixture.go", src: src, nodes: nodes}
	got, complete := gradeSymbolReformat(t.Context(), reader, filepath.Join(runtime.GOROOT(), "bin", "gofmt"), f)
	if !complete || got != (barTally{pool: 2, matched: 1, excluded: 1}) {
		t.Fatalf("per-symbol guard: %+v, complete=%t", got, complete)
	}
	if got := countWrittenTokens([]byte(strings.Repeat("x ", 2001))); got != 2001 {
		t.Fatalf("written-token size %d, want 2001", got)
	}
}

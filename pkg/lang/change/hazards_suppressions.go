package change

import (
	"bytes"
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const (
	dialectTerraform = "terraform"

	reasonSymbolUnknown  = "symbol-unknown"
	reasonUnreadableRule = "unreadable-rule"
	reasonSourceNotRead  = "source-not-read"
)

// marker is one suppression of one rule in one file. anchor is its trimmed
// source line, with the code line under a marker that stands alone. It and the
// lines of the side are compared and never printed.
type marker struct {
	path, tool, rule, symbol string
	// name is the symbol without its package, which a move to another
	// directory changes. A method keeps its type.
	name                  string
	anchor                string
	at, widened           int
	unreadable, terraform bool
	// code is the source before the marker on its line.
	code string
	// changed is a line the diff of the file removes or adds.
	changed bool
	// lines is the side the marker was read from and differs the diff's marks.
	lines   []string
	differs []bool
}

// movedBlockSize is the letters and digits git diff --color-moved asks of a
// block of lines before it marks it moved.
const movedBlockSize = 20

// maxBlockSize stops the walk of one block: a longer one ranks no higher.
const maxBlockSize = 2000

// blockSize is the letters and digits of the changed lines that stand, equal,
// around both the added marker a and the removed marker r.
func blockSize(a, r marker) int {
	i, j := a.at-1, r.at-1
	same := func(d int) bool {
		x, y := i+d, j+d
		return x >= 0 && y >= 0 && x < len(a.lines) && y < len(r.lines) &&
			a.differs[x] && r.differs[y] && a.lines[x] == r.lines[y]
	}
	if !same(0) {
		return 0
	}
	size := 0
	count := func(d int) {
		for _, c := range a.lines[i+d] {
			if unicode.IsLetter(c) || unicode.IsDigit(c) {
				size++
			}
		}
	}
	count(0)
	for d := 1; same(d) && size < maxBlockSize; d++ {
		count(d)
	}
	for d := -1; same(d) && size < maxBlockSize; d-- {
		count(d)
	}
	return size
}

// kind is what two markers must share to be the same silencing.
func (m marker) kind() [2]string {
	if m.unreadable {
		return [2]string{m.tool, "?"}
	}
	return [2]string{m.tool, m.rule}
}

// addedSuppressions compares the markers of both trees by tool, rule and
// enclosing symbol, across the changed files.
func (h *Hazards) addedSuppressions(in view.ReviewInput) {
	var added, removed []marker
	// The symbols of each side of each file.
	had, has := map[string]map[string]bool{}, map[string]map[string]bool{}
	file := func(oldName, newName string, before, after *view.ReviewRead) {
		old, oldReason := suppressionSide(oldName, before)
		now, newReason := suppressionSide(newName, after)
		if reason := cmp.Or(newReason, oldReason); reason != "" {
			h.fileUnknown(newName, reason, SuppressionAdded)
			return
		}
		for _, side := range [][]marker{old, now} {
			for i := range side {
				side[i].path = newName
			}
		}
		had[newName], has[newName] = symbolNames(before), symbolNames(after)
		markChanged(before, after, old, now)
		a, r := surplus(old, now)
		added, removed = append(added, a...), append(removed, r...)
	}
	for _, f := range in.Files {
		file(f.Path, f.Path, f.Old, f.New)
	}
	// A move keeps the bytes. Only a file that becomes readable there is new.
	for _, m := range in.Moved {
		if suppressionDialectOf(m.From, m.Old) != suppressionDialectOf(m.To, m.New) {
			file(m.From, m.To, nil, m.New)
		}
	}
	for _, list := range [][]marker{added, removed} {
		slices.SortFunc(list, func(a, b marker) int {
			return cmp.Or(cmp.Compare(a.path, b.path), cmp.Compare(a.at, b.at), cmp.Compare(a.tool, b.tool), cmp.Compare(a.rule, b.rule))
		})
	}
	// A marker that left one place and entered another moved: in a block of
	// lines, or with its symbol to another file.
	// The longest equal block takes its marker first.
	type pair struct{ added, removed, size int }
	var pairs []pair
	for i, m := range added {
		for j, r := range removed {
			if r.kind() != m.kind() {
				continue
			}
			if size := blockSize(m, r); size >= movedBlockSize {
				pairs = append(pairs, pair{i, j, size})
			}
		}
	}
	slices.SortStableFunc(pairs, func(a, b pair) int { return cmp.Compare(b.size, a.size) })
	takenAdded, takenRemoved := make([]bool, len(added)), make([]bool, len(removed))
	for _, p := range pairs {
		if !takenAdded[p.added] && !takenRemoved[p.removed] {
			takenAdded[p.added], takenRemoved[p.removed] = true, true
		}
	}
	untaken := func(list []marker, taken []bool) (out []marker) {
		for i, m := range list {
			if !taken[i] {
				out = append(out, m)
			}
		}
		return out
	}
	added, removed = untaken(added, takenAdded), untaken(removed, takenRemoved)
	// A symbol moved when it left one file and entered another. A name both
	// files keep, or one file keeps, is another symbol.
	takenAdded, takenRemoved = make([]bool, len(added)), make([]bool, len(removed))
	for i, m := range added {
		if m.name == "" || had[m.path][m.name] {
			continue
		}
		for j, r := range removed {
			if !takenRemoved[j] && r.kind() == m.kind() && r.name == m.name && r.path != m.path && !has[r.path][r.name] {
				takenAdded[i], takenRemoved[j] = true, true
				break
			}
		}
	}
	added, removed = untaken(added, takenAdded), untaken(removed, takenRemoved)

	// A bare marker that gained a rule list is narrowed, not added. One that
	// lost its list is widened.
	type place struct{ path, tool, symbol string }
	bare, listed := map[place]int{}, map[place]int{}
	for _, m := range removed {
		k := place{m.path, m.tool, m.symbol}
		if m.rule == "" && !m.unreadable {
			bare[k]++
		} else {
			listed[k] = m.at
		}
	}
	narrowed := map[place]int{}
	for _, m := range added {
		k := place{m.path, m.tool, m.symbol}
		if m.rule != "" || m.unreadable {
			if narrowed[k] == 0 && bare[k] > 0 {
				bare[k]--
				narrowed[k] = m.at
			}
			if narrowed[k] == m.at {
				continue
			}
		}
		if m.unreadable {
			h.Unknown = append(h.Unknown, HazardUnknown{Class: SuppressionAdded, Path: m.path, NewLine: m.at, Reason: reasonUnreadableRule})
			continue
		}
		if m.rule == "" {
			m.widened = listed[k]
		}
		h.Findings = append(h.Findings, Hazard{Class: SuppressionAdded, Path: m.path, OldLine: m.widened, NewLine: m.at,
			Tool: m.tool, Rule: m.rule, Ungraded: m.terraform})
	}
}

// symbolNames is the symbols of one side, none for a side the tree lacks.
func symbolNames(r *view.ReviewRead) map[string]bool {
	names := map[string]bool{}
	if r != nil {
		for _, s := range r.Result.Symbols {
			names[s.Name] = true
		}
	}
	return names
}

// markChanged marks the markers on the lines that differ between the two sides.
// A file with one side, or too different to diff, has every line changed.
func markChanged(before, after *view.ReviewRead, old, now []marker) {
	if len(old)+len(now) == 0 {
		return
	}
	lines := func(r *view.ReviewRead) []string {
		if r == nil {
			return nil
		}
		return strings.Split(string(r.Source), "\n")
	}
	was, is := lines(before), lines(after)
	removed, added, ok := changedLines(was, is)
	if !ok {
		every := func(n int) []bool { return slices.Repeat([]bool{true}, n) }
		removed, added = every(len(was)), every(len(is))
	}
	mark := func(markers []marker, lines []string, differs []bool) {
		for i := range markers {
			m := &markers[i]
			m.lines, m.differs, m.changed = lines, differs, differs[m.at-1]
		}
	}
	mark(old, was, removed)
	mark(now, is, added)
}

// surplus is the markers of one file that one side holds more of, per tool,
// rule and symbol, taken from the changed lines. Markers on equal lines are set
// aside first. A marker on a line that stayed is neither added nor removed.
func surplus(old, now []marker) (added, removed []marker) {
	type key struct {
		kind   [2]string
		symbol string
	}
	of := func(m marker) key { return key{m.kind(), m.symbol} }
	more := map[key]int{}
	for _, m := range now {
		more[of(m)]++
	}
	for _, m := range old {
		more[of(m)]--
	}
	unmatchedNow, unmatchedOld := cancel(now, old, func(m marker) (string, bool) {
		return m.symbol + "\x00" + m.anchor, true
	})
	// Then the same code with an edited comment.
	unmatchedNow, unmatchedOld = cancel(unmatchedNow, unmatchedOld, func(m marker) (string, bool) {
		return m.symbol + "\x00" + m.code, m.code != ""
	})
	// Of the unmatched markers, those on changed lines count first.
	take := func(list []marker, sign int) (out []marker) {
		left := map[key]int{}
		for k, n := range more {
			left[k] = max(sign*n, 0)
		}
		for _, changed := range []bool{true, false} {
			for _, m := range list {
				if m.changed == changed && left[of(m)] > 0 {
					left[of(m)]--
					if m.changed {
						out = append(out, m)
					}
				}
			}
		}
		return out
	}
	return take(unmatchedNow, 1), take(unmatchedOld, -1)
}

// cancel drops, one for one, the added and removed markers of one tool and
// rule that have equal text under by.
func cancel(added, removed []marker, by func(marker) (string, bool)) (a, r []marker) {
	type key struct {
		kind [2]string
		text string
	}
	left := map[key]int{}
	for _, m := range removed {
		if text, ok := by(m); ok {
			left[key{m.kind(), text}]++
		}
	}
	matched := map[key]int{}
	for _, m := range added {
		text, ok := by(m)
		if k := (key{m.kind(), text}); ok && left[k] > 0 {
			left[k]--
			matched[k]++
		} else {
			a = append(a, m)
		}
	}
	for _, m := range removed {
		text, ok := by(m)
		if k := (key{m.kind(), text}); ok && matched[k] > 0 {
			matched[k]--
		} else {
			r = append(r, m)
		}
	}
	return a, r
}

func suppressionDialectOf(name string, r *view.ReviewRead) string {
	if d := dialectOfRead(r); d != "" {
		if d == "go" || d == "python" || d == "typescript" || d == "javascript" || d == dialectTerraform {
			return d
		}
		return ""
	}
	return view.SuppressionDialect(name)
}

// suppressionSide is the markers of one side of a file, or why they were not
// all read. A side the tree lacks holds none.
func suppressionSide(name string, r *view.ReviewRead) ([]marker, string) {
	if r == nil || suppressionDialectOf(name, r) == "" {
		return nil, ""
	}
	result := r.Result
	// A stub the reader does not classify holds markers and no symbols.
	if result.Skipped == lang.SkipUnclassified && r.Source != nil {
		result = lang.Result{Dialect: view.SuppressionDialect(name)}
	}
	switch {
	case r.Err != "":
		return nil, r.Err
	case result.Skipped != "":
		return nil, result.Skipped
	case result.Incomplete:
		return nil, "incomplete"
	case result.SyntaxErrorCount > 0:
		return nil, "syntax-error"
	case r.Source == nil:
		return nil, reasonSourceNotRead
	}
	read := view.ReadSuppressions(context.Background(), name, r.Source, result)
	if read.Reason != "" {
		return nil, read.Reason
	}
	if len(read.Items) == 0 {
		return nil, ""
	}
	lines := strings.Split(string(r.Source), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	index := view.NewIndex(result)
	out := make([]marker, 0, len(read.Items))
	for _, s := range read.Items {
		at := s.Line - 1
		m := marker{tool: s.Tool, rule: s.Rule, at: s.Line, unreadable: s.RuleUnknown != "",
			terraform: result.Dialect == dialectTerraform, anchor: lines[at]}
		if !commentLine(lines[at]) {
			from := bytes.LastIndexByte(r.Source[:s.StartByte], '\n') + 1
			m.code = strings.TrimRight(strings.TrimSpace(string(r.Source[from:s.StartByte])), "#/* \t")
		}
		under := at
		if commentLine(lines[at]) {
			// Its declaration starts under the comments and decorators.
			for under+1 < len(lines) && (commentLine(lines[under]) || strings.HasPrefix(lines[under], "@")) {
				under++
			}
			m.anchor += "\n" + lines[under]
		}
		if !wholeFile(r.Source[s.StartByte:], s.Tool) {
			symbol, status := index.Enclosing(under + 1)
			if status != view.StatusFound || symbol.Line <= s.Line {
				symbol, status = index.Enclosing(s.Line)
			}
			if status == view.StatusUnknown {
				return nil, reasonSymbolUnknown
			}
			if status == view.StatusFound {
				m.symbol, m.name = symbol.Key, symbol.Name
			}
		}
		out = append(out, m)
	}
	return out, ""
}

func commentLine(line string) bool {
	for _, prefix := range []string{"#", "//", "/*", "*", "{/*"} {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

// wholeFile reports a marker that covers its file and so has no symbol.
func wholeFile(marker []byte, tool string) bool {
	switch tool {
	case "eslint-disable":
		rest := bytes.TrimPrefix(marker, []byte("eslint-disable"))
		return !bytes.HasPrefix(rest, []byte("-"))
	case "noqa":
		head := bytes.ToLower(marker[:min(len(marker), 24)])
		return bytes.Contains(head, []byte("ruff")) || bytes.Contains(head, []byte("flake8"))
	}
	return false
}

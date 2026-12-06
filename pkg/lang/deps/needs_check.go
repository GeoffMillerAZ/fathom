package deps

// needs_check.go -- LX-68, needs -check with -entry and -declared (design
// rules N1 to N8 of docs/design/minimal-vendoring.md; issue 433): does a
// tree that is already reduced hold a file nobody can justify, and does it
// lack something the consumer reaches. The check computes the needs report
// on the tree as it is, then lists the provider with its own walk, which
// skips no directory and follows no symlink, and calls each regular file
// proven (kept by the view), declared, or unexplained. It writes, deletes
// and copies nothing (N2), and runs no tool.
//
// What it cannot see: a file removed from a directory that still exists (the
// view's unit is the directory as found; R1), what a declared file needs (it
// is not read; R2), everything LX-67 states about complete (R3), and a
// reference that is not a Go import, which is declared, not proven (R4).

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// The verdicts of a check.
const (
	// NeedsPass: the reading is complete once absent targets are set aside,
	// and nothing is absent, unexplained or a failed declaration.
	NeedsPass = "pass"
	// NeedsFail: the reading is complete once absent targets are set aside,
	// and something is absent, unexplained or a failed declaration.
	NeedsFail = "fail"
	// NeedsUnproven: a stopper other than an absent target remains. The
	// stoppers say why, and nothing is called unexplained.
	NeedsUnproven = "unproven"
)

// NeedsCheck is the check of one provider (NeedsOptions.Check).
type NeedsCheck struct {
	Verdict string           `json:"verdict"`
	Counts  NeedsCheckCounts `json:"counts"`
	// Unexplained are the provider's regular files neither proven nor
	// declared, irregular files, and symlinks whose target is or holds no
	// proven or declared file; empty when the verdict is unproven.
	Unexplained []string `json:"unexplained"`
	// Absent are the targets the tree lacks: a provider import whose
	// directory is missing or holds no non-test Go file, a provider embed
	// pattern that matches nothing, and a missing entry. Absent uses the
	// any-tag rule, so it can name an import no build selects.
	Absent []NeedsAbsent `json:"absent"`
	// Declared are the declared files not proven, with their reason and line.
	Declared []NeedsDeclaration `json:"declared"`
	// DeclaredGo are the declared Go files among Declared, counted apart.
	DeclaredGo []string `json:"declared_go"`
	// RedundantDeclarations declare a proven file: reported as proven.
	RedundantDeclarations []NeedsDeclaration       `json:"redundant_declarations"`
	FailedDeclarations    []NeedsFailedDeclaration `json:"failed_declarations"`
}

// NeedsCheckCounts are the counts of a check. Files and Symlinks are what
// the check's walk listed under the provider.
type NeedsCheckCounts struct {
	Files              int `json:"files"`
	Symlinks           int `json:"symlinks"`
	Proven             int `json:"proven"`
	Declared           int `json:"declared"`
	DeclaredGo         int `json:"declared_go"`
	Redundant          int `json:"redundant"`
	Unexplained        int `json:"unexplained"`
	Absent             int `json:"absent"`
	FailedDeclarations int `json:"failed_declarations"`
	// ProvenWritten (LX-69a, only under -written) are the files among
	// Proven proven only by a written path: the weaker proof (W5, W6).
	ProvenWritten *int `json:"proven_written,omitempty"`
}

// NeedsAbsent is one target the tree lacks, with the line that reaches it.
// Kind is the kind of that line's step (import, embed, tool line, linkname
// or entry).
type NeedsAbsent struct {
	Path string `json:"path"`
	File string `json:"file"`
	Line int    `json:"line"`
	Kind string `json:"kind"`
}

// NeedsDeclaration is one line of the declared file.
type NeedsDeclaration struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
	Line   int    `json:"line"`
}

// NeedsFailedDeclaration is a line of the declared file that fails the
// check, with why.
type NeedsFailedDeclaration struct {
	Line int    `json:"line"`
	Path string `json:"path"`
	Why  string `json:"why"`
}

// checkInput validates -entry and -declared before the read.
func (n *needsRun) checkInput() error {
	if len(n.opt.Declared) > 0 && !n.opt.Check {
		return fmt.Errorf("%w: -declared needs -check", ErrNeedsInput)
	}
	if len(n.opt.Declared) > NeedsMaxFileBytes {
		return fmt.Errorf("%w: the declared file is over %d bytes", ErrNeedsInput, NeedsMaxFileBytes)
	}
	entries := make([]string, 0, len(n.opt.Entries))
	for _, e := range n.opt.Entries {
		dir, ok := needsCleanPath(e)
		if !ok || e == "" {
			return fmt.Errorf("%w: an -entry must be a relative slash path inside the root", ErrNeedsInput)
		}
		if !n.provider(dir) {
			return fmt.Errorf("%w: the -entry %s is not inside the provider", ErrNeedsInput, dir)
		}
		info, err := n.r.Stat(dir)
		switch {
		case err == nil && !info.IsDir(), err != nil && !errors.Is(err, fs.ErrNotExist):
			return fmt.Errorf("%w: the -entry %s is not a directory", ErrNeedsInput, dir)
		}
		entries = append(entries, dir)
	}
	slices.Sort(entries)
	n.opt.Entries = slices.Compact(entries)
	return nil
}

// noGoFile reports whether a directory is missing or holds no non-test Go
// file (E3); a directory the view cannot list is not.
func (n *needsRun) noGoFile(dir string) bool {
	info, err := n.r.Stat(dir)
	if err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	if !info.IsDir() {
		return false
	}
	entries, code := n.readDir(dir)
	if code != "" {
		return false
	}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") &&
			!strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_") {
			return false
		}
	}
	return true
}

// isAbsent: under -check, a provider target whose directory is missing or
// holds no non-test Go file is absent, not a stopper.
func (n *needsRun) isAbsent(dir string) bool {
	return n.opt.Check && n.noGoFile(dir)
}

func (n *needsRun) markAbsent(target string, from NeedsStep) {
	n.absent[NeedsAbsent{Path: target, File: from.File, Line: from.Line, Kind: from.Kind}] = true
}

// seedEntries seeds each -entry as a needed directory (E1).
func (n *needsRun) seedEntries() {
	for _, e := range n.opt.Entries {
		step := NeedsStep{File: e, Kind: NeedsEntry}
		switch nested := n.nestedModule(e); {
		case nested != "":
			n.stop(NeedsU3Nested, e, 0, "", nested)
			n.decide(step, e, needsStoppedTarget, "")
		case n.noGoFile(e):
			if n.opt.Check {
				n.markAbsent(e, step)
			} else {
				n.stop(NeedsU2Unresolved, e, 0, "", "an -entry directory that holds no non-test Go file")
			}
			n.decide(step, e, needsStoppedTarget, "")
		default:
			n.reach(step, e, nil)
			n.decide(step, e, needsKeptTarget, "")
		}
	}
}

// needsDeclaredUnreadable is the why of a declared path Stat refuses for a
// reason other than not-exist.
const needsDeclaredUnreadable = "a symbolic link, an irregular file, or a path the reader cannot read"

// needsDeclaredUnlisted is the why of a declared path Stat accepts but the
// check's walk lists no regular file under: another spelling on a
// case-insensitive file system, for one.
const needsDeclaredUnlisted = "the check's walk listed no regular file under that spelling"

// parseDeclared reads the declared file (E2) against the tree.
func (n *needsRun) parseDeclared() {
	seen := map[string]int{}
	fail := func(line int, p, why string) {
		n.failed = append(n.failed, NeedsFailedDeclaration{Line: line, Path: p, Why: why})
	}
	lines := strings.Split(string(n.opt.Declared), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, l := range lines {
		line := i + 1
		if l == "" {
			continue
		}
		p, reason, tab := strings.Cut(l, "\t")
		switch {
		case strings.ContainsRune(l, '\r'):
			fail(line, p, "a carriage return in the line")
			continue
		case !tab || reason == "":
			fail(line, p, "no reason after a tab")
			continue
		}
		if clean, ok := needsCleanPath(p); !ok || clean != p || strings.HasPrefix(p, "./") {
			fail(line, p, "not a clean slash path relative to the root (no .., no leading /, no . segment)")
			continue
		}
		if !needsUnder(p, n.opt.Provider) || p == n.opt.Provider {
			fail(line, p, "not under the provider")
			continue
		}
		if first, dup := seen[p]; dup {
			fail(line, p, fmt.Sprintf("a duplicate of line %d", first))
			continue
		}
		seen[p] = line
		// The reader's Stat refuses a symlink anywhere on the path, an
		// irregular file and a path it cannot read alike, so one why covers
		// every error but not-exist; a mode it returns is a directory or a
		// regular file.
		info, err := n.r.Stat(p)
		switch {
		case err != nil && errors.Is(err, fs.ErrNotExist):
			fail(line, p, "no provider file")
		case err != nil:
			fail(line, p, needsDeclaredUnreadable)
		case info.IsDir():
			fail(line, p, "a directory, not a file")
		default:
			n.declared = append(n.declared, NeedsDeclaration{Path: p, Reason: reason, Line: line})
		}
	}
}

// needsCheckLink is a symbolic link the check's walk listed, with the
// target it names ("" when unreadable).
type needsCheckLink struct{ name, target string }

// needsCheckWalk is what the check's walk listed under the provider.
type needsCheckWalk struct {
	files, irregular []string
	links            []needsCheckLink
}

// checkWalk lists the provider with the check's own walk (E4). It runs in
// finish, before the report is sorted; checkClass classes what it listed
// once every walk has run.
func (n *needsRun) checkWalk() *needsCheckWalk {
	c := &NeedsCheck{}
	n.rep.Check = c
	n.parseDeclared()
	var files []string
	var links []needsCheckLink
	var irregular []string
	count := 0
	_ = fs.WalkDir(n.fsys, n.opt.Provider, func(q string, d fs.DirEntry, err error) error {
		if n.ctx.Err() != nil {
			n.limitReached("deadline")
			n.stop(NeedsU7Limit, "", 0, "", "deadline")
			return fs.SkipAll
		}
		if err != nil {
			n.skip(q, "walk")
			n.stop(NeedsU6Unread, q, 0, "", "walk")
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if count >= n.opt.MaxFiles {
			n.limitReached("max_files")
			n.stop(NeedsU7Limit, q, 0, "", "max_files")
			return fs.SkipAll
		}
		count++
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := fs.ReadLink(n.fsys, q)
			if err != nil {
				target = ""
			}
			links = append(links, needsCheckLink{q, target})
		case d.Type().IsRegular():
			files = append(files, q)
		default:
			irregular = append(irregular, q)
		}
		return nil
	})
	return &needsCheckWalk{files: files, irregular: irregular, links: links}
}

// checkClass classes each entry the check's walk listed: proven (kept by
// the view, a written path among them), declared or unexplained. It reads
// no deadline: it runs after the written walk, the last walk (LX-69a).
func (n *needsRun) checkClass(cw *needsCheckWalk) {
	c := n.rep.Check
	files, irregular, links := cw.files, cw.irregular, cw.links
	// A declaration names a file only under a spelling the walk listed:
	// any other is a failed declaration, never dropped from every list.
	listed := map[string]bool{}
	for _, f := range files {
		listed[f] = true
	}
	declared := map[string]NeedsDeclaration{}
	for _, d := range n.declared {
		if !listed[d.Path] {
			n.failed = append(n.failed, NeedsFailedDeclaration{Line: d.Line, Path: d.Path, Why: needsDeclaredUnlisted})
			continue
		}
		declared[d.Path] = d
	}
	explained := map[string]bool{}
	var unexplained []string
	for _, f := range files {
		_, proven := n.kept[f]
		d, isDeclared := declared[f]
		switch {
		case proven && isDeclared:
			c.RedundantDeclarations = append(c.RedundantDeclarations, d)
			explained[f] = true
			c.Counts.Proven++
		case proven:
			explained[f] = true
			c.Counts.Proven++
		case isDeclared:
			c.Declared = append(c.Declared, d)
			if strings.HasSuffix(f, ".go") {
				c.DeclaredGo = append(c.DeclaredGo, f)
			}
			explained[f] = true
		default:
			unexplained = append(unexplained, f)
		}
	}
	// A symlink is explained when the target it names, resolved inside the
	// provider, is or holds a proven or declared file.
	for _, l := range links {
		if !n.linkExplained(l.name, l.target, explained) {
			unexplained = append(unexplained, l.name)
		}
	}
	if n.opt.Written {
		w := 0
		for _, f := range files {
			if k, ok := n.kept[f]; ok && k.Reason == NeedsWrittenPath {
				w++
			}
		}
		c.Counts.ProvenWritten = &w
	}
	unexplained = append(unexplained, irregular...)
	slices.Sort(unexplained)
	c.Unexplained = unexplained
	c.Counts.Files = len(files) + len(irregular)
	c.Counts.Symlinks = len(links)
	for a := range n.absent {
		c.Absent = append(c.Absent, a)
	}
	slices.SortFunc(c.Absent, func(a, b NeedsAbsent) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), strings.Compare(a.Kind, b.Kind))
	})
	byPath := func(a, b NeedsDeclaration) int { return strings.Compare(a.Path, b.Path) }
	slices.SortFunc(c.Declared, byPath)
	slices.SortFunc(c.RedundantDeclarations, byPath)
	slices.Sort(c.DeclaredGo)
	c.FailedDeclarations = n.failed
	slices.SortFunc(c.FailedDeclarations, func(a, b NeedsFailedDeclaration) int { return cmp.Compare(a.Line, b.Line) })
}

// linkExplained resolves a symlink's target one hop, inside the provider,
// and reports whether it is or holds an explained file. An absolute target,
// one outside the provider, and an unreadable link are not explained.
func (n *needsRun) linkExplained(name, target string, explained map[string]bool) bool {
	if target == "" || strings.HasPrefix(target, "/") {
		return false
	}
	resolved := path.Join(path.Dir(name), target)
	if !fs.ValidPath(resolved) || !needsUnder(resolved, n.opt.Provider) {
		return false
	}
	if explained[resolved] {
		return true
	}
	for f := range explained {
		if needsUnder(f, resolved) {
			return true
		}
	}
	return false
}

// verdict sets the check's verdict and counts once the stoppers are final.
func (n *needsRun) verdict() {
	c := n.rep.Check
	switch {
	case len(n.rep.Stoppers) > 0:
		c.Verdict = NeedsUnproven
		c.Unexplained = []string{}
	case len(c.Absent) > 0 || len(c.Unexplained) > 0 || len(c.FailedDeclarations) > 0:
		c.Verdict = NeedsFail
	default:
		c.Verdict = NeedsPass
	}
	c.Counts.Declared = len(c.Declared)
	c.Counts.DeclaredGo = len(c.DeclaredGo)
	c.Counts.Redundant = len(c.RedundantDeclarations)
	c.Counts.Unexplained = len(c.Unexplained)
	c.Counts.Absent = len(c.Absent)
	c.Counts.FailedDeclarations = len(c.FailedDeclarations)
	for _, s := range []*[]string{&c.Unexplained, &c.DeclaredGo} {
		if *s == nil {
			*s = []string{}
		}
	}
	if c.Absent == nil {
		c.Absent = []NeedsAbsent{}
	}
	if c.Declared == nil {
		c.Declared = []NeedsDeclaration{}
	}
	if c.RedundantDeclarations == nil {
		c.RedundantDeclarations = []NeedsDeclaration{}
	}
	if c.FailedDeclarations == nil {
		c.FailedDeclarations = []NeedsFailedDeclaration{}
	}
}

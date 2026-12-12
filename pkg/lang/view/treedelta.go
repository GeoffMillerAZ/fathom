package view

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// Delta statuses and residual reasons. A residual is a path the delta read
// but could not decide; a skip is a path it deliberately did not walk.
const (
	DeltaAdded   = "added"
	DeltaRemoved = "removed"
	DeltaChanged = "changed"

	ResidualNameInvalid = "name-invalid"
	ResidualNestedRepo  = "nested-repo"
	ResidualOversize    = "oversize"
	ResidualNotRegular  = "not-regular"
	ResidualUnreadable  = "unreadable"
	ResidualUnderSkip   = "under-skip"
)

// FileIdentity is what the delta compares: the entry kind, the executable
// bit of a regular file and the SHA-256 of its bytes, or of a symlink's
// target text. The target is never read or followed.
type FileIdentity struct {
	Kind       string `json:"kind"`
	Executable bool   `json:"executable,omitempty"`
	SHA256     string `json:"sha256"`
}

// DeltaEntry is one decided path. Old is absent for an added path and New
// for a removed one.
type DeltaEntry struct {
	Path   string        `json:"path"`
	Status string        `json:"status"`
	Old    *FileIdentity `json:"old,omitempty"`
	New    *FileIdentity `json:"new,omitempty"`
}

// DeltaMove is a removed path and an added path with the same identity, the
// only two paths of the compared trees that carry it. A move is withheld
// when either root has a skip other than a .git entry directly under the
// root, or a residual other than an oversize file, since the unread entry
// could hold the identity.
type DeltaMove struct {
	From     string       `json:"from"`
	To       string       `json:"to"`
	Identity FileIdentity `json:"identity"`
}

// DeltaGroup is an identity carried by removed and added paths that do not
// form a move: more than one on a side, an unchanged path also holds it, or
// Unenumerated, a root left a subtree or entry unread that could hold it.
// Its paths stay listed as added and removed.
type DeltaGroup struct {
	Identity     FileIdentity `json:"identity"`
	Removed      []string     `json:"removed"`
	Added        []string     `json:"added"`
	Unchanged    int          `json:"unchanged"`
	Unenumerated bool         `json:"unenumerated,omitempty"`
}

// DeltaResidual is a path the delta could not decide, naming the side that
// holds the reason: old, new or both.
type DeltaResidual struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
	Side   string `json:"side"`
}

// DeltaRoot is the read evidence of one root: a refusal, the named skips
// and residuals as read, and, on request, the unchanged paths.
type DeltaRoot struct {
	Refused   string     `json:"refused,omitempty"`
	Skipped   []TreeSkip `json:"skipped"`
	Residuals []TreeSkip `json:"residuals"`
	Unchanged []string   `json:"unchanged,omitempty"`
}

// DeltaCounts counts decided paths by status and undecided ones by reason.
type DeltaCounts struct {
	Added     int            `json:"added"`
	Removed   int            `json:"removed"`
	Changed   int            `json:"changed"`
	Moved     int            `json:"moved"`
	Unchanged int            `json:"unchanged"`
	Groups    int            `json:"groups"`
	Residuals map[string]int `json:"residuals"`
}

// DeltaResult is a file-level tree delta, every list in path order.
// Complete is true only when neither root was refused and no path was
// skipped or left residual.
type DeltaResult struct {
	Complete  bool            `json:"complete"`
	Counts    DeltaCounts     `json:"counts"`
	Old       DeltaRoot       `json:"old"`
	New       DeltaRoot       `json:"new"`
	Entries   []DeltaEntry    `json:"entries"`
	Moves     []DeltaMove     `json:"moves"`
	Groups    []DeltaGroup    `json:"groups"`
	Residuals []DeltaResidual `json:"residuals"`

	// oldContent holds the SHA-256 of every identity the old root decided,
	// and oldHidden says the old root left an entry unread that could hold
	// one (the rule a move applies, on the old root alone). The review's
	// syntax section reads them: an added file whose bytes the old tree may
	// hold is not a new error.
	oldContent map[string]bool
	oldHidden  bool
}

// DeltaOptions bounds a delta. Tree bounds each root as ReadTree does, its
// Read unused. ListUnchanged adds the unchanged paths to each root.
type DeltaOptions struct {
	Tree          TreeOptions
	ListUnchanged bool
}

// RefusedRoot is the delta of a root the caller could not open, or that is
// not a real directory. No path is decided.
func RefusedRoot(side, reason string) DeltaResult {
	out := emptyDelta()
	root := DeltaRoot{Refused: reason, Skipped: []TreeSkip{}, Residuals: []TreeSkip{}}
	if side == "old" {
		out.Old = root
	} else {
		out.New = root
	}
	return out
}

func emptyDelta() DeltaResult {
	empty := DeltaRoot{Skipped: []TreeSkip{}, Residuals: []TreeSkip{}}
	return DeltaResult{
		Counts:    DeltaCounts{Residuals: map[string]int{}},
		Old:       empty,
		New:       empty,
		Entries:   []DeltaEntry{},
		Moves:     []DeltaMove{},
		Groups:    []DeltaGroup{},
		Residuals: []DeltaResidual{},
	}
}

// TreeDelta compares two trees file by file from bytes and modes only. It
// never follows a symlink and never reads outside either filesystem. A root
// over its entry, file, byte or time budget refuses the whole delta.
func TreeDelta(ctx context.Context, oldFS, newFS fs.FS, opts DeltaOptions) DeltaResult {
	limits := opts.Tree.limits()
	if limits.Workers < 1 || limits.MaxEntries < 1 || limits.MaxFiles < 1 ||
		limits.MaxBytes < 1 || limits.MaxFileBytes < 1 || limits.Timeout < 0 {
		out := RefusedRoot("old", "invalid-limits")
		out.New.Refused = "invalid-limits"
		return out
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, limits.Timeout)
	defer cancel()
	oldSide := readDeltaRoot(ctx, oldFS, limits)
	newSide := readDeltaRoot(ctx, newFS, limits)
	out := emptyDelta()
	out.Old.Refused, out.New.Refused = oldSide.refused, newSide.refused
	if oldSide.refused != "" || newSide.refused != "" {
		return out
	}
	out.Old.Skipped, out.Old.Residuals = oldSide.skipped, oldSide.residuals
	out.New.Skipped, out.New.Residuals = newSide.skipped, newSide.residuals
	compareDelta(&out, oldSide, newSide, opts.ListUnchanged)
	out.Complete = len(out.Residuals) == 0 && len(oldSide.skipped) == 0 && len(newSide.skipped) == 0
	return out
}

type deltaSide struct {
	refused   string
	skipped   []TreeSkip
	residuals []TreeSkip
	ids       map[string]FileIdentity
	blockers  map[string]string // path of a skipped or residual entry, its reason
}

// blockedBy names the reason of the nearest skipped or residual directory
// ancestor of name, or "".
func (s deltaSide) blockedBy(name string) string {
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if reason, ok := s.blockers[dir]; ok {
			return reason
		}
	}
	return ""
}

func readDeltaRoot(ctx context.Context, fsys fs.FS, opts TreeOptions) deltaSide {
	if fsys == nil {
		return deltaSide{refused: "unreadable"}
	}
	if ctx.Err() != nil {
		return deltaSide{refused: "time-limit"}
	}
	listed := listTreeMode(ctx, fsys, opts.MaxEntries, true)
	if len(listed.skipped) == 1 && listed.skipped[0].Path == "." {
		return deltaSide{refused: listed.skipped[0].Reason}
	}
	// A root that cannot be opened, or whose listing failed part way, leaves
	// every path unknown: refuse it rather than decide the other side.
	if slices.ContainsFunc(listed.residuals, func(s TreeSkip) bool { return s.Path == "." }) {
		return deltaSide{refused: ResidualUnreadable}
	}
	if len(listed.paths)+len(listed.links) > opts.MaxFiles {
		return deltaSide{refused: "file-limit"}
	}
	side := deltaSide{
		skipped:   listed.skipped,
		residuals: listed.residuals,
		ids:       make(map[string]FileIdentity, len(listed.paths)+len(listed.links)),
		blockers:  map[string]string{},
	}
	for _, link := range listed.links {
		if ctx.Err() != nil {
			return deltaSide{refused: "time-limit"}
		}
		target, err := fs.ReadLink(fsys, link)
		if err != nil {
			side.residuals = append(side.residuals, TreeSkip{Path: link, Reason: ResidualUnreadable})
			continue
		}
		sum := sha256.Sum256([]byte(target))
		side.ids[link] = FileIdentity{Kind: "link", SHA256: hex.EncodeToString(sum[:])}
	}
	type sized struct {
		name string
		info fs.FileInfo
	}
	var files []sized
	var total int64
	for _, name := range listed.paths {
		if ctx.Err() != nil {
			return deltaSide{refused: "time-limit"}
		}
		info, reason := lstatRegular(ctx, fsys, name)
		switch {
		case reason != "":
			side.residuals = append(side.residuals, TreeSkip{Path: name, Reason: reason})
		case info.Size() > opts.MaxFileBytes:
			side.residuals = append(side.residuals, TreeSkip{Path: name, Reason: ResidualOversize})
		default:
			total += info.Size()
			if total > opts.MaxBytes {
				return deltaSide{refused: "byte-limit"}
			}
			files = append(files, sized{name, info})
		}
	}
	sums := make([]FileIdentity, len(files))
	reasons := make([]string, len(files))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(opts.Workers, max(1, len(files))) {
		wg.Go(func() {
			for i := range jobs {
				sums[i], reasons[i] = hashRegular(ctx, fsys, files[i].name, files[i].info, opts.MaxFileBytes)
			}
		})
	}
	for i := range files {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if ctx.Err() != nil {
		return deltaSide{refused: "time-limit"}
	}
	for i, f := range files {
		if reasons[i] != "" {
			side.residuals = append(side.residuals, TreeSkip{Path: f.name, Reason: reasons[i]})
			continue
		}
		side.ids[f.name] = sums[i]
	}
	sortSkips(side.skipped)
	sortSkips(side.residuals)
	for _, s := range side.skipped {
		side.blockers[s.Path] = ResidualUnderSkip
	}
	for _, s := range side.residuals {
		side.blockers[s.Path] = s.Reason
	}
	return side
}

func sortSkips(s []TreeSkip) {
	slices.SortFunc(s, func(a, b TreeSkip) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
}

// lstatRegular checks that name and every parent are what the listing saw:
// directories and a regular file, never a symlink.
func lstatRegular(ctx context.Context, fsys fs.FS, name string) (fs.FileInfo, string) {
	for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
		if ctx.Err() != nil {
			return nil, ResidualUnreadable
		}
		info, err := fs.Lstat(fsys, parent)
		if err != nil || !info.IsDir() {
			return nil, ResidualUnreadable
		}
	}
	info, err := fs.Lstat(fsys, name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, ResidualUnreadable
	}
	return info, ""
}

// hashRegular hashes at most limit bytes of a regular file. A file that grew
// past the limit after its size was taken is oversize, never truncated.
func hashRegular(ctx context.Context, fsys fs.FS, name string, info fs.FileInfo, limit int64) (FileIdentity, string) {
	if ctx.Err() != nil {
		return FileIdentity{}, ResidualUnreadable
	}
	file, err := fsys.Open(name)
	if err != nil {
		return FileIdentity{}, ResidualUnreadable
	}
	defer file.Close()
	sum := sha256.New()
	n, err := io.Copy(sum, &io.LimitedReader{R: &treeStream{ctx: ctx, source: file}, N: limit + 1})
	switch {
	case err != nil && !errors.Is(err, io.EOF):
		return FileIdentity{}, ResidualUnreadable
	case n > limit:
		return FileIdentity{}, ResidualOversize
	}
	return FileIdentity{Kind: "file", Executable: info.Mode().Perm()&0o100 != 0, SHA256: hex.EncodeToString(sum.Sum(nil))}, ""
}

// validDeltaName reports whether an entry name is UTF-8 with no control
// character, the only names the delta compares.
func validDeltaName(name string) bool {
	return utf8.ValidString(name) && !strings.ContainsFunc(name, unicode.IsControl)
}

func compareDelta(out *DeltaResult, oldSide, newSide deltaSide, listUnchanged bool) {
	paths := map[string]bool{}
	for name := range oldSide.ids {
		paths[name] = true
	}
	for name := range newSide.ids {
		paths[name] = true
	}
	ownResidual := func(s deltaSide, name string) string {
		if reason, ok := s.blockers[name]; ok {
			return reason
		}
		return ""
	}
	for _, s := range []deltaSide{oldSide, newSide} {
		for _, r := range s.residuals {
			paths[r.Path] = true
		}
	}
	names := make([]string, 0, len(paths))
	for name := range paths {
		names = append(names, name)
	}
	slices.Sort(names)

	out.oldContent = make(map[string]bool, len(oldSide.ids))
	for _, id := range oldSide.ids {
		out.oldContent[id.SHA256] = true
	}
	for _, k := range oldSide.skipped {
		out.oldHidden = out.oldHidden || k.Path != ".git"
	}
	for _, r := range oldSide.residuals {
		out.oldHidden = out.oldHidden || r.Reason != ResidualOversize
	}

	removed := map[FileIdentity][]string{}
	added := map[FileIdentity][]string{}
	held := map[FileIdentity]int{}
	var unchanged []string
	for _, name := range names {
		oldReason := cmp.Or(oldSide.blockedBy(name), ownResidual(oldSide, name))
		newReason := cmp.Or(newSide.blockedBy(name), ownResidual(newSide, name))
		if oldReason != "" || newReason != "" {
			// A directory residual on one side may be the parent of entries on
			// the other: its own row is evidence, not a decision.
			switch {
			case oldReason != "" && newReason != "":
				if oldReason == newReason {
					out.Residuals = append(out.Residuals, DeltaResidual{Path: name, Reason: oldReason, Side: "both"})
				} else {
					out.Residuals = append(out.Residuals,
						DeltaResidual{Path: name, Reason: oldReason, Side: "old"},
						DeltaResidual{Path: name, Reason: newReason, Side: "new"})
				}
			case oldReason != "":
				out.Residuals = append(out.Residuals, DeltaResidual{Path: name, Reason: oldReason, Side: "old"})
			default:
				out.Residuals = append(out.Residuals, DeltaResidual{Path: name, Reason: newReason, Side: "new"})
			}
			continue
		}
		a, inOld := oldSide.ids[name]
		b, inNew := newSide.ids[name]
		switch {
		case inOld && inNew && a == b:
			unchanged = append(unchanged, name)
			held[a]++
		case inOld && inNew:
			out.Entries = append(out.Entries, DeltaEntry{Path: name, Status: DeltaChanged, Old: &a, New: &b})
		case inOld:
			removed[a] = append(removed[a], name)
		case inNew:
			added[b] = append(added[b], name)
		}
	}
	// A move needs both roots fully enumerated. Only a .git entry directly
	// under the root is not tree content. Any other skip, version control
	// metadata below the root included, and any residual but an oversize
	// file may hide a holder of the identity.
	hidden := false
	for _, s := range []deltaSide{oldSide, newSide} {
		for _, k := range s.skipped {
			hidden = hidden || k.Path != ".git"
		}
		for _, r := range s.residuals {
			hidden = hidden || r.Reason != ResidualOversize
		}
	}
	moved := map[string]bool{}
	for id, from := range removed {
		to := added[id]
		switch {
		case len(to) == 0:
		case len(from) == 1 && len(to) == 1 && held[id] == 0 && !hidden:
			out.Moves = append(out.Moves, DeltaMove{From: from[0], To: to[0], Identity: id})
			moved[from[0]], moved[to[0]] = true, true
		default:
			out.Groups = append(out.Groups, DeltaGroup{Identity: id, Removed: from, Added: to, Unchanged: held[id], Unenumerated: hidden})
		}
	}
	for id, names := range removed {
		for _, name := range names {
			if !moved[name] {
				out.Entries = append(out.Entries, DeltaEntry{Path: name, Status: DeltaRemoved, Old: &id})
			}
		}
	}
	for id, names := range added {
		for _, name := range names {
			if !moved[name] {
				out.Entries = append(out.Entries, DeltaEntry{Path: name, Status: DeltaAdded, New: &id})
			}
		}
	}
	slices.SortFunc(out.Entries, func(a, b DeltaEntry) int { return cmp.Compare(a.Path, b.Path) })
	slices.SortFunc(out.Moves, func(a, b DeltaMove) int { return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To)) })
	slices.SortFunc(out.Groups, func(a, b DeltaGroup) int {
		return cmp.Or(cmp.Compare(firstPath(a), firstPath(b)), cmp.Compare(a.Identity.SHA256, b.Identity.SHA256))
	})
	for _, e := range out.Entries {
		switch e.Status {
		case DeltaAdded:
			out.Counts.Added++
		case DeltaRemoved:
			out.Counts.Removed++
		case DeltaChanged:
			out.Counts.Changed++
		}
	}
	out.Counts.Moved = len(out.Moves)
	out.Counts.Unchanged = len(unchanged)
	out.Counts.Groups = len(out.Groups)
	for _, r := range out.Residuals {
		out.Counts.Residuals[r.Reason]++
	}
	if listUnchanged {
		out.Old.Unchanged = slices.Clone(unchanged)
		out.New.Unchanged = slices.Clone(unchanged)
	}
}

func firstPath(g DeltaGroup) string {
	return min(g.Removed[0], g.Added[0])
}

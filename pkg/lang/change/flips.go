package change

import (
	"cmp"
	"context"
	"crypto/sha256"
	"io/fs"
	"maps"
	"path"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// Answer is what a predicate says of one site at one step. Provisional.
type Answer string

// The answers. Provisional.
const (
	Yes     Answer = "yes"
	No      Answer = "no"
	Unknown Answer = "unknown"
)

// Step is one tree of the ordered list. A nil Tree is a step that could not
// be opened. Provisional.
type Step struct {
	Label string
	Tree  fs.FS
}

// Reading is a predicate's answer for one written site of a file. Name is
// empty where the name itself was not read. Provisional.
type Reading struct {
	Entity string
	Name   string
	Line   int
	Answer Answer
	Reason string
}

// Predicate picks the files it needs and reads their sites. Read also returns
// the reason a part of the file, or all of it, was not read. As is the path
// the reader is given, for a name it would not classify. Amend, when set, sees
// the file's bytes before Read: it may add what the reader left out, or give
// the reason the file is not to be read. AbsentIsNo says that a
// site absent from a path read whole answers no. FlipNote is stated on every
// flip. Provisional.
type Predicate struct {
	Name  string
	Match func(path string) bool
	As    func(path string) string
	Read  func(path string, read view.ReviewRead) ([]Reading, string)

	Amend      func(path string, src []byte, read *view.ReviewRead) string
	AbsentIsNo bool
	FlipNote   string
}

// Flip is one change of a site's known answer. It happened after step After
// and no later than step At. It is exact when At is After+1, and a window
// otherwise. Line is the site's line at step At. Provisional.
type Flip struct {
	From  Answer `json:"from"`
	To    Answer `json:"to"`
	After int    `json:"after"`
	At    int    `json:"at"`
	Line  int    `json:"line"`
	Note  string `json:"note,omitempty"`
}

// UnknownSpan is a run of steps with no answer for one reason. Both ends are
// included. Provisional.
type UnknownSpan struct {
	First  int    `json:"first"`
	Last   int    `json:"last"`
	Reason string `json:"reason"`
}

// Site is one written site over all the steps. Occurrence counts from 1 among
// the sites of one path, entity and name, in line order. LastKnown is the last
// yes or no, and unknown where no step gave one. Provisional.
type Site struct {
	Path       string        `json:"path"`
	Entity     string        `json:"entity"`
	Name       string        `json:"name"`
	Occurrence int           `json:"occurrence"`
	LastKnown  Answer        `json:"last_known"`
	Flips      []Flip        `json:"flips"`
	Unknown    []UnknownSpan `json:"unknown"`
}

// Gap is a path of one step that was not read. The path "." is the whole
// tree. Provisional.
type Gap struct {
	Step   int    `json:"step"`
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Flips is what FindFlips found. FilesRead counts extractions and FilesReused
// counts files whose path and digest were already read. Provisional.
type Flips struct {
	Sites       []Site
	Gaps        []Gap
	FilesRead   int
	FilesReused int
}

const (
	reasonSiteAbsent     = "site-absent"
	reasonTreeUnreadable = "tree-unreadable"
	reasonUnreadable     = "unreadable"
	reasonSymlink        = "symlink"
	reasonTimeLimit      = "time-limit"
	reasonTooMany        = "too-many-entries"

	maxStepEntries = 1 << 17
)

type siteKey struct {
	path, entity, name string
	occurrence         int
}

type fileKey struct {
	path   string
	digest [sha256.Size]byte
}

type fileReading struct {
	sites  []Reading
	reason string
}

type stepRead struct {
	sites map[siteKey]Reading
	// gaps maps a file or directory to why it was not read.
	gaps map[string]string
}

type flipReader struct {
	ctx    context.Context
	p      Predicate
	reader *lang.Reader
	seen   map[fileKey]fileReading
	out    *Flips
}

// FindFlips finds each step where the predicate's answer for a site changes.
// It walks every step. A step that gives no answer is never skipped over: the
// flip is then a window from the last known step to the next known one. What
// was read is kept in memory by path and content digest. Provisional.
func FindFlips(ctx context.Context, steps []Step, p Predicate) Flips {
	return findFlips(ctx, steps, p, map[fileKey]fileReading{})
}

// findFlips is FindFlips over readings kept from an earlier call.
func findFlips(ctx context.Context, steps []Step, p Predicate, kept map[fileKey]fileReading) Flips {
	out := Flips{Sites: []Site{}, Gaps: []Gap{}}
	r := &flipReader{ctx: ctx, p: p, seen: kept, out: &out}
	// A reader that does not open leaves every file unread.
	if reader, err := lang.New(); err == nil {
		r.reader = reader
		defer reader.Close()
	}
	reads := make([]stepRead, len(steps))
	keys := map[siteKey]bool{}
	for i, step := range steps {
		reads[i] = r.step(step.Tree)
		for key := range reads[i].sites {
			keys[key] = true
		}
		for _, name := range slices.Sorted(maps.Keys(reads[i].gaps)) {
			out.Gaps = append(out.Gaps, Gap{Step: i, Path: name, Reason: reads[i].gaps[name]})
		}
	}
	for _, key := range slices.SortedFunc(maps.Keys(keys), func(a, b siteKey) int {
		return cmp.Or(cmp.Compare(a.path, b.path), cmp.Compare(a.entity, b.entity),
			cmp.Compare(a.name, b.name), cmp.Compare(a.occurrence, b.occurrence))
	}) {
		out.Sites = append(out.Sites, follow(key, reads, p))
	}
	return out
}

// follow reads one site across the steps.
func follow(key siteKey, reads []stepRead, p Predicate) Site {
	site := Site{Path: key.path, Entity: key.entity, Name: key.name, Occurrence: key.occurrence,
		LastKnown: Unknown, Flips: []Flip{}, Unknown: []UnknownSpan{}}
	known := 0
	for i, read := range reads {
		at, ok := read.sites[key]
		if !ok && p.AbsentIsNo && read.why(key.path) == reasonSiteAbsent {
			at, ok = Reading{Answer: No}, true
		}
		if ok && at.Answer != Unknown {
			if site.LastKnown != Unknown && site.LastKnown != at.Answer {
				site.Flips = append(site.Flips, Flip{From: site.LastKnown, To: at.Answer, After: known, At: i, Line: at.Line, Note: p.FlipNote})
			}
			site.LastKnown, known = at.Answer, i
			continue
		}
		reason := at.Reason
		if !ok {
			if reason = read.why(key.path); reason == reasonSiteAbsent {
				reason = read.unnamed(key)
			}
		}
		if n := len(site.Unknown); n > 0 && site.Unknown[n-1].Last == i-1 && site.Unknown[n-1].Reason == reason {
			site.Unknown[n-1].Last = i
		} else {
			site.Unknown = append(site.Unknown, UnknownSpan{First: i, Last: i, Reason: reason})
		}
	}
	return site
}

// why is the reason a step holds no site of the file.
func (s stepRead) why(name string) string {
	for at := name; ; at = path.Dir(at) {
		if reason, ok := s.gaps[at]; ok {
			return reason
		}
		if at == "." {
			return reasonSiteAbsent
		}
	}
}

// unnamed is why a named site is not at a step: a pin of its entity whose name
// was not read may be it. With none, the site is absent.
func (s stepRead) unnamed(key siteKey) string {
	out := ""
	for k, r := range s.sites {
		// The least reason, so that map order decides nothing.
		if k.path == key.path && k.entity == key.entity && k.name == "" && r.Answer == Unknown && (out == "" || r.Reason < out) {
			out = r.Reason
		}
	}
	return cmp.Or(out, reasonSiteAbsent)
}

// step reads the files of one tree that the predicate asks for. It does not
// follow a link.
func (r *flipReader) step(tree fs.FS) stepRead {
	out := stepRead{sites: map[siteKey]Reading{}, gaps: map[string]string{}}
	if tree == nil {
		out.gaps["."] = reasonTreeUnreadable
		return out
	}
	entries := 0
	// The callback records every error, so the walk itself cannot fail.
	_ = fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		entries++
		switch {
		case r.ctx.Err() != nil:
			out.gaps["."] = reasonTimeLimit
			return fs.SkipAll
		case entries > maxStepEntries:
			out.gaps["."] = reasonTooMany
			return fs.SkipAll
		case err != nil:
			out.gaps[name] = reasonUnreadable
			if name == "." {
				out.gaps[name] = reasonTreeUnreadable
			}
		case d.IsDir():
			if d.Name() == ".git" {
				return fs.SkipDir
			}
		case d.Type()&fs.ModeSymlink != 0:
			// A linked directory can hold any file.
			if info, err := fs.Stat(tree, name); err != nil || info.IsDir() || r.p.Match(name) {
				out.gaps[name] = reasonSymlink
			}
		case !r.p.Match(name):
		case !d.Type().IsRegular():
			out.gaps[name] = reasonUnreadable
		default:
			r.file(tree, name, &out)
		}
		return nil
	})
	return out
}

func (r *flipReader) file(tree fs.FS, name string, out *stepRead) {
	content, reason := readBounded(tree, name, lang.DefaultMaxFileBytes)
	if reason != "" {
		out.gaps[name] = reason
		return
	}
	key := fileKey{path: name, digest: sha256.Sum256(content)}
	got, ok := r.seen[key]
	if ok {
		r.out.FilesReused++
	} else {
		if r.reader == nil {
			out.gaps[name] = reasonUnreadable
			return
		}
		result, err := r.reader.Extract(r.ctx, lang.File{Path: r.p.As(name), Src: content})
		if err != nil {
			out.gaps[name] = reasonUnreadable
			return
		}
		read, refused := view.ReviewRead{Result: result}, ""
		if r.p.Amend != nil {
			refused = r.p.Amend(name, content, &read)
		}
		if got.sites, got.reason = r.p.Read(name, read); got.reason == "" && refused != "" {
			got = fileReading{reason: refused}
		}
		r.out.FilesRead++
		// A read cut short by time is not what these bytes say.
		if result.Skipped != lang.SkipDeadline {
			r.seen[key] = got
		}
	}
	if got.reason != "" {
		out.gaps[name] = got.reason
	}
	seen := map[siteKey]int{}
	for _, reading := range got.sites {
		id := siteKey{path: name, entity: reading.Entity, name: reading.Name}
		seen[id]++
		id.occurrence = seen[id]
		out.sites[id] = reading
	}
}

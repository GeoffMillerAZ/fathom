package deps

import (
	"cmp"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"
)

// Sides of a comparison, as LockfileDelta names them.
const (
	lockOld  = "old"
	lockNew  = "new"
	lockBoth = "both"
)

// LockfileDelta is what changed between the two sides of one lockfile. Unknown is set when a side could not be read,
// and then there are no rows and Moved is nil. File is "new" or "gone" when one side has no file. Packages are compared
// as a multiset of name and version.
type LockfileDelta struct {
	Path             string              `json:"path"`
	Format           string              `json:"format"`
	File             string              `json:"file,omitempty"`
	Unknown          string              `json:"unknown,omitempty"`
	UnknownSide      string              `json:"unknown_side,omitempty"`
	Added            []LockPackage       `json:"added,omitzero"`
	Removed          []LockPackage       `json:"removed,omitzero"`
	Changed          []LockVersionChange `json:"changed,omitzero"`
	SourceChanged    []LockSourceChange  `json:"source_changed,omitzero"`
	IntegrityRemoved []LockPackage       `json:"integrity_removed,omitzero"`
	// The next four name an entry whose resolved value or integrity differs while its source class may not.
	// LocationChanged is a scheme, path or query that differs on the same host and version.
	CommitChanged    []LockPackage    `json:"commit_changed,omitempty"`
	HostChanged      []LockPackage    `json:"host_changed,omitempty"`
	LocationChanged  []LockPackage    `json:"location_changed,omitempty"`
	IntegrityChanged []LockPackage    `json:"integrity_changed,omitempty"`
	Uncompared       []LockUncompared `json:"uncompared,omitempty"`
	// Moved counts the npm packages that are on both sides at another install path. A move is no change.
	Moved *int `json:"moved,omitempty"`
}

// LockPackage is a name and version. Copies is set when the row stands for more than one entry.
type LockPackage struct {
	Name           string `json:"name,omitempty"`
	Version        string `json:"version,omitempty"`
	VersionUnknown string `json:"version_unknown,omitempty"`
	Copies         int    `json:"copies,omitempty"`
}

// LockVersionChange is a name that lost entries of one version only and gained entries of one other version only.
type LockVersionChange struct {
	Name       string `json:"name,omitempty"`
	From       string `json:"from,omitempty"`
	To         string `json:"to,omitempty"`
	FromCopies int    `json:"from_copies,omitempty"`
	ToCopies   int    `json:"to_copies,omitempty"`
}

// LockSourceChange is an entry whose source class differs. Version is the new side's. A source that the reader
// could not class reads "unknown".
type LockSourceChange struct {
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
	From    string `json:"from"`
	To      string `json:"to"`
}

// LockUncompared is an entry left out of the comparison because its name or version could not be read.
type LockUncompared struct {
	Side   string `json:"side"`
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

// LockfileFormat is "npm" or "cargo" for the path of a lockfile DiffLockfiles reads, and empty for any other path.
func LockfileFormat(name string) string {
	switch path.Base(name) {
	case "package-lock.json", "npm-shrinkwrap.json":
		return "npm"
	case "Cargo.lock":
		return "cargo"
	}
	return ""
}

// lockCopy is one entry of a package.
type lockCopy struct {
	at, source, version string
	integrity           bool
	host, location      string
	commit, digest      string
}

func newLockCopy(at, source string, text lockText) lockCopy {
	resolved, digest := text.resolved, text.integrity
	c := lockCopy{at: at, source: source, integrity: digest != "", digest: digest}
	// Cargo writes the source kind before a plus sign, and npm writes git+ before a git URL.
	_, rest, plus := strings.Cut(resolved, "+")
	if !plus {
		rest = resolved
	}
	rest, c.commit, _ = strings.Cut(rest, "#")
	c.location = rest
	// User names and tokens of a URL are not part of its host or location.
	if u, err := url.Parse(rest); err == nil && u.Host != "" {
		c.host, c.location = u.Host, u.Scheme+" "+u.Path+"?"+u.RawQuery
	}
	return c
}

// lockUnread is an entry of one side that could not be compared.
type lockUnread struct{ at, name string }

// lockSide is one side's entries by name and version.
type lockSide map[string]map[string][]lockCopy

func (s lockSide) add(name, version string, c lockCopy) {
	if s[name] == nil {
		s[name] = map[string][]lockCopy{}
	}
	c.source, c.version = cmp.Or(c.source, "unknown"), version
	s[name][version] = append(s[name][version], c)
}

// readLockSide reads one side. A nil src is an absent file, which holds nothing.
func readLockSide(format, side string, src []byte, otherFileAbsent bool) (packages lockSide, uncompared []LockUncompared, unread []lockUnread, refused string) {
	packages = lockSide{}
	if src == nil {
		return packages, nil, nil, ""
	}
	skip := func(line int, at, packageName, name, version string) bool {
		// An absent file proves a named entry appeared or disappeared even
		// when no version was written. lockPackage keeps the missing mark.
		// With two files that same gap cannot establish a version change.
		if otherFileAbsent && packageName != "" && name == "" && version == "not-written" {
			return false
		}
		for _, reason := range []string{name, version} {
			if reason != "" {
				uncompared = append(uncompared, LockUncompared{Side: side, Line: line, Reason: reason})
				unread = append(unread, lockUnread{at, packageName})
				return true
			}
		}
		return false
	}
	if format == "cargo" {
		lock, texts := CargoLockfile{}, map[int]lockText{}
		_, lock.Entries, lock.Refused = readCargoLock(src, texts)
		for _, e := range lock.Entries {
			// cargo metadata lists no package for an unused patch.
			if !e.UnusedPatch && !skip(e.Line, "", e.Name, e.NameUnknown, e.VersionUnknown) {
				packages.add(e.Name, e.Version, newLockCopy("", e.Source, texts[e.StartByte]))
			}
		}
		return packages, uncompared, unread, lock.Refused
	}
	lock, texts := readLockfile(src)
	for _, e := range lock.Entries {
		// A link is no package of its own: its target is listed. A link with no listed target is said.
		if e.Link && e.NameUnknown != "link-target-not-listed" {
			continue
		}
		if !skip(e.Line, e.Path, e.Name, e.NameUnknown, e.VersionUnknown) {
			packages.add(e.Name, e.Version, newLockCopy(e.Path, e.Source, texts[e.Path]))
		}
	}
	return packages, uncompared, unread, lock.Refused
}

// DiffLockfiles compares the two sides of the lockfile at name, whose base name says the format. A nil side is a file
// that does not exist. It returns names, versions, source classes and line numbers, and no URL or checksum.
func DiffLockfiles(name string, oldSrc, newSrc []byte) LockfileDelta {
	out := LockfileDelta{Path: name, Format: LockfileFormat(name)}
	switch {
	case oldSrc == nil && newSrc != nil:
		out.File = "new"
	case newSrc == nil && oldSrc != nil:
		out.File = "gone"
	}
	old, oldLeft, oldUnread, oldRefused := readLockSide(out.Format, lockOld, oldSrc, newSrc == nil)
	cur, newLeft, newUnread, newRefused := readLockSide(out.Format, lockNew, newSrc, oldSrc == nil)
	switch {
	case oldRefused != "" && newRefused != "":
		out.Unknown, out.UnknownSide = oldRefused, lockBoth
	case oldRefused != "":
		out.Unknown, out.UnknownSide = oldRefused, lockOld
	case newRefused != "":
		out.Unknown, out.UnknownSide = newRefused, lockNew
	}
	if out.Unknown != "" {
		return out
	}
	out.Added, out.Removed, out.Changed = []LockPackage{}, []LockPackage{}, []LockVersionChange{}
	out.SourceChanged, out.IntegrityRemoved = []LockSourceChange{}, []LockPackage{}
	out.Uncompared = append(oldLeft, newLeft...)
	slices.SortStableFunc(out.Uncompared, func(a, b LockUncompared) int {
		return cmp.Or(cmp.Compare(b.Side, a.Side), cmp.Compare(a.Line, b.Line))
	})
	out.Moved = new(int)
	dropUnread(old, cur, oldUnread, newUnread)
	dropUnread(cur, old, newUnread, oldUnread)
	names := slices.Concat(slices.Collect(maps.Keys(old)), slices.Collect(maps.Keys(cur)))
	slices.Sort(names)
	for _, n := range slices.Compact(names) {
		out.addName(n, old[n], cur[n])
	}
	return out
}

// dropUnread keeps an entry that one side could not read from reading as removed or added. The entry of the other
// side at the same install path is left out, and where there is none the whole name is.
func dropUnread(here, there lockSide, unreadHere, unreadThere []lockUnread) {
	for _, u := range unreadHere {
		if u.at != "" && slices.ContainsFunc(unreadThere, func(o lockUnread) bool { return o.at == u.at }) {
			continue
		}
		found := false
		for name, versions := range there {
			for v, copies := range versions {
				kept := slices.DeleteFunc(copies, func(c lockCopy) bool { return u.at != "" && c.at == u.at })
				if len(kept) == len(copies) {
					continue
				}
				found = true
				if versions[v] = kept; len(kept) == 0 {
					delete(versions, v)
				}
			}
			if len(versions) == 0 {
				delete(there, name)
			}
		}
		if !found {
			delete(here, u.name)
			delete(there, u.name)
		}
	}
}

// addName adds the rows of one package name. The package rows come from the counts of each version. The source and
// integrity rows come from pairs of entries.
func (d *LockfileDelta) addName(name string, old, cur map[string][]lockCopy) {
	versions := slices.Concat(slices.Collect(maps.Keys(old)), slices.Collect(maps.Keys(cur)))
	slices.Sort(versions)
	versions = slices.Compact(versions)

	sources := map[LockSourceChange]bool{}
	integrity := map[string]int{}
	var commits, hosts, locations, digests []string
	compare := func(version string, was, is lockCopy) {
		if was.source != is.source {
			sources[LockSourceChange{Name: name, Version: version, From: was.source, To: is.source}] = true
		}
		if was.integrity && !is.integrity {
			integrity[version]++
		}
		// Another source class has its own host, path and integrity, and the source row names it.
		if was.source != is.source {
			return
		}
		if was.host != is.host {
			hosts = append(hosts, version)
		}
		// Another version has its own commit, path and integrity.
		if was.version == is.version {
			if was.commit != is.commit {
				commits = append(commits, version)
			}
			if was.host == is.host && was.location != is.location {
				locations = append(locations, version)
			}
			if was.digest != "" && is.digest != "" && was.digest != is.digest {
				digests = append(digests, version)
			}
		}
	}
	// An npm entry that keeps its install path is one entry, whatever its version became.
	kept := map[string]bool{}
	if d.Format == "npm" {
		at := map[string]lockCopy{}
		for _, copies := range old {
			for _, c := range copies {
				at[c.at] = c
			}
		}
		for _, v := range versions {
			for _, c := range cur[v] {
				if was, ok := at[c.at]; ok {
					compare(v, was, c)
					kept[c.at] = true
				}
			}
		}
	}
	// The other entries pair by version, and then across one changed version.
	others := func(copies []lockCopy) []lockCopy {
		return slices.DeleteFunc(slices.Clone(copies), func(c lockCopy) bool { return kept[c.at] })
	}

	var lost, gained []string
	left, right := map[string][]lockCopy{}, map[string][]lockCopy{}
	for _, v := range versions {
		if n := len(old[v]) - len(cur[v]); n > 0 {
			lost = append(lost, v)
		} else if n < 0 {
			gained = append(gained, v)
		}
		if d.Format == "npm" {
			stayed := 0
			for _, a := range old[v] {
				if slices.ContainsFunc(cur[v], func(b lockCopy) bool { return a.at == b.at }) {
					stayed++
				}
			}
			*d.Moved += min(len(old[v]), len(cur[v])) - stayed
		}
		left[v], right[v] = pairLockCopies(others(old[v]), others(cur[v]), func(a, b lockCopy) { compare(v, a, b) })
	}

	count := func(side map[string][]lockCopy, other map[string][]lockCopy, v string) int {
		return len(side[v]) - len(other[v])
	}
	if len(lost) == 1 && len(gained) == 1 {
		from, to := lost[0], gained[0]
		d.Changed = append(d.Changed, LockVersionChange{Name: name, From: from, To: to,
			FromCopies: lockCopies(count(old, cur, from)), ToCopies: lockCopies(count(cur, old, to))})
		pairLockCopies(left[from], right[to], func(a, b lockCopy) { compare(to, a, b) })
	} else {
		for _, v := range lost {
			d.Removed = append(d.Removed, lockPackage(name, v, count(old, cur, v)))
		}
		for _, v := range gained {
			d.Added = append(d.Added, lockPackage(name, v, count(cur, old, v)))
		}
	}

	d.SourceChanged = append(d.SourceChanged, slices.SortedFunc(maps.Keys(sources), func(a, b LockSourceChange) int {
		return cmp.Or(cmp.Compare(a.Version, b.Version), cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To))
	})...)
	for _, v := range slices.Sorted(maps.Keys(integrity)) {
		d.IntegrityRemoved = append(d.IntegrityRemoved, lockPackage(name, v, integrity[v]))
	}
	rows := func(into *[]LockPackage, versions []string) {
		slices.Sort(versions)
		for _, v := range slices.Compact(slices.Clone(versions)) {
			n := 0
			for _, other := range versions {
				if other == v {
					n++
				}
			}
			*into = append(*into, lockPackage(name, v, n))
		}
	}
	rows(&d.CommitChanged, commits)
	rows(&d.HostChanged, hosts)
	rows(&d.LocationChanged, locations)
	rows(&d.IntegrityChanged, digests)
}

// pairLockCopies pairs entries of two sides, equal ones first and the rest in a fixed order, calls each with every
// pair and returns what has no partner.
func pairLockCopies(was, is []lockCopy, each func(a, b lockCopy)) (lost, gained []lockCopy) {
	order := func(a, b lockCopy) int {
		marked := func(c lockCopy) int {
			if c.integrity {
				return 1
			}
			return 0
		}
		return cmp.Or(cmp.Compare(a.source, b.source), cmp.Compare(marked(a), marked(b)), cmp.Compare(a.at, b.at))
	}
	was, is = slices.Clone(was), slices.Clone(is)
	slices.SortFunc(was, order)
	slices.SortFunc(is, order)
	was = slices.DeleteFunc(was, func(a lockCopy) bool {
		same := func(b lockCopy) bool {
			return a.source == b.source && a.host == b.host && a.location == b.location && a.commit == b.commit && a.digest == b.digest
		}
		i := slices.IndexFunc(is, same)
		if i < 0 {
			return false
		}
		each(a, is[i])
		is = slices.Delete(is, i, i+1)
		return true
	})
	was = slices.DeleteFunc(was, func(a lockCopy) bool {
		i := slices.IndexFunc(is, func(b lockCopy) bool { return a.source == b.source && a.integrity == b.integrity })
		if i < 0 {
			return false
		}
		each(a, is[i])
		is = slices.Delete(is, i, i+1)
		return true
	})
	n := min(len(was), len(is))
	for i := range n {
		each(was[i], is[i])
	}
	return was[n:], is[n:]
}

// lockCopies is the count a row writes, which is none for one entry.
func lockCopies(n int) int {
	if n > 1 {
		return n
	}
	return 0
}

func lockPackage(name, version string, copies int) LockPackage {
	p := LockPackage{Name: name, Version: version, Copies: lockCopies(copies)}
	if version == "" {
		p.VersionUnknown = "not-written"
	}
	return p
}

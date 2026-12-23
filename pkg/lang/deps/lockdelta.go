package deps

import (
	"cmp"
	"maps"
	"path"
	"slices"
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
	Uncompared       []LockUncompared    `json:"uncompared,omitempty"`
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
	at, source string
	integrity  bool
}

// lockSide is one side's entries by name and version.
type lockSide map[string]map[string][]lockCopy

func (s lockSide) add(name, version string, c lockCopy) {
	if s[name] == nil {
		s[name] = map[string][]lockCopy{}
	}
	c.source = cmp.Or(c.source, "unknown")
	s[name][version] = append(s[name][version], c)
}

// readLockSide reads one side. A nil src is an absent file, which holds nothing.
func readLockSide(format, side string, src []byte) (packages lockSide, uncompared []LockUncompared, refused string) {
	packages = lockSide{}
	if src == nil {
		return packages, nil, ""
	}
	// An entry with no version is compared as such. Any other unread name or version is left out and said.
	skip := func(line int, name, version string) bool {
		for _, reason := range []string{name, version} {
			if reason != "" && reason != "not-written" {
				uncompared = append(uncompared, LockUncompared{Side: side, Line: line, Reason: reason})
				return true
			}
		}
		return false
	}
	if format == "cargo" {
		lock := ReadCargoLockfile(src)
		for _, e := range lock.Entries {
			// cargo metadata lists no package for an unused patch.
			if !e.UnusedPatch && !skip(e.Line, e.NameUnknown, e.VersionUnknown) {
				packages.add(e.Name, e.Version, lockCopy{source: e.Source, integrity: e.Checksum})
			}
		}
		return packages, uncompared, lock.Refused
	}
	lock := ReadLockfile(src)
	for _, e := range lock.Entries {
		// A link is no package of its own: its target is listed. A link with no listed target is said.
		if e.Link && e.NameUnknown != "link-target-not-listed" {
			continue
		}
		if !skip(e.Line, e.NameUnknown, e.VersionUnknown) {
			packages.add(e.Name, e.Version, lockCopy{at: e.Path, source: e.Source, integrity: e.Integrity})
		}
	}
	return packages, uncompared, lock.Refused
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
	old, oldLeft, oldRefused := readLockSide(out.Format, lockOld, oldSrc)
	cur, newLeft, newRefused := readLockSide(out.Format, lockNew, newSrc)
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
	names := slices.Concat(slices.Collect(maps.Keys(old)), slices.Collect(maps.Keys(cur)))
	slices.Sort(names)
	for _, n := range slices.Compact(names) {
		out.addName(n, old[n], cur[n])
	}
	return out
}

// addName adds the rows of one package name. The package rows come from the counts of each version. The source and
// integrity rows come from pairs of entries.
func (d *LockfileDelta) addName(name string, old, cur map[string][]lockCopy) {
	versions := slices.Concat(slices.Collect(maps.Keys(old)), slices.Collect(maps.Keys(cur)))
	slices.Sort(versions)
	versions = slices.Compact(versions)

	sources := map[LockSourceChange]bool{}
	integrity := map[string]int{}
	compare := func(version string, was, is lockCopy) {
		if was.source != is.source {
			sources[LockSourceChange{Name: name, Version: version, From: was.source, To: is.source}] = true
		}
		if was.integrity && !is.integrity {
			integrity[version]++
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

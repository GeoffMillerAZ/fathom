package deps

import (
	"context"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// GoDirectoryMembership records direct, ordinary Go package members. Members
// includes every regular candidate admitted by the union build-header rule.
// Conditional lists the members guarded by a constraint, target name or cgo.
// Excluded lists candidates the header rule does not admit. Package is empty
// unless every admitted member's clause and imports parse, all share one
// clause, no admitted file has conflicting target constraints, and every
// candidate could be read. An invalid build constraint cannot establish
// that a candidate is excluded. Listed attests the directory read.
//
// With a WithGoBuildConfig view, Members lists the files selected by that
// build. Package also requires known membership and compatible cgo exclusions.
// Conditional and Excluded are empty in that view.
type GoDirectoryMembership struct {
	Members     []string
	Conditional []string
	Excluded    []string
	Package     string
	Listed      bool

	entries []fs.DirEntry
	files   map[string]*needsGoFile
	failure UnknownCode
}

// GoDirectoryMembers reads direct non-test Go members from a stable,
// repository-rooted filesystem. Directory and source bounds are the Go
// dependency reader's bounds. A dot or underscore prefix excludes an entry.
func GoDirectoryMembers(ctx context.Context, view fs.FS, dir string) GoDirectoryMembership {
	if configured, ok := view.(*goBuildView); ok {
		directory := configured.directory(ctx, dir)
		members := GoDirectoryMembership{Listed: directory.listed, Members: slices.Clone(directory.in)}
		if directory.canExpand {
			members.Package = directory.packageName
		}
		return members
	}
	u := newGoUnion(ctx, view)
	entries, code := packageEntries(u.repo, dir)
	membership := GoDirectoryMembership{Listed: code == "", entries: entries, files: u.files, failure: code}
	valid := true
	for _, entry := range entries {
		if !goDirectoryCandidate(entry) {
			continue
		}
		if !entry.Type().IsRegular() {
			valid = false
			continue
		}
		name := path.Join(dir, entry.Name())
		f := u.File(name)
		if f.Skip != "" {
			valid = false
			continue
		}
		if !f.Admitted {
			// A rejected constraint can also mean the header failed
			// to parse. Only a recognized ignore exclusion is safe
			// beside another member in a union graph.
			valid = valid && f.Ignore
			membership.Excluded = append(membership.Excluded, name)
			continue
		}
		membership.Members = append(membership.Members, name)
		if f.Conditional {
			membership.Conditional = append(membership.Conditional, name)
		}
		if membership.Package == "" {
			membership.Package = f.Package
		}
		valid = valid && f.Header && !f.targetConflict && f.Package == membership.Package
	}
	if !valid {
		membership.Package = ""
	}
	return membership
}

func goDirectoryCandidate(entry fs.DirEntry) bool {
	name := entry.Name()
	return !entry.IsDir() && !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_") &&
		strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
}

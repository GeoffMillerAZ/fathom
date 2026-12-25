package gittree

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var (
	// ErrShallow is a walk that reaches the boundary of a shallow repository.
	ErrShallow = errors.New("shallow boundary")
	// ErrNotFirstParent is an old commit that is not on the first-parent chain.
	ErrNotFirstParent = errors.New("not on the first-parent chain")
	// ErrReplaced is a repository with replace refs or grafts, which change
	// the parents git reports.
	ErrReplaced = errors.New("replaced or grafted history")
)

// Chain is the first-parent chain of one commit range.
type Chain struct {
	Old     string   // the excluded commit
	Commits []string // oldest first, the new commit last
	store   *store
}

// Open opens the tree of a commit of the chain, as OpenGitTree does.
func (c *Chain) Open(rev string) (*Tree, error) {
	t, err := c.store.openTree(rev)
	return t, withoutHostPath(err)
}

// ListFirstParents walks from newRev along first parents down to oldRev, which
// is excluded. A revision is what OpenGitTree takes. The order is the parent
// order and never a date. It returns no chain rather than a shorter one.
func ListFirstParents(dir, oldRev, newRev string, limits Limits) (*Chain, error) {
	limits, err := limits.withDefaults()
	if err != nil {
		return nil, err
	}
	s, err := openStore(dir, limits)
	if err != nil {
		return nil, withoutHostPath(err)
	}
	c, err := s.firstParents(oldRev, newRev)
	return c, withoutHostPath(err)
}

func (s *store) firstParents(oldRev, newRev string) (*Chain, error) {
	if err := s.replaced(); err != nil {
		return nil, err
	}
	shallow, err := s.shallow()
	if err != nil {
		return nil, err
	}
	cur, content, err := s.commit(newRev)
	if err != nil {
		return nil, err
	}
	// An absent old commit named by id is walked for, so that a shallow
	// repository is reported as one.
	end, _, oldErr := s.commit(oldRev)
	if oldErr != nil {
		id, ok := parseOID(oldRev)
		if !ok || !errors.Is(oldErr, ErrNotFound) && !errors.Is(oldErr, fs.ErrNotExist) {
			return nil, oldErr
		}
		end = id
	}
	c := &Chain{Old: end.String(), Commits: []string{}, store: s}
	for cur != end {
		if len(c.Commits) == s.limits.MaxCommits {
			return nil, fmt.Errorf("range over %d commits: %w", s.limits.MaxCommits, ErrLimit)
		}
		c.Commits = append(c.Commits, cur.String())
		if shallow[cur] {
			return nil, fmt.Errorf("commit %s: %w", cur, ErrShallow)
		}
		parent, ok, err := firstParent(content)
		if err != nil {
			return nil, fmt.Errorf("commit %s: %w", cur, err)
		}
		if !ok {
			if oldErr != nil {
				return nil, oldErr
			}
			return nil, fmt.Errorf("commit %s: %w", end, ErrNotFirstParent)
		}
		cur = parent
		if cur != end {
			if content, err = s.readKind(cur, "commit"); err != nil {
				return nil, err
			}
		}
	}
	if oldErr != nil {
		return nil, oldErr
	}
	slices.Reverse(c.Commits)
	return c, nil
}

// shallow is the commits at the boundary of a shallow repository.
func (s *store) shallow() (map[oid]bool, error) {
	shallow := map[oid]bool{}
	b, err := readFile(filepath.Join(s.common, "shallow"), maxIndexBytes)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, line := range strings.Fields(string(b)) {
		id, ok := parseOID(line)
		if !ok {
			return nil, fmt.Errorf("shallow file: %w", ErrCorrupt)
		}
		shallow[id] = true
	}
	return shallow, nil
}

// commit resolves rev, peels tags and returns the commit and its bytes.
func (s *store) commit(rev string) (oid, []byte, error) {
	id, err := openGitRevision(s, rev)
	if err != nil {
		return id, nil, err
	}
	for range 10 {
		kind, content, err := s.read(id)
		switch {
		case err != nil:
			return id, nil, err
		case kind == "commit":
			return id, content, nil
		case kind != "tag":
			return id, nil, fmt.Errorf("revision names a %s, not a commit: %w", kind, ErrUnsupported)
		}
		line, _, _ := strings.Cut(string(content), "\n")
		next, ok := strings.CutPrefix(line, "object ")
		if id, ok = parseTarget(next, ok); !ok {
			return id, nil, fmt.Errorf("tag without object line: %w", ErrCorrupt)
		}
	}
	return id, nil, fmt.Errorf("tag chain over 10: %w", ErrLimit)
}

func parseTarget(s string, found bool) (oid, bool) {
	id, ok := parseOID(s)
	return id, ok && found
}

// firstParent reads the line after the tree line. Git writes the parents there,
// so no later header or message is looked at.
func firstParent(content []byte) (oid, bool, error) {
	tree, rest, _ := strings.Cut(string(content), "\n")
	if !strings.HasPrefix(tree, "tree ") {
		return oid{}, false, fmt.Errorf("no tree line: %w", ErrCorrupt)
	}
	line, _, _ := strings.Cut(rest, "\n")
	value, ok := strings.CutPrefix(line, "parent ")
	if !ok {
		return oid{}, false, nil
	}
	id, valid := parseOID(value)
	if !valid {
		return oid{}, false, fmt.Errorf("parent line: %w", ErrCorrupt)
	}
	return id, true, nil
}

// replaced refuses a repository whose parents git would read differently, or
// whose refs this package cannot list.
func (s *store) replaced() error {
	if _, err := os.Stat(filepath.Join(s.common, "reftable")); err == nil {
		return fmt.Errorf("reftable: %w", ErrUnsupported)
	}
	loose, err := os.ReadDir(filepath.Join(s.common, "refs", "replace"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	packed, err := readFile(filepath.Join(s.common, "packed-refs"), maxIndexBytes)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	grafts, err := readFile(filepath.Join(s.common, "info", "grafts"), maxTextBytes)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if len(loose) > 0 || strings.Contains(string(packed), " refs/replace/") || len(strings.TrimSpace(string(grafts))) > 0 {
		return ErrReplaced
	}
	return nil
}

package gittree

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// minShortID is the fewest digits a short object id has.
const minShortID = 7

// openGitRevision resolves a full object id, a ref name or a unique short id,
// each of which may be followed by ~N for the Nth first parent of a commit.
// A ref name wins over a short id.
func openGitRevision(s *store, rev string) (oid, error) {
	missing := fmt.Errorf("revision %q: %w", rev, ErrNotFound)
	if at := strings.LastIndexByte(rev, '~'); at >= 0 {
		n, err := strconv.ParseUint(rev[at+1:], 10, 62)
		if at == 0 || err != nil {
			return oid{}, missing
		}
		if n > uint64(s.limits.MaxCommits) {
			return oid{}, fmt.Errorf("revision over %d parents: %w", s.limits.MaxCommits, ErrLimit)
		}
		// Replace refs and grafts change the parents git reports.
		if err := s.replaced(); err != nil {
			return oid{}, err
		}
		shallow, err := s.shallow()
		if err != nil {
			return oid{}, err
		}
		id, content, err := s.commit(rev[:at])
		if err != nil {
			return oid{}, err
		}
		for range n {
			if shallow[id] {
				return oid{}, fmt.Errorf("commit %s: %w", id, ErrShallow)
			}
			parent, ok, err := firstParent(content)
			if err != nil {
				return oid{}, fmt.Errorf("commit %s: %w", id, err)
			}
			if !ok {
				return oid{}, missing
			}
			id = parent
			if content, err = s.readKind(id, "commit"); err != nil {
				return oid{}, err
			}
		}
		return id, nil
	}
	id, err := s.resolve(rev)
	if errors.Is(err, ErrNotFound) && len(rev) >= minShortID && len(rev) < 2*len(id) &&
		strings.Trim(rev, "0123456789abcdef") == "" {
		return s.short(rev)
	}
	return id, err
}

// short finds the one object, loose or packed, whose id starts with prefix.
func (s *store) short(prefix string) (oid, error) {
	// An alternate store could hold a second object with the prefix.
	b, err := readFile(filepath.Join(s.common, "objects", "info", "alternates"), maxTextBytes)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return oid{}, err
	}
	if len(strings.TrimSpace(string(b))) > 0 {
		return oid{}, fmt.Errorf("short id with alternates: %w", ErrUnsupported)
	}
	found := map[oid]bool{}
	entries, err := os.ReadDir(filepath.Join(s.common, "objects", prefix[:2]))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return oid{}, err
	}
	for _, e := range entries {
		if id, ok := parseOID(prefix[:2] + e.Name()); ok && strings.HasPrefix(e.Name(), prefix[2:]) {
			found[id] = true
		}
	}
	first, err := hex.DecodeString(prefix[:2])
	if err != nil {
		return oid{}, err
	}
	for _, p := range s.packs {
		var from uint32
		if first[0] > 0 {
			from = p.fanout[first[0]-1]
		}
		for i := int(from); i < int(p.fanout[first[0]]); i++ {
			var id oid
			copy(id[:], p.ids[i*len(id):])
			if strings.HasPrefix(id.String(), prefix) {
				found[id] = true
			}
		}
	}
	if len(found) == 1 {
		for id := range found {
			return id, nil
		}
	}
	if len(found) > 1 {
		return oid{}, fmt.Errorf("revision %q names %d objects: %w", prefix, len(found), ErrNotFound)
	}
	return oid{}, fmt.Errorf("revision %q: %w", prefix, ErrNotFound)
}

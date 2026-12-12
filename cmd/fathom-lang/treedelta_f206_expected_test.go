package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type f206GitIdentity struct {
	mode, object string
}

type f206Candidate struct {
	removed, added []string
	unchanged      int
}

type f206NativeIdentity struct {
	Mode, Blob, Class, SHA256 string
	Bytes                     int64
	Removed, Added            []string
	Unchanged                 int
}

type f206Blob struct {
	size int64
	hash string
}

func f206RepoPaths(rows []treeRow) map[string]f206GitIdentity {
	m := make(map[string]f206GitIdentity, len(rows))
	for _, row := range rows {
		m[row.path] = f206GitIdentity{row.mode, row.object}
	}
	return m
}

func f206EligiblePath(name string, id f206GitIdentity) bool {
	if id.mode != "100644" && id.mode != "100755" && id.mode != "120000" {
		return false
	}
	if deltaName(name) != name {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		switch part {
		case ".git", ".hg", ".svn", ".bzr":
			return false
		}
	}
	return true
}

func f206Candidates(s f206Snapshot) map[f206GitIdentity]f206Candidate {
	old, new := f206RepoPaths(s.old), f206RepoPaths(s.new)
	held := map[f206GitIdentity]int{}
	for path, id := range old {
		if next, ok := new[path]; ok && next == id {
			held[id]++
		}
	}
	m := map[f206GitIdentity]f206Candidate{}
	for _, diff := range s.diffA {
		switch diff.status {
		case "A":
			id := new[diff.to]
			if f206EligiblePath(diff.to, id) {
				group := m[id]
				group.added = append(group.added, diff.to)
				m[id] = group
			}
		case "D":
			id := old[diff.from]
			if f206EligiblePath(diff.from, id) {
				group := m[id]
				group.removed = append(group.removed, diff.from)
				m[id] = group
			}
		}
	}
	for id, group := range m {
		if len(group.removed) == 0 || len(group.added) == 0 {
			delete(m, id)
			continue
		}
		group.unchanged = held[id]
		m[id] = group
	}
	return m
}

func f206ExactRenames(t *testing.T, repo string, pair deltaPair) map[f206Move]bool {
	t.Helper()
	raw := gitBytes(t, repo, nil, "diff", "-M100%", "--name-status", "-z", pair.parent, pair.child)
	fields := strings.Split(string(raw), "\x00")
	out := map[f206Move]bool{}
	for i := 0; i < len(fields)-1; {
		if i+1 >= len(fields)-1 {
			t.Fatalf("oracle B: short row at %d", i)
		}
		switch fields[i] {
		case "R100":
			if i+2 >= len(fields)-1 {
				t.Fatalf("oracle B: short rename at %d", i)
			}
			out[f206Move{fields[i+1], fields[i+2]}] = true
			i += 3
		case "A", "D", "M", "T":
			i += 2
		default:
			t.Fatalf("oracle B: unexpected row kind %q", fields[i])
		}
	}
	return out
}

// Compute the native size and digest before invoking the verb. Oversize
// blobs are drained in bounded memory and never get a comparison identity.
func f206Blobs(t *testing.T, repo string, ids []string) map[string]f206Blob {
	t.Helper()
	if len(ids) == 0 {
		return nil
	}
	ids = append([]string(nil), ids...)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	cmd := exec.Command("git", "-C", repo, "cat-file", "--batch")
	cmd.Stdin = strings.NewReader(strings.Join(ids, "\n") + "\n")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	reader := bufio.NewReader(stdout)
	blobs := make(map[string]f206Blob, len(ids))
	for _, id := range ids {
		line, err := reader.ReadString('\n')
		fields := strings.Fields(line)
		if err != nil || len(fields) != 3 || fields[0] != id || fields[1] != "blob" {
			t.Fatalf("cat-file %s: %q (%v)", id, line, err)
		}
		size, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil || size < 0 {
			t.Fatalf("cat-file %s: invalid size %q", id, fields[2])
		}
		hasher := sha256.New()
		var sink io.Writer = io.Discard
		if size <= lang.DefaultMaxFileBytes {
			sink = hasher
		}
		if _, err := io.CopyN(sink, reader, size); err != nil {
			t.Fatalf("cat-file %s payload: %v", id, err)
		}
		if delimiter, err := reader.ReadByte(); err != nil || delimiter != '\n' {
			t.Fatalf("cat-file %s delimiter: %q (%v)", id, delimiter, err)
		}
		blob := f206Blob{size: size}
		if size <= lang.DefaultMaxFileBytes {
			blob.hash = hex.EncodeToString(hasher.Sum(nil))
		}
		blobs[id] = blob
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("cat-file --batch: %v: %s", err, &stderr)
	}
	return blobs
}

func deriveF206Expected(t *testing.T, repo string, pair f206Pair, snapshot f206Snapshot) f206Expected {
	t.Helper()
	candidates := f206Candidates(snapshot)
	var renames map[f206Move]bool
	for _, group := range candidates {
		if len(group.removed) == 1 && len(group.added) == 1 && group.unchanged == 0 {
			renames = f206ExactRenames(t, repo, pair.deltaPair)
			break
		}
	}
	var ids []string
	for id, group := range candidates {
		if len(group.removed) == 1 && len(group.added) == 1 &&
			(group.unchanged != 0 || !renames[f206Move{group.removed[0], group.added[0]}]) {
			delete(candidates, id)
			continue
		}
		ids = append(ids, id.object)
	}
	blobs := f206Blobs(t, repo, ids)
	expected := f206Expected{moves: map[f206Move]view.FileIdentity{}, groups: map[view.FileIdentity]view.DeltaGroup{}}
	seen := map[view.FileIdentity]bool{}
	for id, group := range candidates {
		blob := blobs[id.object]
		row := f206NativeIdentity{
			Mode: id.mode, Blob: id.object, Bytes: blob.size, SHA256: blob.hash,
			Removed: group.removed, Added: group.added, Unchanged: group.unchanged,
		}
		isGroup := len(group.removed) > 1 || len(group.added) > 1
		if isGroup {
			row.Class = "C4"
		} else {
			row.Class = "C3"
		}
		if blob.hash == "" {
			row.Class += "-oversize"
		}
		expected.identities = append(expected.identities, row)
		if blob.hash == "" {
			continue
		}
		identity := view.FileIdentity{Kind: "file", Executable: id.mode == "100755", SHA256: blob.hash}
		if id.mode == "120000" {
			identity.Kind = "link"
		}
		if seen[identity] {
			t.Fatalf("multiple Git identities project to %v for %s", identity, pair.child)
		}
		seen[identity] = true
		if isGroup {
			expected.groups[identity] = view.DeltaGroup{
				Identity: identity, Removed: group.removed, Added: group.added, Unchanged: group.unchanged,
			}
		} else {
			expected.moves[f206Move{group.removed[0], group.added[0]}] = identity
		}
	}
	slices.SortFunc(expected.identities, func(a, b f206NativeIdentity) int {
		if order := strings.Compare(a.Blob, b.Blob); order != 0 {
			return order
		}
		return strings.Compare(a.Mode, b.Mode)
	})
	if len(expected.moves) != pair.c3 || len(expected.groups) != pair.c4 {
		t.Fatalf("pair receipt %s %s: Git expectations C3=%d C4=%d, manifest C3=%d C4=%d",
			pair.repo, pair.child, len(expected.moves), len(expected.groups), pair.c3, pair.c4)
	}
	return expected
}

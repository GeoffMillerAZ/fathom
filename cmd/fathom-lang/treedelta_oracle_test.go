package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The LX-42 oracle harness grades treedelta against git on the registered
// pair manifest. It is opt-in: FATHOM_LX42_REPOS names a directory holding a
// full-history bare clone <repo>.git of every manifest repository, outside
// this repository. Each pair is materialized from git ls-tree and git
// cat-file, never by checkout or archive, and every entry's kind is asserted
// with Lstat. FATHOM_LX42_OUT, when set, receives the summary as JSON.

type deltaPair struct {
	repo, parent, child string
}

type deltaGrade struct {
	Pairs, PairsRead, PairsRefused  int
	OraclePaths, ReadOraclePaths    int
	B1Matched, B1Residual           int
	B1Disagree, B1Unclaimed         int
	B2Paths, B2Explained            int
	B2Unexplained, B2Extra, B2Twice int
	B3Supply, B3Ours                int
	B3Hits, B3OursInOracle          int
	B4Groups                        int
	B5Mismatch                      int
	Refusals                        map[string]int
	Residuals                       map[string]int
	Examples                        []string
	PairMillis                      []int64
}

func TestLX42TreeDeltaOracle(t *testing.T) {
	repos := os.Getenv("FATHOM_LX42_REPOS")
	if repos == "" {
		t.Skip("FATHOM_LX42_REPOS not set")
	}
	pairs := readDeltaPairs(t, filepath.Join("..", "..", "calibration", "oracles", "git-diff", "pairs.tsv"))
	grade := deltaGrade{Refusals: map[string]int{}, Residuals: map[string]int{}}
	first := map[deltaPair][32]byte{}
	for _, p := range pairs {
		first[p] = gradeDeltaPair(t, repos, p, 1, &grade)
	}
	// B5: a second pass in shuffled order at four workers on fresh trees.
	shuffled := slices.Clone(pairs)
	rand.New(rand.NewPCG(42, 42)).Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	for _, p := range shuffled {
		if digest := gradeDeltaPair(t, repos, p, 4, nil); digest != first[p] {
			grade.B5Mismatch++
		}
	}
	slices.Sort(grade.PairMillis)
	raw, _ := json.MarshalIndent(grade, "", " ")
	t.Logf("LX-42 grade: %s", raw)
	if out := os.Getenv("FATHOM_LX42_OUT"); out != "" {
		if err := os.WriteFile(out, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if grade.B1Disagree != 0 || grade.B1Unclaimed != 0 || grade.B2Unexplained != 0 || grade.B2Extra != 0 || grade.B2Twice != 0 || grade.B5Mismatch != 0 {
		t.Fatalf("LX-42 bars: B1 disagree %d unclaimed %d, B2 unexplained %d extra %d twice %d, B5 mismatch %d",
			grade.B1Disagree, grade.B1Unclaimed, grade.B2Unexplained, grade.B2Extra, grade.B2Twice, grade.B5Mismatch)
	}
}

func readDeltaPairs(t *testing.T, name string) []deltaPair {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []deltaPair
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		line := scan.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) != 5 {
			t.Fatalf("manifest row %q", line)
		}
		out = append(out, deltaPair{repo: cols[0], parent: cols[3], child: cols[4]})
	}
	if err := scan.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func gitBytes(t *testing.T, repo string, stdin []byte, args ...string) []byte {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	cmd.Stdin = bytes.NewReader(stdin)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return out
}

type treeRow struct{ mode, kind, object, path string }

func lsTree(t *testing.T, repo, sha string) []treeRow {
	var rows []treeRow
	for _, rec := range strings.Split(string(gitBytes(t, repo, nil, "ls-tree", "-r", "-z", "--full-tree", sha)), "\x00") {
		if rec == "" {
			continue
		}
		meta, name, _ := strings.Cut(rec, "\t")
		f := strings.Fields(meta)
		rows = append(rows, treeRow{f[0], f[1], f[2], name})
	}
	return rows
}

// materialize writes a commit's tree: regular files with their bytes and
// executable bit, symlinks with the blob text as target, gitlinks as a
// directory holding a .git marker.
func materialize(t *testing.T, repo, sha, root string) []treeRow {
	t.Helper()
	rows := lsTree(t, repo, sha)
	materializeDeltaRows(t, repo, root, rows)
	return rows
}

func materializeDeltaRows(t *testing.T, repo, root string, rows []treeRow) {
	t.Helper()
	var want bytes.Buffer
	for _, r := range rows {
		if r.kind == "blob" {
			want.WriteString(r.object + "\n")
		}
	}
	batch := gitBytes(t, repo, want.Bytes(), "cat-file", "--batch")
	blobs := map[string][]byte{}
	for len(batch) > 0 {
		header, rest, _ := bytes.Cut(batch, []byte("\n"))
		f := strings.Fields(string(header))
		size, err := strconv.Atoi(f[2])
		if err != nil {
			t.Fatalf("cat-file header %q", header)
		}
		blobs[f[0]] = rest[:size]
		batch = rest[size+1:]
	}
	for _, r := range rows {
		full := filepath.Join(root, filepath.FromSlash(r.path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		var kind fs.FileMode
		switch r.mode {
		case "160000":
			kind = fs.ModeDir
			if err := os.MkdirAll(full, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(full, ".git"), []byte("gitdir: marker\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		case "120000":
			kind = fs.ModeSymlink
			if err := os.Symlink(string(blobs[r.object]), full); err != nil {
				t.Fatal(err)
			}
		default:
			if err := os.WriteFile(full, blobs[r.object], 0o644); err != nil {
				t.Fatal(err)
			}
			if r.mode == "100755" {
				if err := os.Chmod(full, 0o755); err != nil {
					t.Fatal(err)
				}
			}
		}
		info, err := os.Lstat(full)
		if err != nil || info.Mode().Type() != kind || kind == 0 && (info.Mode().Perm()&0o100 != 0) != (r.mode == "100755") {
			t.Fatalf("%s: %s materialized as %v (%v)", r.path, r.mode, info.Mode(), err)
		}
	}
}

type diffRow struct{ status, oldMode, newMode, from, to string }

func gitDiff(t *testing.T, repo string, p deltaPair, mode string) []diffRow {
	t.Helper()
	recs := strings.Split(string(gitBytes(t, repo, nil, "diff", "--raw", "-z", "--no-abbrev", mode, p.parent, p.child)), "\x00")
	var out []diffRow
	for i := 0; i+1 < len(recs); {
		f := strings.Fields(strings.TrimPrefix(recs[i], ":"))
		row := diffRow{status: f[4], oldMode: f[0], newMode: f[1], from: recs[i+1], to: recs[i+1]}
		i += 2
		if strings.HasPrefix(row.status, "R") || strings.HasPrefix(row.status, "C") {
			row.to = recs[i]
			i++
		}
		out = append(out, row)
	}
	return out
}

func deltaName(name string) string {
	if !utf8.ValidString(name) || strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) }) {
		return strconv.Quote(name)
	}
	return name
}

// explainedBy reports whether name or one of its directories is a skip or
// residual the root names.
func explainedBy(root view.DeltaRoot, name string) bool {
	named := map[string]bool{}
	for _, s := range append(slices.Clone(root.Skipped), root.Residuals...) {
		named[s.Path] = true
	}
	for p := name; p != "."; p = path.Dir(p) {
		if named[p] || named[strconv.Quote(p)] {
			return true
		}
	}
	return false
}

// gradeDeltaPair materializes one pair, runs treedelta and, when grade is
// not nil, scores it. It returns the digest of the output bytes.
func gradeDeltaPair(t *testing.T, repos string, p deltaPair, workers int, grade *deltaGrade) [32]byte {
	t.Helper()
	repo := filepath.Join(repos, p.repo+".git")
	base := t.TempDir()
	oldRoot, newRoot := filepath.Join(base, "old"), filepath.Join(base, "new")
	oldRows := materialize(t, repo, p.parent, oldRoot)
	newRows := materialize(t, repo, p.child, newRoot)
	start := time.Now()
	result := treeDelta(context.Background(), oldRoot, newRoot, true, workers)
	elapsed := time.Since(start)
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	if err := os.RemoveAll(base); err != nil {
		t.Fatal(err)
	}
	if grade == nil {
		return digest
	}
	rowsA := gitDiff(t, repo, p, "--no-renames")
	grade.Pairs++
	grade.OraclePaths += len(rowsA)
	if result.Old.Refused != "" || result.New.Refused != "" {
		grade.PairsRefused++
		grade.Refusals[result.Old.Refused+"|"+result.New.Refused]++
		return digest
	}
	grade.PairsRead++
	grade.ReadOraclePaths += len(rowsA)
	grade.PairMillis = append(grade.PairMillis, elapsed.Milliseconds())
	for _, r := range result.Residuals {
		grade.Residuals[r.Reason]++
	}
	example := func(format string, args ...any) {
		if len(grade.Examples) < 40 {
			grade.Examples = append(grade.Examples, p.repo+" "+p.child[:12]+": "+fmt.Sprintf(format, args...))
		}
	}

	gradeDeltaPaths(oldRows, newRows, rowsA, result, grade, example)

	// B3 and B4 supply, read as oracle B pairs them.
	unchangedIDs := map[string]bool{}
	byPath := map[string]string{}
	for _, r := range oldRows {
		byPath[r.path] = r.mode + r.object
	}
	for _, r := range newRows {
		if byPath[r.path] == r.mode+r.object {
			unchangedIDs[r.mode+r.object] = true
		}
	}
	oldID := map[string]string{}
	for _, r := range oldRows {
		oldID[r.path] = r.mode + r.object
	}
	ours := map[[2]string]bool{}
	for _, m := range result.Moves {
		ours[[2]string{m.From, m.To}] = true
	}
	grade.B3Ours += len(result.Moves)
	renames := map[[2]string]bool{}
	for _, r := range gitDiff(t, repo, p, "-M100%") {
		if strings.HasPrefix(r.status, "R") {
			renames[[2]string{deltaName(r.from), deltaName(r.to)}] = true
		}
		if !strings.HasPrefix(r.status, "R") || r.oldMode != r.newMode || unchangedIDs[oldID[r.from]] {
			continue
		}
		grade.B3Supply++
		if ours[[2]string{deltaName(r.from), deltaName(r.to)}] {
			grade.B3Hits++
		}
	}
	for move := range ours {
		if renames[move] {
			grade.B3OursInOracle++
		} else {
			example("B3 move %q -> %q is not an oracle B rename", move[0], move[1])
		}
	}
	for _, g := range result.Groups {
		if len(g.Removed) > 1 || len(g.Added) > 1 {
			grade.B4Groups++
		}
	}
	return digest
}

// gradeDeltaPaths is the shared B1/B2 comparison for the historical and F206 readings.
func gradeDeltaPaths(oldRows, newRows []treeRow, rowsA []diffRow, result view.DeltaResult, grade *deltaGrade, example func(string, ...any)) {
	// B1, both directions: every oracle row is matched or explained, and
	// every decided claim is an oracle row.
	class := map[string]string{}
	for _, e := range result.Entries {
		class[e.Path] = e.Status
	}
	for _, m := range result.Moves {
		class[m.From], class[m.To] = "moved-from", "moved-to"
	}
	residual := map[string]bool{}
	for _, r := range result.Residuals {
		residual[r.Path] = true
	}
	claimed := map[string]bool{}
	for _, r := range rowsA {
		name := deltaName(r.from)
		claimed[name] = true
		want := map[string][]string{"A": {"added", "moved-to"}, "D": {"removed", "moved-from"}, "M": {"changed"}, "T": {"changed"}}[r.status[:1]]
		switch {
		case slices.Contains(want, class[name]):
			grade.B1Matched++
		case class[name] == "" && (residual[name] || explainedBy(result.Old, name) || explainedBy(result.New, name)):
			grade.B1Residual++
		default:
			grade.B1Disagree++
			example("B1 %s %q read %q", r.status, name, class[name])
		}
	}
	for name := range class {
		if !claimed[name] {
			grade.B1Unclaimed++
			example("B1 claim %q %s with no oracle row", name, class[name])
		}
	}

	// B2: every ls-tree path of each root is listed once or explained.
	for _, side := range []struct {
		rows []treeRow
		root view.DeltaRoot
		mine []string
	}{
		{oldRows, result.Old, sideListed(result, true)},
		{newRows, result.New, sideListed(result, false)},
	} {
		seen := map[string]int{}
		for _, name := range side.mine {
			seen[name]++
		}
		git := map[string]bool{}
		for _, r := range side.rows {
			name := deltaName(r.path)
			git[name] = true
			grade.B2Paths++
			switch {
			case seen[name] == 1:
			case seen[name] > 1:
				grade.B2Twice++
				example("B2 %q listed %d times", name, seen[name])
			case explainedBy(side.root, r.path):
				grade.B2Explained++
			default:
				grade.B2Unexplained++
				example("B2 %q unlisted", name)
			}
		}
		for name := range seen {
			if !git[name] && !explainedBy(side.root, name) {
				grade.B2Extra++
				example("B2 %q listed, not in ls-tree", name)
			}
		}
	}
}

// sideListed is every path the delta lists for one root.
func sideListed(r view.DeltaResult, old bool) []string {
	var out []string
	root := r.New
	if old {
		root = r.Old
	}
	out = append(out, root.Unchanged...)
	for _, e := range r.Entries {
		if e.Status == view.DeltaChanged || (old && e.Status == view.DeltaRemoved) || (!old && e.Status == view.DeltaAdded) {
			out = append(out, e.Path)
		}
	}
	for _, m := range r.Moves {
		if old {
			out = append(out, m.From)
		} else {
			out = append(out, m.To)
		}
	}
	for _, s := range root.Residuals {
		out = append(out, s.Path)
	}
	return out
}

package cue_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/cue"
)

// The LX-74h count (K1 to K14, LX-NOTE-74h "Counts before code"). Opt-in:
// FATHOM_LX74H_REPOS names a directory, outside this repository, of bare
// clones of the public development subjects (cue.git, netmeta.git,
// catalog.git, dagger.git) holding each pin's first-parent history.
// FATHOM_LX74H_RUNTIME names a directory holding the two LX-74b runtime
// executables (cue-v0.16.1 and native-lsp), checked against
// calibration/oracles/lang-library/lx74b-holdout/runtime-artifacts.sha256.
// FATHOM_LX74H_OUT is a new directory for the frozen pool, the native
// receipts, the reader facts and count.json. FATHOM_LX74H_PYTHON is the
// CPython 3.13 executable (default python3.13).
//
// Pool. The kit pin history: the 23 commits that move a kit mirror's
// .vendor-commit up to lx74hKitBase, each against its parent, modified .cue
// files under the two mirrors. Each development subject: git log
// --first-parent -n 200 PIN -- '*.cue', each commit against its first
// parent, modified .cue files only. The pool is de-duplicated by commit and
// path, kit pins first. The fathom subject is this repository's own history.
//
// The native side is calibration/oracles/lang-library/lx74h-count/count.py
// over the LX-74b instrument. This test only freezes the pool, captures the
// language server receipts, and reads each side through the CUE door for the
// three counts the note reads from the reader (K9, K10 and the K13 symbols).
// No delta is computed on the product side. FATHOM_LX74H_ONLY, a comma list
// of subject names, restricts a development run; its pool records the
// subjects it holds, so it is never read as the count.

const (
	lx74hKitBase = "ef3a5b8b5eaffb0efb75eccb6a158d835f6b1add"
	lx74hCueSHA  = "e409bdc550f462421f525b09fcaaffc42a30faadaeee5c3305073dd53bd26af1"
	lx74hLSPSHA  = "f784d761b4702ea81a59c9fad8a3ec4f0a7031e4cfd61e5eca98c011d717c446"
	lx74hHistory = 200
	lx74hChunk   = 250
)

type lx74hSubject struct {
	Name       string `json:"name"`
	Repository string `json:"repository"`
	Pin        string `json:"pin"`
	Ref        string `json:"ref"`
	clone      string // a bare clone under FATHOM_LX74H_REPOS, "" for this repository
}

// The subjects by pin. The CUE, NetMeta and fathom pins are those of the
// LX-74b development pool (calibration/corpus.d/cue.yaml); catalog and dagger
// are the spent LX-74b holdout subjects (T74-R3).
var lx74hSubjects = []lx74hSubject{
	{Name: "kit", Repository: "this repository, kit pin commits", Pin: lx74hKitBase, Ref: "23 kit pin commits"},
	{Name: "cue", Repository: "cue-lang/cue", Pin: "6d609d768f1686f9a3a2a20197cacdbb70e5c79d", Ref: "v0.16.1", clone: "cue.git"},
	{Name: "netmeta", Repository: "monogon/NetMeta", Pin: "b93a56d13f7333d5368f950f96faa7488f1719f2", Ref: "main", clone: "netmeta.git"},
	{Name: "fathom", Repository: "this repository", Pin: "90f0a01fa2df1c74eaeb875f13b61b31133ee09b", Ref: "main"},
	{Name: "catalog", Repository: "kubevela/catalog", Pin: "bb2a97c2eef1378c32ff22c94b6f45a99e056fff", Ref: "master", clone: "catalog.git"},
	{Name: "dagger", Repository: "dagger/dagger", Pin: "ea275a3bafbc5b5c611e0b81bf2dd8a8add72f6b", Ref: "v0.2.36", clone: "dagger.git"},
}

var lx74hMirrors = []string{"third_party/agentic-kit", "third_party/app-kit"}

type lx74hSide struct {
	Blob  string   `json:"blob"`
	SHA   string   `json:"sha256"`
	Src   string   `json:"src"`
	Roots []string `json:"roots"`
	raw   []byte
	sibs  []string
}

type lx74hRevision struct {
	ID      string    `json:"id"`
	Subject string    `json:"subject"`
	Commit  string    `json:"commit"`
	Parent  string    `json:"parent"`
	Path    string    `json:"path"`
	Before  lx74hSide `json:"before"`
	After   lx74hSide `json:"after"`
}

type lx74hSubjectMeta struct {
	lx74hSubject
	Commits      int      `json:"commits"`
	RootCommits  int      `json:"root_commits"`
	Revisions    int      `json:"revisions"`
	Duplicates   int      `json:"duplicates"`
	NotRegular   int      `json:"not_regular"`
	SameBlob     int      `json:"same_blob"`
	PinCommits   []string `json:"pin_commits,omitempty"`
	SourceSHA256 string   `json:"source_sha256"`
}

type lx74hProduct struct {
	ID            string         `json:"id"`
	Side          string         `json:"side"`
	Dialect       string         `json:"dialect"`
	Skipped       string         `json:"skipped"`
	Incomplete    bool           `json:"incomplete"`
	Kinds         map[string]int `json:"kinds"`
	WholeWithheld bool           `json:"whole_withheld"`
	WholeReason   string         `json:"whole_reason"`
	Synthesized   int            `json:"synthesized"`
	Q2With        bool           `json:"q2_with"`
	Q2Without     bool           `json:"q2_without"`
}

func TestLX74hCount(t *testing.T) {
	repos := os.Getenv("FATHOM_LX74H_REPOS")
	if repos == "" {
		t.Skip("FATHOM_LX74H_REPOS not set: the LX-74h count is opt-in")
	}
	runtime, out := os.Getenv("FATHOM_LX74H_RUNTIME"), os.Getenv("FATHOM_LX74H_OUT")
	if runtime == "" || out == "" {
		t.Fatal("FATHOM_LX74H_RUNTIME and FATHOM_LX74H_OUT are required")
	}
	python := os.Getenv("FATHOM_LX74H_PYTHON")
	if python == "" {
		python = "python3.13"
	}
	for name, want := range map[string]string{"cue-v0.16.1": lx74hCueSHA, "native-lsp": lx74hLSPSHA} {
		raw, err := os.ReadFile(filepath.Join(runtime, name))
		if err != nil {
			t.Fatal(err)
		}
		if got := lx74hDigest(raw); got != want {
			t.Fatalf("%s digest %s, want %s", name, got, want)
		}
	}
	if err := os.Mkdir(out, 0o700); err != nil {
		t.Fatal(err)
	}
	self := strings.TrimSpace(lx74hGit(t, ".", "rev-parse", "--show-toplevel"))

	only := os.Getenv("FATHOM_LX74H_ONLY")
	revs, meta := lx74hPool(t, self, repos, only)
	poolPath := filepath.Join(out, "pool.ndjson")
	lx74hWritePool(t, poolPath, revs, meta)
	lspPath := filepath.Join(out, "lsp.ndjson")
	lx74hCapture(t, revs, runtime, out, lspPath)
	productPath := filepath.Join(out, "product.ndjson")
	lx74hProductFacts(t, revs, productPath)

	script := filepath.Join(self, "calibration", "oracles", "lang-library", "lx74h-count", "count.py")
	cmd := exec.Command(python, "-B", script, poolPath, lspPath, productPath,
		"--cue", filepath.Join(runtime, "cue-v0.16.1"), "--out", out)
	cmd.Stderr = os.Stderr
	verdict, err := cmd.Output()
	if err != nil {
		t.Fatalf("native count: %v", err)
	}
	t.Logf("LX-74h count: %s", bytes.TrimSpace(verdict))
}

func lx74hDigest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func lx74hGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	b, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, stderr.Bytes())
	}
	return string(b)
}

// lx74hBlobs reads blobs through one git cat-file --batch process.
type lx74hBlobs struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

func lx74hOpenBlobs(t *testing.T, dir string) *lx74hBlobs {
	cmd := exec.Command("git", "-C", dir, "cat-file", "--batch")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return &lx74hBlobs{cmd: cmd, in: in, out: bufio.NewReaderSize(stdout, 1<<20)}
}

func (b *lx74hBlobs) read(t *testing.T, oid string) []byte {
	t.Helper()
	if _, err := fmt.Fprintln(b.in, oid); err != nil {
		t.Fatal(err)
	}
	header, err := b.out.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	f := strings.Fields(header)
	if len(f) != 3 || f[0] != oid || f[1] != "blob" {
		t.Fatalf("cat-file %s: %q", oid, header)
	}
	n, err := strconv.Atoi(f[2])
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, n+1)
	if _, err := io.ReadFull(b.out, buf); err != nil {
		t.Fatal(err)
	}
	return buf[:n]
}

func (b *lx74hBlobs) close() {
	b.in.Close()
	b.cmd.Wait()
}

type lx74hChange struct{ oldMode, newMode, oldBlob, newBlob, path string }

func lx74hModified(t *testing.T, dir, parent, commit string, pathspec ...string) []lx74hChange {
	args := append([]string{"diff", "--raw", "-z", "--no-renames", "--no-abbrev", "--diff-filter=M", parent, commit, "--"}, pathspec...)
	fields := strings.Split(lx74hGit(t, dir, args...), "\x00")
	var out []lx74hChange
	for i := 0; i+1 < len(fields); i += 2 {
		meta := strings.Fields(strings.TrimPrefix(fields[i], ":"))
		if len(meta) != 5 {
			t.Fatalf("raw diff %q", fields[i])
		}
		if !strings.HasSuffix(fields[i+1], ".cue") {
			continue
		}
		out = append(out, lx74hChange{meta[0], meta[1], meta[2], meta[3], fields[i+1]})
	}
	slices.SortFunc(out, func(a, b lx74hChange) int { return strings.Compare(a.path, b.path) })
	return out
}

// lx74hTree lists the paths of one commit's tree that route a .cue file:
// every timoni.cue and every file under a cue.mod directory.
func lx74hTree(t *testing.T, dir, commit string, cache map[string][]string) []string {
	if got, ok := cache[commit]; ok {
		return got
	}
	var out []string
	for _, p := range strings.Split(lx74hGit(t, dir, "ls-tree", "-r", "-z", "--name-only", commit), "\x00") {
		if path.Base(p) == "timoni.cue" || strings.HasPrefix(p, "cue.mod/") || strings.Contains(p, "/cue.mod/") {
			out = append(out, p)
		}
	}
	cache[commit] = out
	return out
}

// lx74hRoots is what the LX-74b dialect rule reads: the directories holding
// a timoni.cue outside cue.mod that are the file's directory or above it.
func lx74hRoots(file string, tree []string) []string {
	roots := []string{}
	dir := path.Dir(file)
	for _, p := range tree {
		if path.Base(p) != "timoni.cue" || slices.Contains(strings.Split(path.Dir(p), "/"), "cue.mod") {
			continue
		}
		root := path.Dir(p)
		if root == "." || dir == root || strings.HasPrefix(dir+"/", root+"/") {
			roots = append(roots, root)
		}
	}
	slices.Sort(roots)
	return roots
}

func lx74hPool(t *testing.T, self, repos, only string) ([]lx74hRevision, []lx74hSubjectMeta) {
	seen := map[string]bool{}
	var revs []lx74hRevision
	var metas []lx74hSubjectMeta
	for _, s := range lx74hSubjects {
		if only != "" && !slices.Contains(strings.Split(only, ","), s.Name) {
			continue
		}
		dir := self
		if s.clone != "" {
			dir = filepath.Join(repos, s.clone)
		}
		if got := strings.TrimSpace(lx74hGit(t, dir, "rev-parse", "--verify", s.Pin+"^{commit}")); got != s.Pin {
			t.Fatalf("%s: pin %s resolves to %s", s.Name, s.Pin, got)
		}
		m := lx74hSubjectMeta{lx74hSubject: s}
		var commits []string
		var spec []string
		if s.Name == "kit" {
			commits = strings.Fields(lx74hGit(t, dir, "log", "--format=%H", s.Pin, "--",
				"third_party/agentic-kit/.vendor-commit", "third_party/app-kit/.vendor-commit"))
			if len(commits) != 23 {
				t.Fatalf("expected 23 kit pin commits, found %d", len(commits))
			}
			m.PinCommits = commits
			spec = lx74hMirrors
		} else {
			commits = strings.Fields(lx74hGit(t, dir, "log", "--first-parent", "-n", strconv.Itoa(lx74hHistory),
				"--format=%H", s.Pin, "--", "*.cue"))
			spec = []string{"*.cue"}
		}
		m.Commits = len(commits)
		blobs := lx74hOpenBlobs(t, dir)
		trees := map[string][]string{}
		var sources bytes.Buffer
		for _, commit := range commits {
			parents := strings.Fields(lx74hGit(t, dir, "rev-list", "--parents", "-1", commit))
			if len(parents) < 2 {
				m.RootCommits++
				continue
			}
			parent := parents[1]
			for _, ch := range lx74hModified(t, dir, parent, commit, spec...) {
				key := commit + "\x00" + ch.path
				if seen[key] {
					m.Duplicates++
					continue
				}
				seen[key] = true
				regular := func(mode string) bool { return mode == "100644" || mode == "100755" }
				if !regular(ch.oldMode) || !regular(ch.newMode) {
					m.NotRegular++
					continue
				}
				if ch.oldBlob == ch.newBlob {
					m.SameBlob++
					continue
				}
				before, after := blobs.read(t, ch.oldBlob), blobs.read(t, ch.newBlob)
				bt, at := lx74hTree(t, dir, parent, trees), lx74hTree(t, dir, commit, trees)
				r := lx74hRevision{
					ID: fmt.Sprintf("%s:%04d", s.Name, len(revs)), Subject: s.Name, Commit: commit, Parent: parent, Path: ch.path,
					Before: lx74hSide{Blob: ch.oldBlob, SHA: lx74hDigest(before), Src: base64.StdEncoding.EncodeToString(before),
						Roots: lx74hRoots(ch.path, bt), raw: before, sibs: bt},
					After: lx74hSide{Blob: ch.newBlob, SHA: lx74hDigest(after), Src: base64.StdEncoding.EncodeToString(after),
						Roots: lx74hRoots(ch.path, at), raw: after, sibs: at},
				}
				fmt.Fprintf(&sources, "%s %s %s %s %s\n", commit, ch.path, r.Before.SHA, r.After.SHA, ch.newBlob)
				revs = append(revs, r)
				m.Revisions++
			}
		}
		blobs.close()
		m.SourceSHA256 = lx74hDigest(sources.Bytes())
		metas = append(metas, m)
	}
	return revs, metas
}

func lx74hWritePool(t *testing.T, name string, revs []lx74hRevision, metas []lx74hSubjectMeta) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	if err := enc.Encode(map[string]any{"meta": map[string]any{"subjects": metas, "kit_base": lx74hKitBase,
		"history": lx74hHistory}}); err != nil {
		t.Fatal(err)
	}
	for _, r := range revs {
		if err := enc.Encode(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(name, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// lx74hCapture runs the pinned language server over every distinct source,
// each alone in its own directory under its own base name, keyed by its
// digest and base name. Module context does not change a file's document
// symbols except for a module file, which the native side withholds.
func lx74hCapture(t *testing.T, revs []lx74hRevision, runtime, out, dest string) {
	root := filepath.Join(out, "lsp-root")
	files := map[string][]byte{}
	for _, r := range revs {
		for _, s := range []lx74hSide{r.Before, r.After} {
			if len(s.raw) == 0 {
				continue
			}
			files[s.SHA+"/"+path.Base(r.Path)] = s.raw
		}
	}
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
		p := filepath.Join(root, filepath.FromSlash(k))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, files[k], 0o600); err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(keys)
	got := map[string][]byte{}
	for lo := 0; lo < len(keys); lo += lx74hChunk {
		chunk := keys[lo:min(lo+lx74hChunk, len(keys))]
		var in bytes.Buffer
		for _, k := range chunk {
			line, _ := json.Marshal(map[string]string{"id": k, "path": k})
			in.Write(append(line, '\n'))
		}
		cmd := exec.Command(filepath.Join(runtime, "native-lsp"), "-cue", filepath.Join(runtime, "cue-v0.16.1"), "-root", root)
		cmd.Env = append(os.Environ(), "CUE_REGISTRY=none", "CUE_CACHE_DIR="+filepath.Join(out, "cue-cache"))
		cmd.Stdin = &in
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		b, err := cmd.Output()
		if err != nil {
			t.Fatalf("native-lsp: %v: %s", err, stderr.Bytes())
		}
		for _, line := range bytes.Split(bytes.TrimSpace(b), []byte("\n")) {
			var row struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(line, &row); err != nil {
				t.Fatal(err)
			}
			if _, dup := got[row.ID]; dup {
				t.Fatalf("duplicate native receipt %s", row.ID)
			}
			got[row.ID] = append([]byte(nil), line...)
		}
	}
	var buf bytes.Buffer
	for _, k := range keys {
		line, ok := got[k]
		if !ok {
			t.Fatalf("missing native receipt %s", k)
		}
		buf.Write(append(line, '\n'))
	}
	if len(got) != len(keys) {
		t.Fatalf("%d native receipts for %d sources", len(got), len(keys))
	}
	if err := os.WriteFile(dest, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// lx74hProductFacts reads every side through the CUE door and keeps only
// what K9, K10 and K13 read: kinds, whole-file withholds, the synthesized
// test symbols and whether Q2 admits the side with and without its
// exemption. Each fact is labelled as read from the reader in the reading.
func lx74hProductFacts(t *testing.T, revs []lx74hRevision, dest string) {
	r := newReader(t, cue.Option())
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, rev := range revs {
		for _, side := range []struct {
			name string
			s    lx74hSide
		}{{"before", rev.Before}, {"after", rev.After}} {
			if len(side.s.raw) == 0 {
				continue
			}
			res, err := r.Extract(context.Background(), lang.File{Path: rev.Path, Src: side.s.raw, Siblings: side.s.sibs})
			if err != nil {
				t.Fatal(err)
			}
			if err := enc.Encode(lx74hFacts(rev.ID, side.name, rev.Path, res)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.WriteFile(dest, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func lx74hExact(s lang.Symbol) bool {
	return s.Node != nil && s.FingerprintWithheld == "" && s.SignatureFingerprint != "" && s.BodyFingerprint != ""
}

func lx74hFacts(id, side, file string, res lang.Result) lx74hProduct {
	p := lx74hProduct{ID: id, Side: side, Dialect: res.Dialect, Skipped: res.Skipped, Incomplete: res.Incomplete,
		Kinds: map[string]int{}}
	testdata := slices.Contains(strings.Split(path.Dir(file), "/"), "testdata")
	type at struct {
		kind      string
		line, end int
		name      string
	}
	exactTop := map[at]bool{}
	for _, s := range res.Symbols {
		p.Kinds[s.Kind]++
		if (s.Kind == "CUEField" || s.Kind == "CUEDefinition") && lx74hExact(s) && !strings.Contains(s.Name, ".") {
			exactTop[at{s.Kind, s.Line, s.EndLine, s.Name}] = true
		}
	}
	fields, withheld, exact, foreign := 0, 0, 0, 0
	for _, s := range res.Symbols {
		if s.Kind != "CUEField" && s.Kind != "CUEDefinition" {
			continue
		}
		fields++
		if lx74hExact(s) {
			exact++
			continue
		}
		withheld++
		x, ok := strings.CutPrefix(s.Name, "Test")
		synthesized := testdata && ok && s.FingerprintWithheld == "no-exact-node" && s.Node == nil &&
			!strings.Contains(s.Name, ".") && (exactTop[at{s.Kind, s.Line, s.EndLine, x}] || exactTop[at{s.Kind, s.Line, s.EndLine, "#" + x}])
		if synthesized {
			p.Synthesized++
		} else {
			foreign++
		}
	}
	readable := res.Skipped == "" && !res.Incomplete && exact > 0
	p.Q2With = readable && foreign == 0
	p.Q2Without = readable && withheld == 0
	switch {
	case res.Skipped != "":
		p.WholeWithheld, p.WholeReason = true, "skipped:"+res.Skipped
	case res.Incomplete:
		p.WholeWithheld, p.WholeReason = true, "incomplete"
	case fields > 0 && exact == 0:
		p.WholeWithheld, p.WholeReason = true, "every field withheld"
	}
	return p
}

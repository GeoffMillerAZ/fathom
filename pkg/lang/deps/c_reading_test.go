package deps_test

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

type cfamilyPins struct {
	Subjects []struct {
		Language, Name, Commit string
		Files                  int
		SelectionSHA256        string `json:"selection_sha256"`
	}
}

type cfamilyOracleFile struct {
	Path     string
	Stopped  bool
	Includes []struct {
		Resume int
		Target string
	}
}

// TestCIncludeReading grades the LX-16 C exact core against the clang
// depth-one oracle on the pinned development pool. It is opt-in: the corpus,
// its relocated copy and the oracle output live outside the repository.
func TestCIncludeReading(t *testing.T) {
	if os.Getenv("LX16_C_READING") != "1" {
		t.Skip("set LX16_C_READING=1 with LX16_CORPUS, LX16_RELOCATED and LX16_ORACLE for the pinned clang reading")
	}
	corpus, relocated, oracleDir := os.Getenv("LX16_CORPUS"), os.Getenv("LX16_RELOCATED"), os.Getenv("LX16_ORACLE")
	raw, err := os.ReadFile("../../../calibration/oracles/deps-cfamily/pins.json")
	if err != nil {
		t.Fatal(err)
	}
	var pins cfamilyPins
	if err := json.Unmarshal(raw, &pins); err != nil {
		t.Fatal(err)
	}
	r, err := deps.New(deps.TrustUnmeasured("c"))
	if err != nil {
		t.Fatal(err)
	}
	var pool cGrade
	for _, s := range pins.Subjects {
		if s.Language != "c" {
			continue
		}
		root := filepath.Join(corpus, s.Name)
		if head := gitOut(t, root, "rev-parse", "HEAD"); strings.TrimSpace(head) != s.Commit {
			t.Fatalf("%s: checkout at %s, pinned %s", s.Name, head, s.Commit)
		}
		files := cSelection(t, root)
		sum := sha256.Sum256([]byte(strings.Join(files, "\n") + "\n"))
		if len(files) != s.Files || hex.EncodeToString(sum[:]) != s.SelectionSHA256 {
			t.Fatalf("%s: selection %d files, sha %x", s.Name, len(files), sum)
		}
		inputs := make([]deps.Input, len(files))
		for i, f := range files {
			inputs[i] = deps.Input{Path: f, Dialect: "c"}
		}
		first := readJSON(t, r, root, inputs)
		if second := readJSON(t, r, root, inputs); !bytes.Equal(first, second) {
			t.Fatalf("%s: K5 repeated read differs", s.Name)
		}
		if moved := readJSON(t, r, filepath.Join(relocated, s.Name), inputs); !bytes.Equal(first, moved) {
			t.Fatalf("%s: K5 relocated read differs", s.Name)
		}
		var got []deps.FileDeps
		if err := json.Unmarshal(first, &got); err != nil {
			t.Fatal(err)
		}
		var oracle []cfamilyOracleFile
		b, err := os.ReadFile(filepath.Join(oracleDir, s.Name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, &oracle); err != nil {
			t.Fatal(err)
		}
		g := gradeC(t, root, got, oracle)
		t.Logf("%s %s", s.Name, g)
		pool.add(g)
	}
	t.Logf("pool %s", pool)
	if pool.wrong != 0 || pool.missing != 0 || pool.missingNoEdge != 0 {
		t.Errorf("K1 wrong %d, K2 missing %d (files with no edge: %d)", pool.wrong, pool.missing, pool.missingNoEdge)
	}
}

type cGrade struct {
	files, complete, completeWithEdge, edges, graded, wrong, unseen int
	k2Files, k2Stopped, missing, extra, k2Targets                   int
	k2NoEdgeFiles, missingNoEdge                                    int
	unknowns                                                        map[deps.UnknownCode]int
	wrongSites                                                      []string
}

func (g *cGrade) add(o cGrade) {
	g.files += o.files
	g.complete += o.complete
	g.completeWithEdge += o.completeWithEdge
	g.edges += o.edges
	g.graded += o.graded
	g.wrong += o.wrong
	g.unseen += o.unseen
	g.k2Files += o.k2Files
	g.k2Stopped += o.k2Stopped
	g.missing += o.missing
	g.extra += o.extra
	g.k2Targets += o.k2Targets
	g.k2NoEdgeFiles += o.k2NoEdgeFiles
	g.missingNoEdge += o.missingNoEdge
	if g.unknowns == nil {
		g.unknowns = map[deps.UnknownCode]int{}
	}
	for k, v := range o.unknowns {
		g.unknowns[k] += v
	}
	g.wrongSites = append(g.wrongSites, o.wrongSites...)
}

func (g cGrade) String() string {
	codes := make([]string, 0, len(g.unknowns))
	for k, v := range g.unknowns {
		codes = append(codes, string(k)+"="+strconv.Itoa(v))
	}
	slices.Sort(codes)
	return "files=" + strconv.Itoa(g.files) + " complete=" + strconv.Itoa(g.complete) + " complete_with_edge=" + strconv.Itoa(g.completeWithEdge) +
		" edges=" + strconv.Itoa(g.edges) + " K1_graded=" + strconv.Itoa(g.graded) + " K1_wrong=" + strconv.Itoa(g.wrong) + " K1_unseen=" + strconv.Itoa(g.unseen) +
		" K2_files=" + strconv.Itoa(g.k2Files) + " K2_stopped=" + strconv.Itoa(g.k2Stopped) + " K2_missing=" + strconv.Itoa(g.missing) +
		" K2_reader_targets=" + strconv.Itoa(g.k2Targets) + " B4_extra=" + strconv.Itoa(g.extra) +
		" K2_no_edge_files=" + strconv.Itoa(g.k2NoEdgeFiles) + " K2_no_edge_missing=" + strconv.Itoa(g.missingNoEdge) + " unknowns{" + strings.Join(codes, ",") + "}" +
		" wrong_sites=" + strings.Join(g.wrongSites, ";")
}

func gradeC(t *testing.T, root string, got []deps.FileDeps, oracle []cfamilyOracleFile) cGrade {
	t.Helper()
	byPath := map[string]cfamilyOracleFile{}
	for _, f := range oracle {
		byPath[f.Path] = f
	}
	g := cGrade{files: len(got), unknowns: map[deps.UnknownCode]int{}}
	for _, f := range got {
		for _, u := range f.Unknowns {
			if u.Code != deps.UnknownUnmeasuredReader {
				g.unknowns[u.Code]++
			}
		}
		if f.Complete {
			g.complete++
		}
		o, ok := byPath[f.Path]
		if !ok {
			t.Fatalf("oracle has no row for %s", f.Path)
		}
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f.Path)))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(src), "\n")
		for _, e := range f.Edges {
			g.edges++
			end := e.Line
			for end-1 < len(lines) && strings.HasSuffix(strings.TrimRight(lines[end-1], "\r"), "\\") {
				end++
			}
			i := slices.IndexFunc(o.Includes, func(inc struct {
				Resume int
				Target string
			}) bool {
				return inc.Resume-1 == end
			})
			if i < 0 {
				g.unseen++
				continue
			}
			g.graded++
			if o.Includes[i].Target != e.To {
				g.wrong++
				g.wrongSites = append(g.wrongSites, f.Path+":"+strconv.Itoa(e.Line))
			}
		}
		if !f.Complete {
			continue
		}
		if o.Stopped {
			g.k2Stopped++
		}
		if len(f.Edges) == 0 {
			// K2 over a complete file with no edge: the oracle must open no
			// in-subject file from it.
			g.k2NoEdgeFiles++
			for _, inc := range o.Includes {
				if inc.Target != "" {
					g.missingNoEdge++
					g.wrongSites = append(g.wrongSites, "missing:"+f.Path+"->"+inc.Target)
				}
			}
			continue
		}
		g.completeWithEdge++
		g.k2Files++
		reader := map[string]bool{}
		for _, e := range f.Edges {
			reader[e.To] = true
		}
		native := map[string]bool{}
		for _, inc := range o.Includes {
			if inc.Target != "" {
				native[inc.Target] = true
			}
		}
		g.k2Targets += len(reader)
		for tgt := range native {
			if !reader[tgt] {
				g.missing++
				g.wrongSites = append(g.wrongSites, "missing:"+f.Path+"->"+tgt)
			}
		}
		for tgt := range reader {
			if !native[tgt] {
				g.extra++
			}
		}
	}
	return g
}

func readJSON(t *testing.T, r *deps.Reader, root string, inputs []deps.Input) []byte {
	t.Helper()
	got, err := r.ReadFiles(t.Context(), os.DirFS(root), inputs)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func cSelection(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	for _, line := range strings.Split(gitOut(t, root, "ls-files", "-s"), "\n") {
		meta, p, ok := strings.Cut(line, "\t")
		if !ok || strings.HasPrefix(meta, "120000") || strings.HasPrefix(meta, "160000") {
			continue
		}
		if strings.HasSuffix(p, ".c") || strings.HasSuffix(p, ".h") {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Compare(a, b) })
	return out
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "core.quotepath=off"}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

package main

import (
	"context"
	"encoding/json"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// LX-40 bar 3 harness. Opt-in: FATHOM_LX40_NATIVE names a work directory that
// holds manifest.json (a list of subjects: name, lang, root, truth) and the
// frozen native truth files written by
// calibration/oracles/lx-closure/lx40_closure_native.py. For every selected
// file the test computes the library's forward deps closure on one whole-tree
// read (limits large enough that no file is skipped), projects it to the same
// items as the native truth, and writes compare/NAME.json. The test fails only
// when the harness itself cannot answer. Residue classification and the
// verdict belong to calibration/oracles/lx-closure/lx40_classify.py and the reading.

type lx40Subject struct {
	Name  string `json:"name"`
	Lang  string `json:"lang"`
	Root  string `json:"root"`
	Truth string `json:"truth"`
}

type lx40Native struct {
	Items   []string `json:"items"`
	Alt     []string `json:"alt"`
	Context string   `json:"context"`
}

type lx40Truth struct {
	Selected []string              `json:"selected"`
	Files    map[string]lx40Native `json:"files"`
	Gaps     map[string]string     `json:"gaps"`
}

type lx40Arc struct {
	From   string `json:"from"`
	Kind   string `json:"kind"`
	Line   int    `json:"line"`
	Raw    string `json:"raw"`
	Res    string `json:"res"`
	Target string `json:"target"`
}

type lx40Item struct {
	Item string    `json:"item"`
	In   []lx40Arc `json:"in"`
}

type lx40Stopper struct {
	ID    string   `json:"id"`
	Class string   `json:"class"`
	Codes []string `json:"codes"`
}

type lx40File struct {
	Path           string        `json:"path"`
	Dialect        string        `json:"dialect"`
	FileComplete   bool          `json:"file_complete"`
	Measured       bool          `json:"measured"`
	ClosureCompl   bool          `json:"closure_complete"`
	TreeComplete   bool          `json:"tree_complete"`
	OwnCodes       []string      `json:"own_codes"`
	Stoppers       []lx40Stopper `json:"stoppers"`
	Nodes          int           `json:"nodes"`
	HasTruth       bool          `json:"has_truth"`
	Gap            string        `json:"gap,omitempty"`
	LibItems       int           `json:"lib_items"`
	LibOnly        []lx40Item    `json:"lib_only"`
	NativeOnly     []string      `json:"native_only"`
	NativeAlt      []string      `json:"native_alt,omitempty"`
	NativeItemsLen int           `json:"native_items"`
}

func lx40Project(lang string, seed string, reach depgraph.Reach) map[string]bool {
	items := map[string]bool{}
	seedDir := path.Dir(seed)
	for _, n := range reach.Nodes {
		item := lx40Item0(lang, n.ID, seedDir)
		if item != "" && item != "file:"+seed {
			items[item] = true
		}
	}
	return items
}

// lx40Item0 projects a node ID to a comparison item, or "" for an external node.
func lx40Item0(lang, id, seedDir string) string {
	switch {
	case strings.HasPrefix(id, "d:"):
		if lang != "go" {
			return ""
		}
		d := strings.TrimSuffix(strings.TrimPrefix(id, "d:"), "/")
		if d == seedDir {
			return ""
		}
		return "dir:" + d
	case strings.HasPrefix(id, "f:"):
		p := strings.TrimPrefix(id, "f:")
		if lang == "go" && strings.HasSuffix(p, ".go") {
			if path.Dir(p) == seedDir {
				return ""
			}
			return "dir:" + path.Dir(p)
		}
		return "file:" + p
	}
	return ""
}

func TestClosureNativeAgreement(t *testing.T) {
	work := os.Getenv("FATHOM_LX40_NATIVE")
	if work == "" {
		t.Skip("FATHOM_LX40_NATIVE not set")
	}
	var subjects []lx40Subject
	raw, err := os.ReadFile(filepath.Join(work, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &subjects); err != nil {
		t.Fatal(err)
	}
	only := os.Getenv("FATHOM_LX40_ONLY")
	if err := os.MkdirAll(filepath.Join(work, "compare"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, s := range subjects {
		if only != "" && only != s.Name {
			continue
		}
		t.Run(s.Name, func(t *testing.T) { lx40Subject1(t, work, s) })
	}
}

func lx40Subject1(t *testing.T, work string, s lx40Subject) {
	var truth lx40Truth
	raw, err := os.ReadFile(s.Truth)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &truth); err != nil {
		t.Fatal(err)
	}
	repo, err := os.OpenRoot(s.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	limits := linkLimits{entries: 1 << 24, files: 1 << 24, bytes: 1 << 40, fileBytes: lang.DefaultMaxFileBytes}
	gk := compose.Kinds{Deps: true}
	if v := os.Getenv("FATHOM_LX40_DEPS_KINDS"); v != "" {
		// Post-hoc M5 (F19-R4): follow only these deps edge kinds, for example import,embed.
		if gk.DepsKinds, err = parseDepsKinds(v); err != nil {
			t.Fatal(err)
		}
	}
	tree, err := readGraphTree(context.Background(), repo, gk, limits, 0, reader)
	if err != nil {
		t.Fatal(err)
	}
	skipped := map[string]string{}
	for _, sk := range tree.Skipped {
		if sk.Reason != "not-regular" && sk.Reason != "vcs-metadata" {
			skipped[sk.Path] = sk.Reason
		}
	}
	for _, p := range truth.Selected {
		if why, bad := skipped[p]; bad {
			t.Fatalf("harness skipped selected file %s: %s", p, why)
		}
	}
	b := compose.BuildGraph(tree, gk, lang.CapabilityMatrix{})
	byPath := map[string]deps.FileDeps{}
	for _, fd := range tree.Deps {
		byPath[fd.Path] = fd
	}
	// raw specifier by (from node, target node, line, kind)
	rawOf := map[string]string{}
	resOf := map[string]string{}
	for _, fd := range tree.Deps {
		for _, e := range fd.Edges {
			var to string
			switch e.Resolution {
			case deps.ResolvedFile:
				to = "f:" + e.To
			case deps.ResolvedDirectory:
				to = "d:" + path.Clean(e.To) + "/"
			case deps.ResolvedExternal:
				to = "x:" + e.To
			default:
				continue
			}
			k := "f:" + fd.Path + "\x00" + to + "\x00" + strconv.Itoa(e.Line) + "\x00" + string(e.Kind)
			rawOf[k] = e.Raw
			resOf[k] = string(e.Resolution)
		}
	}
	out := make([]lx40File, 0, len(truth.Selected))
	for _, p := range truth.Selected {
		fd, ok := byPath[p]
		if !ok {
			t.Fatalf("selected file %s was not read", p)
		}
		reach, err := depgraph.Closure(b.Digraph(), []string{"f:" + p}, depgraph.WalkOptions{Kinds: []string{"deps"}})
		if err != nil {
			t.Fatal(err)
		}
		f := lx40File{Path: p, Dialect: fd.Dialect, FileComplete: fd.Complete, Measured: fd.Measured, ClosureCompl: reach.Complete, TreeComplete: b.TreeComplete(reach.Stoppers), Nodes: len(reach.Nodes), Stoppers: []lx40Stopper{}, OwnCodes: []string{}}
		for _, u := range fd.Unknowns {
			f.OwnCodes = append(f.OwnCodes, string(u.Code))
		}
		for _, st := range reach.Stoppers {
			codes := []string{}
			for _, c := range st.Stops {
				codes = append(codes, c.Code)
			}
			slices.Sort(codes)
			f.Stoppers = append(f.Stoppers, lx40Stopper{ID: st.ID, Class: b.StoppersOut([]depgraph.Stopper{st})[0].Class, Codes: slices.Compact(codes)})
		}
		lib := lx40Project(s.Lang, p, reach)
		f.LibItems = len(lib)
		if gap, bad := truth.Gaps[p]; bad {
			f.Gap = gap
		}
		nat, has := truth.Files[p]
		f.HasTruth = has
		if has {
			native := map[string]bool{}
			for _, it := range nat.Items {
				native[it] = true
			}
			f.NativeItemsLen = len(native)
			f.NativeAlt = nat.Alt
			f.LibOnly = []lx40Item{}
			incoming := map[string][]lx40Arc{}
			for _, a := range reach.Arcs {
				it := lx40Item0(s.Lang, a.To, path.Dir(p))
				if it == "" || it == lx40Item0(s.Lang, a.From, path.Dir(p)) {
					continue
				}
				k := a.From + "\x00" + a.To + "\x00" + strconv.Itoa(a.Line) + "\x00" + b.ArcsOut([]depgraph.Arc{a})[0].Detail
				incoming[it] = append(incoming[it], lx40Arc{From: a.From, Kind: b.ArcsOut([]depgraph.Arc{a})[0].Detail, Line: a.Line, Raw: rawOf[k], Res: resOf[k], Target: a.To})
			}
			for _, it := range sortedKeys(lib) {
				if native[it] {
					continue
				}
				entry := lx40Item{Item: it, In: incoming[it]}
				if entry.In == nil {
					entry.In = []lx40Arc{}
				}
				f.LibOnly = append(f.LibOnly, entry)
			}
			f.NativeOnly = []string{}
			for _, it := range nat.Items {
				if !lib[it] {
					f.NativeOnly = append(f.NativeOnly, it)
				}
			}
			slices.Sort(f.NativeOnly)
		}
		out = append(out, f)
	}
	data, err := json.Marshal(map[string]any{"subject": s.Name, "lang": s.Lang, "deps_kinds": gk.FollowedDepsKinds(), "files": out, "unselected_skips": len(skipped)})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "compare", s.Name+".json"), append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	// Per-file unknowns of every file read, for the F19-R5 tallies. Raw is an
	// import specifier or empty, never file text; the reading prints labels only.
	type lx40Unk struct {
		Code string   `json:"code"`
		Line int      `json:"line"`
		Raw  string   `json:"raw"`
		By   []string `json:"by"`
	}
	type lx40Unknowns struct {
		Path     string    `json:"path"`
		Dialect  string    `json:"dialect"`
		Measured bool      `json:"measured"`
		Unknowns []lx40Unk `json:"unknowns"`
	}
	all := make([]lx40Unknowns, 0, len(tree.Deps))
	for _, fd := range tree.Deps {
		rec := lx40Unknowns{Path: fd.Path, Dialect: fd.Dialect, Measured: fd.Measured, Unknowns: []lx40Unk{}}
		for _, u := range fd.Unknowns {
			by := []string{}
			for _, d := range u.DecidableBy {
				by = append(by, string(d))
			}
			rec.Unknowns = append(rec.Unknowns, lx40Unk{Code: string(u.Code), Line: u.Line, Raw: u.Raw, By: by})
		}
		all = append(all, rec)
	}
	slices.SortFunc(all, func(a, b lx40Unknowns) int { return strings.Compare(a.Path, b.Path) })
	data, err = json.Marshal(map[string]any{"subject": s.Name, "files": all})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(work, "unknowns"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "unknowns", s.Name+".json"), append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

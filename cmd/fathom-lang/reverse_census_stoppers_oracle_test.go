package main

import (
	"cmp"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The LP2-60b collector. Opt-in: FATHOM_LP260B_REPOS holds <repo>.git bare
// repositories with the NEW and OLD commits of the pool pairs that change a
// Python, JavaScript or TypeScript file, FATHOM_LP260B_PAIRS lists those pairs
// (repo, url, OLD, NEW) and FATHOM_LP260B_OUT receives one JSON file per pair.
// A pair whose file exists is not read again. Each seed gets the reverse closure
// that `stoppers -reverse` walks, and its may stops are grouped into classes.

// lp260bSite is one blocking place: a stop line, or line 0 for a whole data file.
type lp260bSite struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Raw  string `json:"raw,omitempty"`
}

type lp260bClass struct {
	Seeds int          `json:"seeds"` // seed verdicts the class blocks
	Sites []lp260bSite `json:"sites"`
}

type lp260bResult struct {
	Complete bool                    `json:"complete"`
	Seeds    int                     `json:"seeds"`
	Classes  map[string]*lp260bClass `json:"classes"`
}

// lp260bClassOf names the class of one stop. Data files and files with no
// dependency reader are classed by kind, every other stop by dialect and code.
func lp260bClassOf(p, group, dialect, code string) string {
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(p), "."))
	switch ext {
	case "yml":
		ext = "yaml"
	case "markdown":
		ext = "md"
	}
	switch {
	case group == lx43bCode && ext != "json" && ext != "yaml" && ext != "md":
		return dialect + ":" + code
	case group == lx43bCode || group == lx43bNonCode:
		return "file/" + cmp.Or(ext, "no-extension")
	}
	return group + ":" + code
}

func lp260bClasses(t *testing.T, tree compose.Tree, readers map[string]bool, seeds []string) lp260bResult {
	t.Helper()
	dialects := lx43bDialects(tree)
	raws := map[string]string{}
	for _, fd := range tree.Deps {
		for _, u := range fd.Unknowns {
			key := fd.Path + "\x00" + strconv.Itoa(u.Line) + "\x00" + string(u.Code)
			if u.Raw != "" && (raws[key] == "" || u.Raw < raws[key]) {
				raws[key] = u.Raw
			}
		}
	}
	b := compose.BuildGraph(tree, lx43bKindsA, lang.CapabilityMatrix{})
	out := lp260bResult{Complete: true, Seeds: len(seeds), Classes: map[string]*lp260bClass{}}
	seen := map[string]map[lp260bSite]bool{}
	for _, seed := range seeds {
		r, err := depgraph.Closure(b.Digraph(), []string{seed}, depgraph.WalkOptions{Reverse: true})
		if err != nil {
			t.Fatal(err)
		}
		if b.TreeComplete(r.Stoppers) {
			continue
		}
		out.Complete = false
		blocked := map[string]bool{}
		for _, s := range b.StoppersOut(r.Stoppers) {
			if s.Class != "may" {
				continue
			}
			p, group, dialect := s.ID, lx43bOther, ""
			if rest, ok := strings.CutPrefix(s.ID, "f:"); ok {
				p = rest
				d, read := dialects[p]
				switch {
				case !read:
					group = lx43bUnread
				case readers[d]:
					group, dialect = lx43bCode, d
				default:
					group, dialect = lx43bNonCode, d
				}
			} else if rest, ok := strings.CutPrefix(s.ID, "d:"); ok {
				p, group = rest, lx43bDirectory
			}
			stops := slices.DeleteFunc(slices.Clone(s.Stops), func(st compose.StopOut) bool { return !st.Inward || st.Code == "outside-tree" })
			if len(stops) == 0 {
				stops = []compose.StopOut{{Code: "tree-refused"}}
			}
			for _, st := range stops {
				name := lp260bClassOf(p, group, dialect, st.Code)
				site := lp260bSite{Path: p, Line: st.Line, Raw: raws[p+"\x00"+strconv.Itoa(st.Line)+"\x00"+st.Code]}
				if strings.HasPrefix(name, "file/") {
					site = lp260bSite{Path: p}
				}
				if out.Classes[name] == nil {
					out.Classes[name], seen[name] = &lp260bClass{Sites: []lp260bSite{}}, map[lp260bSite]bool{}
				}
				blocked[name] = true
				if !seen[name][site] {
					seen[name][site] = true
					out.Classes[name].Sites = append(out.Classes[name].Sites, site)
				}
			}
		}
		for name := range blocked {
			out.Classes[name].Seeds++
		}
	}
	for _, c := range out.Classes {
		slices.SortFunc(c.Sites, func(x, y lp260bSite) int {
			return cmp.Or(cmp.Compare(x.Path, y.Path), cmp.Compare(x.Line, y.Line), cmp.Compare(x.Raw, y.Raw))
		})
	}
	return out
}

type lp260bRecord struct {
	Repo      string                   `json:"repo"`
	Child     string                   `json:"child"`
	Languages map[string]lp260bRecLang `json:"languages"`
}

type lp260bRecLang struct {
	Status string `json:"status"`
	Unread int    `json:"unread_seeds"`
	lp260bResult
}

func TestReverseCensusStoppersCollect(t *testing.T) {
	repos, pairs, out := os.Getenv("FATHOM_LP260B_REPOS"), os.Getenv("FATHOM_LP260B_PAIRS"), os.Getenv("FATHOM_LP260B_OUT")
	if repos == "" || pairs == "" || out == "" {
		t.Skip("FATHOM_LP260B_REPOS, FATHOM_LP260B_PAIRS and FATHOM_LP260B_OUT not set")
	}
	raw, err := os.ReadFile(pairs)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		cols := strings.Split(line, "\t")
		if len(cols) != 4 {
			t.Fatalf("pair row %q", line)
		}
		p := deltaPair{repo: cols[0], parent: cols[2], child: cols[3]}
		file := filepath.Join(out, p.repo+"-"+p.child[:12]+".json")
		if _, err := os.Stat(file); err == nil {
			continue
		}
		rec := lp260bCollect(t, filepath.Join(repos, p.repo+".git"), p)
		data, err := json.Marshal(rec)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file+".part", append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(file+".part", file); err != nil {
			t.Fatal(err)
		}
		t.Log(p.repo, p.child[:12])
	}
}

// lp260bCollect classifies one pair the way the LX-43b census does.
func lp260bCollect(t *testing.T, repo string, p deltaPair) lp260bRecord {
	t.Helper()
	rows := lx43bRows(gitDiff(t, repo, p, "--no-renames"))
	root := filepath.Join(t.TempDir(), "new")
	materialize(t, repo, p.child, root)
	defer os.RemoveAll(root)
	r, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	tree, readers, treeErr := lx43bReadTree(t, r, "")
	dialects := lx43bDialects(tree)
	rec := lp260bRecord{Repo: p.repo, Child: p.child, Languages: map[string]lp260bRecLang{}}
	for _, l := range []string{"javascript", "python", "typescript"} {
		touched, unread := false, 0
		for _, row := range rows {
			if lx43bRoute(row, dialects) != l {
				continue
			}
			touched = true
			if _, ok := dialects[row.from]; !ok && row.status != "D" && treeErr == nil {
				unread++
			}
		}
		if !touched {
			continue
		}
		seeds := lx43bSeeds(rows, dialects, l)
		x := lp260bRecLang{Status: lx43bEligible, Unread: unread}
		switch {
		case treeErr != nil:
			x.Status = lx43bTreeReadFail
		case len(seeds) == 0 && unread > 0:
			x.Status = lx43bSeedUnread
		case len(seeds) == 0:
			x.Status = lx43bRemovedOnly
		default:
			x.lp260bResult = lp260bClasses(t, tree, readers, seeds)
		}
		rec.Languages[l] = x
	}
	return rec
}

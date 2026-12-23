package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// cmdCellNext is `indexbench cell-next` (docs/design/language-bringup.md
// §5 and §6): the open cells of one band, profile and state. A cell is one
// fact for one dialect. The bands and profiles come from
// docs/plans/language-bringup.bands.json, the states from
// pkg/lang/capabilities.json. Proven, ceiling and not-applicable cells are
// never listed.
func cmdCellNext(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("cell-next", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "repository root")
	band := fs.String("band", "", "band id: A to F")
	profile := fs.String("profile", "", "profile: structure, relate, review or full")
	state := fs.String("state", "", "open cell state to list: partial or unmeasured")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *band == "" || *profile == "" || *state == "" || fs.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: indexbench cell-next -band <A-F> -profile <structure|relate|review|full> -state <partial|unmeasured> [-root <dir>]")
		return 2
	}
	bands, err := LoadBands(filepath.Join(*root, "docs", "plans", "language-bringup.bands.json"))
	if err != nil {
		fmt.Fprintln(stderr, "cell-next:", err)
		return 1
	}
	matrix, err := LoadCapabilityMatrix(filepath.Join(*root, "pkg", "lang", "capabilities.json"))
	if err != nil {
		fmt.Fprintln(stderr, "cell-next:", err)
		return 1
	}
	cells, unknown, err := ListOpenCells(matrix, bands, *band, *profile, *state)
	if err != nil {
		fmt.Fprintln(stderr, "cell-next:", err)
		return 1
	}
	for _, u := range unknown {
		fact := u.Fact
		if fact == "" {
			fact = "*"
		}
		fmt.Fprintf(stdout, "unknown\t%s\t%s\t%s\t%s\n", u.Band, u.Dialect, fact, u.Reason)
	}
	for _, c := range cells {
		ex := "none"
		if len(c.Exemplars) > 0 {
			ex = strings.Join(c.Exemplars, ",")
		}
		fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", c.Class, c.Band, c.Dialect, c.Fact, c.State, c.StartRung, ex)
	}
	return 0
}

// BandsFile is docs/plans/language-bringup.bands.json.
type BandsFile struct {
	Bands         []BandDef    `json:"bands"`
	Profiles      []ProfileDef `json:"profiles"`
	Classes       []ClassDef   `json:"classes"`
	ResolverFacts []string     `json:"resolver_facts"`
}

// BandDef is one band and the dialects it groups.
type BandDef struct {
	ID       string   `json:"id"`
	Dialects []string `json:"dialects"`
}

// ProfileDef is one profile and the facts it requires.
type ProfileDef struct {
	Name  string   `json:"name"`
	Facts []string `json:"facts"`
	// Untracked names requirements the matrix has no fact for.
	Untracked []string `json:"untracked"`
}

// ClassDef is one cell class and the model rung it starts on.
type ClassDef struct {
	Name      string `json:"name"`
	StartRung string `json:"start_rung"`
}

// CapabilityMatrix is the part of pkg/lang/capabilities.json that cell-next reads.
type CapabilityMatrix struct {
	Facts    []string                    `json:"facts"`
	Dialects map[string][]CellCapability `json:"dialects"`
}

// CellCapability is one fact's state for one dialect.
type CellCapability struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Reason string `json:"reason"`
}

// UnknownCell is a cell cell-next cannot state, with the reason. An empty Fact
// means every fact of the profile, when the dialect has no matrix row. A
// Dialect of * means every dialect, when the matrix does not track the fact.
type UnknownCell struct {
	Band    string
	Dialect string
	Fact    string
	Reason  string
}

// OpenCell is one listed cell with its class, start rung and the dialects
// whose same fact is proven.
type OpenCell struct {
	Class     string
	Band      string
	Dialect   string
	Fact      string
	State     string
	StartRung string
	Exemplars []string
}

// LoadBands reads the bands and profiles data file.
func LoadBands(path string) (BandsFile, error) {
	var b BandsFile
	raw, err := os.ReadFile(path)
	if err != nil {
		return b, err
	}
	if err = json.Unmarshal(raw, &b); err != nil {
		return b, fmt.Errorf("%s: %w", path, err)
	}
	return b, nil
}

// LoadCapabilityMatrix reads the fact states of every dialect.
func LoadCapabilityMatrix(path string) (CapabilityMatrix, error) {
	var m CapabilityMatrix
	raw, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
	if err = json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}

// ListOpenCells lists the cells of one band whose state is the requested open
// state (partial or unmeasured) for the facts of one profile. A band dialect
// with no matrix row, or a row without a profile fact, is unknown with its
// reason, and its other cells are still listed. It fails on a dialect in no
// band, in two bands, or on a bad band, profile or state. Classes: a resolver
// fact is resolver; otherwise a fact another dialect proved is replay;
// otherwise reader. Cells are sorted by class, then dialect, then fact.
func ListOpenCells(m CapabilityMatrix, b BandsFile, band, profile, state string) ([]OpenCell, []UnknownCell, error) {
	if state != "partial" && state != "unmeasured" {
		return nil, nil, fmt.Errorf("state %q is not an open state (partial or unmeasured)", state)
	}
	bandOf := map[string]string{}
	var sel *BandDef
	for i := range b.Bands {
		for _, d := range b.Bands[i].Dialects {
			if prev, dup := bandOf[d]; dup {
				return nil, nil, fmt.Errorf("dialect %s is in bands %s and %s", d, prev, b.Bands[i].ID)
			}
			bandOf[d] = b.Bands[i].ID
		}
		if b.Bands[i].ID == band {
			sel = &b.Bands[i]
		}
	}
	dialects := make([]string, 0, len(m.Dialects))
	for d := range m.Dialects {
		dialects = append(dialects, d)
	}
	sort.Strings(dialects)
	for _, d := range dialects {
		if _, ok := bandOf[d]; !ok {
			return nil, nil, fmt.Errorf("dialect %s is in no band", d)
		}
	}
	if sel == nil {
		return nil, nil, fmt.Errorf("unknown band %q", band)
	}
	var prof *ProfileDef
	for i := range b.Profiles {
		if b.Profiles[i].Name == profile {
			prof = &b.Profiles[i]
		}
	}
	if prof == nil {
		return nil, nil, fmt.Errorf("unknown profile %q", profile)
	}
	rungs := map[string]string{}
	for _, c := range b.Classes {
		rungs[c.Name] = c.StartRung
	}
	for _, cl := range []string{"replay", "reader", "resolver"} {
		if rungs[cl] == "" {
			return nil, nil, fmt.Errorf("class %q has no start rung", cl)
		}
	}
	for _, f := range prof.Facts {
		if !slices.Contains(m.Facts, f) {
			return nil, nil, fmt.Errorf("profile %s names unknown fact %s", profile, f)
		}
	}
	states := map[string]map[string]string{}
	for _, d := range dialects {
		states[d] = map[string]string{}
		for _, c := range m.Dialects[d] {
			states[d][c.Name] = c.State
		}
	}
	var out []OpenCell
	var unknown []UnknownCell
	for _, f := range sortedCopy(prof.Untracked) {
		unknown = append(unknown, UnknownCell{Band: band, Dialect: "*", Fact: f, Reason: "the matrix does not track this fact"})
	}
	for _, d := range sortedCopy(sel.Dialects) {
		st, ok := states[d]
		if !ok {
			unknown = append(unknown, UnknownCell{Band: band, Dialect: d, Reason: "no capability row in the matrix"})
			continue
		}
		for _, f := range prof.Facts {
			s, ok := st[f]
			if !ok {
				unknown = append(unknown, UnknownCell{Band: band, Dialect: d, Fact: f, Reason: "the matrix row has no state for this fact"})
				continue
			}
			if s != state {
				continue
			}
			var ex []string
			for _, e := range dialects {
				if e != d && states[e][f] == "proven" {
					ex = append(ex, e)
				}
			}
			class := "reader"
			switch {
			case slices.Contains(b.ResolverFacts, f):
				class = "resolver"
			case len(ex) > 0:
				class = "replay"
			}
			out = append(out, OpenCell{Class: class, Band: band, Dialect: d, Fact: f, State: s, StartRung: rungs[class], Exemplars: ex})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, c := out[i], out[j]
		if a.Class != c.Class {
			return a.Class < c.Class
		}
		if a.Dialect != c.Dialect {
			return a.Dialect < c.Dialect
		}
		return a.Fact < c.Fact
	})
	return out, unknown, nil
}

func sortedCopy(in []string) []string {
	out := slices.Clone(in)
	sort.Strings(out)
	return out
}

package compose

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// The answers of ComputeNeeded about its set.
const (
	NeededComplete = "complete"
	NeededUnproven = "unproven"
)

// stopExtends marks a configuration file whose extends chain was not followed
// to its end.
const stopExtends = "config-extends-unread"

// Needed is the tree files one TypeScript or JavaScript file needs.
// Provisional.
type Needed struct {
	Target string `json:"target"`
	// Set is complete when no stopper is reached, else unproven.
	Set      string       `json:"set"`
	Files    []NeededFile `json:"files"`
	Stoppers []StopperOut `json:"stoppers"`
}

// NeededFile is one kept file, why it is kept and one shortest chain from the
// target to it. Provisional.
type NeededFile struct {
	Path string `json:"path"`
	// Reason is import, embed or configuration.
	Reason string   `json:"reason"`
	Chain  []ArcOut `json:"chain"`
}

// NeededKinds is the graph ComputeNeeded walks: the import and embed arcs.
// Provisional.
func NeededKinds() Kinds { return Kinds{Deps: true, DepsKinds: []string{"embed", "import"}} }

func tsjsFile(p string) bool {
	switch path.Ext(p) {
	case ".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs":
		return true
	}
	return false
}

// ComputeNeeded lists the files target needs: what the import and embed arcs of
// b reach, and the package.json, tsconfig.json and jsconfig.json files the
// reader read for them, with their extends chain. The configuration files are
// inputs that need no reader, so their own stops do not count. b must be built
// from tree with NeededKinds, and repo is the tree's root. Provisional.
func ComputeNeeded(repo fs.FS, tree Tree, b *Graph, target string) (Needed, error) {
	if !fs.ValidPath(target) || !tsjsFile(target) || !slices.Contains(tree.Inventory, target) {
		return Needed{}, InputError{fmt.Errorf("%q is not a TypeScript or JavaScript file of the tree", target)}
	}
	seed := b.fileRef(target)
	reach, err := depgraph.Closure(b.g, []string{seed}, depgraph.WalkOptions{})
	if err != nil {
		return Needed{}, err
	}
	reasons := map[string]string{}
	var order []string // nodes in breadth-first order
	next := map[string][]depgraph.Arc{}
	for _, a := range reach.Arcs {
		next[a.From] = append(next[a.From], a) // sorted by (From, To, Kind, Line)
	}
	chains := map[string][]ArcOut{seed: {}}
	for queue := []string{seed}; len(queue) > 0; queue = queue[1:] {
		order = append(order, queue[0])
		for _, a := range next[queue[0]] {
			if _, ok := chains[a.To]; ok {
				continue
			}
			chains[a.To] = append(slices.Clone(chains[a.From]), b.ArcsOut([]depgraph.Arc{a})...)
			if b.info[a.To].Kind == "file" {
				reasons[a.To] = b.details[a]
			}
			queue = append(queue, a.To)
		}
	}
	configs, unread := b.neededConfigs(repo, tree, order, chains)
	for id, chain := range configs {
		if _, imported := reasons[id]; !imported && id != seed {
			reasons[id], chains[id] = "configuration", chain
		}
	}
	stoppers := slices.DeleteFunc(reach.Stoppers, func(s depgraph.Stopper) bool {
		_, config := configs[s.ID]
		return config
	})
	res := Needed{Target: target, Set: NeededComplete, Files: []NeededFile{}, Stoppers: b.StoppersOut(stoppers)}
	for _, id := range unread {
		res.Stoppers = append(res.Stoppers, StopperOut{ID: id, Class: classMay, Stops: []StopOut{{Code: stopExtends, Inward: true,
			Reason: "the extends chain of this configuration file was not followed to its end"}}})
	}
	slices.SortStableFunc(res.Stoppers, func(x, y StopperOut) int { return cmp.Compare(x.ID, y.ID) })
	if len(res.Stoppers) > 0 {
		res.Set = NeededUnproven
	}
	for id, reason := range reasons {
		res.Files = append(res.Files, NeededFile{Path: b.info[id].Path, Reason: reason, Chain: chains[id]})
	}
	slices.SortFunc(res.Files, func(x, y NeededFile) int { return cmp.Compare(x.Path, y.Path) })
	return res, nil
}

// neededConfigs returns the chain of each configuration file the reached files
// were read with, and the sorted configuration files whose extends chain is not
// wholly known. A shorter chain wins, then the earlier reader.
func (b *Graph) neededConfigs(repo fs.FS, tree Tree, order []string, chains map[string][]ArcOut) (map[string][]ArcOut, []string) {
	byPath := make(map[string]deps.FileDeps, len(tree.Deps))
	for _, fd := range tree.Deps {
		byPath[fd.Path] = fd
	}
	configs := map[string][]ArcOut{}
	var queue []string
	keep := func(from, p, detail string, line int) {
		id := b.fileRef(p)
		chain := append(slices.Clone(chains[from]), ArcOut{From: from, To: id, Kind: "deps", Detail: detail, Line: line})
		old, ok := configs[id]
		if !ok {
			queue = append(queue, id)
		}
		if !ok || len(chain) < len(old) {
			configs[id] = chain
			if _, reached := chains[id]; !reached {
				chains[id] = chain
			}
		}
	}
	for _, from := range order {
		for _, e := range byPath[b.info[from].Path].Edges {
			if e.Kind != deps.KindConfigRef || e.Resolution != deps.ResolvedFile {
				continue
			}
			switch path.Base(e.To) {
			case "package.json", "tsconfig.json", "jsconfig.json":
				keep(from, e.To, string(deps.KindConfigRef), e.Line)
			}
		}
	}
	var unread []string
	for ; len(queue) > 0; queue = queue[1:] {
		id := queue[0]
		p := b.info[id].Path
		if path.Base(p) == "package.json" {
			continue
		}
		bases, ok := configExtends(repo, p)
		for _, base := range bases {
			name := path.Join(path.Dir(p), base)
			if !strings.HasPrefix(base, "./") && !strings.HasPrefix(base, "../") {
				ok = false // a package or absolute name: not resolved here
				continue
			}
			if !slices.Contains(tree.Inventory, name) {
				name += ".json"
			}
			if !slices.Contains(tree.Inventory, name) {
				ok = false
				continue
			}
			keep(id, name, "extends", 0)
		}
		if !ok {
			unread = append(unread, id)
		}
	}
	slices.Sort(unread)
	return configs, unread
}

// configExtends reads the extends value of a configuration file. It is false
// when the file or the value was not read.
func configExtends(repo fs.FS, p string) ([]string, bool) {
	f, err := repo.Open(p)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxManifestBytes+1))
	if err != nil || len(data) > maxManifestBytes {
		return nil, false
	}
	var cfg struct {
		Extends json.RawMessage `json:"extends"`
	}
	if json.Unmarshal(plainJSON(data), &cfg) != nil {
		return nil, false
	}
	if len(cfg.Extends) == 0 {
		return nil, true
	}
	var one string
	var many []string
	switch {
	case json.Unmarshal(cfg.Extends, &one) == nil && one != "":
		return []string{one}, true
	case json.Unmarshal(cfg.Extends, &many) == nil:
		return many, true
	}
	return nil, false
}

// jsonExtra matches a string, a comment or a trailing comma of JSON with
// comments. Strings are matched so that their content is left alone.
var (
	jsonComment = regexp.MustCompile(`"(?:\\.|[^"\\])*"|//[^\n]*|(?s:/\*.*?\*/)`)
	jsonComma   = regexp.MustCompile(`"(?:\\.|[^"\\])*"|,\s*[}\]]`)
)

func plainJSON(data []byte) []byte {
	data = jsonComment.ReplaceAllFunc(bytes.TrimPrefix(data, []byte("\ufeff")), func(m []byte) []byte {
		if m[0] == '"' {
			return m
		}
		return []byte(" ")
	})
	return jsonComma.ReplaceAllFunc(data, func(m []byte) []byte {
		if m[0] == '"' {
			return m
		}
		return m[1:]
	})
}

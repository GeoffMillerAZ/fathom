package compose

import (
	"cmp"
	"io/fs"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const composeDialect = "docker-compose"

// orderProven is the closed table of the dialects whose order names are proven,
// each with the path of its reading. It claims needs, depends_on and Taskfile
// deps only, and only
// for closure: the capability matrix and the other verbs do not change.
var orderProven = map[string]string{
	"github-actions": "docs/bench/readings/library-platform/lp2-170-order-names.md",
	composeDialect:   "docs/bench/readings/library-platform/lp2-170-order-names.md",
	taskfileDialect:  "docs/bench/readings/library-platform/lp2-179-taskfile-order.md",
}

// orderStopApplies reports whether a stop on the node of stopping can hide an
// order edge into a seed of seedFile. needs never crosses a workflow file, and
// depends_on and deps cross only a joined file (see composeJoined and
// taskfileJoined). A YAML file nothing read may be such a file.
func orderStopApplies(seedDialect, seedFile string, stopping NodeOut, code string) bool {
	if stopping.Path == seedFile {
		return true
	}
	if seedDialect != composeDialect && seedDialect != taskfileDialect || code != depgraph.StopNotRead {
		return false
	}
	ext := path.Ext(stopping.Path)
	return stopping.Kind == "directory" || ext == ".yml" || ext == ".yaml"
}

// OrderClosure is depgraph.Closure of the graph. When the graph holds order
// edges alone and every seed is in a file of a proven dialect, the capability
// stops of those dialects are dropped, a stop counts only where
// orderStopApplies, and what the readers could not see in a seed's file or a
// joined file is a stopper. Provisional.
func (b *Graph) OrderClosure(seeds []string, o depgraph.WalkOptions) (depgraph.Reach, error) {
	k := b.kinds
	if b.roots != nil || !k.Order || k.Deps || k.Links || k.BuildContext || k.ImageName {
		return depgraph.Closure(b.g, seeds, o)
	}
	files := map[string]view.FileResult{}
	for _, fr := range b.results {
		files[fr.Path] = fr
	}
	for _, id := range seeds {
		if _, ok := orderProven[files[b.Node(id, 0).Path].Result.Dialect]; !ok {
			return depgraph.Closure(b.g, seeds, o)
		}
	}
	gaps := map[string]depgraph.Stop{}
	gap := func(file, code, reason string) {
		id := b.fileRef(file)
		gaps[id] = depgraph.Stop{Code: code}
		b.reasons[stopKey(id, code, 0)] = reason
	}
	for _, id := range seeds {
		p := b.Node(id, 0).Path
		if _, ok := b.nodes[id]; !ok {
			gap(p, "order-unresolved", "undeclared-symbol")
		}
		for _, joined := range append(b.composeJoined(p, files), b.taskfileJoined(p, files)...) {
			gap(joined, "order-unresolved", "joined-file")
		}
		if unreadOrder(files[p]) {
			gap(p, "read-limit", "incomplete-read")
		}
		if reason := b.taskfiles[p].unread; reason != "" {
			gap(p, "order-unresolved", reason)
		}
		b.taskfileOrderStops(files[p])
		b.composeUnread(files[p])
	}
	b.finish()
	g := depgraph.Digraph{Arcs: b.g.Arcs, Nodes: make([]depgraph.Node, len(b.g.Nodes))}
	for i, n := range b.g.Nodes {
		at := b.Node(n.ID, 0)
		var kept []depgraph.Stop
		for _, s := range n.Stops {
			if s.Code == "capability-unmeasured" || s.Code == "capability-partial" {
				continue
			}
			if slices.ContainsFunc(seeds, func(id string) bool {
				p := b.Node(id, 0).Path
				return orderStopApplies(files[p].Result.Dialect, p, at, s.Code)
			}) {
				kept = append(kept, s)
			}
		}
		g.Nodes[i] = depgraph.Node{ID: n.ID, Stops: kept}
	}
	reach, err := depgraph.Closure(g, seeds, o)
	if err != nil {
		return depgraph.Reach{}, err
	}
	for id, stop := range gaps {
		i, found := slices.BinarySearchFunc(reach.Stoppers, id, func(s depgraph.Stopper, id string) int { return cmp.Compare(s.ID, id) })
		if !found {
			reach.Stoppers = slices.Insert(reach.Stoppers, i, depgraph.Stopper{ID: id})
		}
		reach.Stoppers[i].Stops = append(reach.Stoppers[i].Stops, stop)
	}
	reach.Complete = len(reach.Stoppers) == 0
	return reach, nil
}

// unreadOrder says a file may declare symbols or order names no reader saw.
func unreadOrder(fr view.FileResult) bool {
	r := fr.Result
	if r.Incomplete || r.SyntaxErrorCount > 0 {
		return true
	}
	if s := r.Structure; s != nil {
		if s.Unfinished || s.Count > len(s.Errors) {
			return true
		}
		for _, e := range s.Errors {
			if e.Kind == "error" {
				return true
			}
		}
	}
	// A merge at the file's own symbol may add whole services.
	for _, u := range r.Unresolved {
		if u.Edge == "compose.merge" && strings.HasSuffix(u.From, "."+path.Base(fr.Path)) {
			return true
		}
	}
	return false
}

// composeService is the service name of a Compose symbol key, which the reader
// prefixes with the file's stem.
func composeService(file, key string) string {
	return strings.TrimPrefix(key, composePrefix(file))
}

func composePrefix(file string) string {
	return strings.TrimSuffix(path.Base(file), path.Ext(file)) + "."
}

// composeUnread stops the services of a seed's file whose depends_on list is
// not the whole of what they need: a shape or a merge the reader did not
// follow, or a name Compose adds from another key.
func (b *Graph) composeUnread(fr view.FileResult) {
	if fr.Result.Dialect != composeDialect {
		return
	}
	for _, u := range fr.Result.Unresolved {
		if u.Edge == "compose.depends_on" || u.Edge == "compose.merge" {
			for _, id := range b.symbolNodes(fr.Path, u.From, u.Line) {
				b.stop(id, "order-unresolved", u.Line, u.Reason)
			}
		}
	}
	for _, d := range b.implied[fr.Path] {
		if !slices.ContainsFunc(fr.Result.References, func(r lang.Reference) bool {
			return r.Edge == "depends_on" && r.From == composePrefix(fr.Path)+d.from && r.To == d.to
		}) {
			for _, id := range b.symbolNodes(fr.Path, composePrefix(fr.Path)+d.from, d.line) {
				b.stop(id, "order-unresolved", d.line, "implied-dependency")
			}
		}
	}
}

// composeJoined lists the files joined to a Compose file: by include, by
// extends of another file, by an override file beside it, or by a file beside
// it that redefines one of its services or names one in depends_on. A join with a computed or unread
// target may be with any file.
func (b *Graph) composeJoined(seed string, files map[string]view.FileResult) []string {
	if files[seed].Result.Dialect != composeDialect {
		return nil
	}
	services := map[string]bool{}
	for _, s := range files[seed].Result.Symbols {
		services[composeService(seed, s.Key)] = true
	}
	joins := map[string][]string{}
	join := func(x, y string) {
		joins[x], joins[y] = append(joins[x], y), append(joins[y], x)
	}
	for p, fr := range files {
		if fr.Result.Dialect != composeDialect {
			continue
		}
		// target takes a tree path, or "" where the reader has none.
		target := func(t string) {
			if !b.files[t] {
				join(seed, p)
				return
			}
			join(p, t)
		}
		if fr.Result.Incomplete && p != seed {
			target("")
		}
		// A file beside the seed's that redefines one of its services is an
		// overlay: a -f flag merges the two, whatever its name.
		if p != seed && path.Dir(p) == path.Dir(seed) && slices.ContainsFunc(fr.Result.Symbols, func(s lang.Symbol) bool {
			return services[composeService(p, s.Key)]
		}) {
			join(seed, p)
		}
		for _, r := range fr.Result.References {
			switch {
			case r.Edge == "includes":
				target(r.To)
			case r.Edge == "depends_on" && r.ToKey == "" && p != seed && path.Dir(p) == path.Dir(seed) &&
				(services[r.To] || strings.Contains(r.To, "$")):
				join(seed, p)
			}
		}
		for _, u := range fr.Result.Unresolved {
			if u.Edge == "includes" {
				target("")
			}
		}
		written := map[string]string{}
		for _, f := range fr.Result.Facts {
			switch f.Key {
			case "compose.extends.file":
				written[f.Entity] = f.Value
			case "compose.extends.file_class":
				written[f.Entity] += ""
			}
		}
		for _, w := range written {
			// The fact is the written operand, not a tree path.
			if w == "" || strings.ContainsAny(w, "$:") || path.IsAbs(w) {
				target("")
			} else {
				target(path.Join(path.Dir(p), w))
			}
		}
		if composeOverrideName(p) {
			for other, o := range files {
				if other != p && o.Result.Dialect == composeDialect && path.Dir(other) == path.Dir(p) {
					join(p, other)
				}
			}
		}
	}
	seen := map[string]bool{seed: true}
	queue := []string{seed}
	var out []string
	for i := 0; i < len(queue); i++ {
		for _, next := range joins[queue[i]] {
			if !seen[next] {
				seen[next] = true
				queue, out = append(queue, next), append(out, next)
			}
		}
	}
	// A computed target of the seed's own file joins it with itself.
	if slices.Contains(joins[seed], seed) {
		out = append(out, seed)
	}
	slices.Sort(out)
	return out
}

func composeOverrideName(p string) bool {
	switch path.Base(p) {
	case "compose.override.yml", "compose.override.yaml", "docker-compose.override.yml", "docker-compose.override.yaml":
		return true
	}
	return false
}

// impliedDep is a service that Compose makes another one depend on without a
// depends_on entry.
type impliedDep struct {
	from, to string
	line     int
}

// readImplied finds, in each Compose file, the names links, volumes_from and
// the service: modes add. The language reader emits no reference for them.
func readImplied(fsys fs.FS, results []view.FileResult) map[string][]impliedDep {
	out := map[string][]impliedDep{}
	for _, fr := range results {
		if fr.Result.Dialect != composeDialect {
			continue
		}
		src, err := fs.ReadFile(fsys, fr.Path)
		var doc struct {
			Services map[string]map[string]yaml.Node `yaml:"services"`
		}
		// A file that does not decode is one the reader marks incomplete.
		if err != nil || yaml.Unmarshal(src, &doc) != nil {
			continue
		}
		for from, service := range doc.Services {
			for _, key := range []string{"links", "volumes_from", "network_mode", "ipc", "pid"} {
				n, ok := service[key]
				if !ok {
					continue
				}
				items := []*yaml.Node{&n}
				if n.Kind == yaml.SequenceNode {
					items = n.Content
				}
				for _, item := range items {
					value := item.Value
					switch key {
					case "links":
					case "volumes_from":
						if strings.HasPrefix(value, "container:") {
							continue
						}
					default:
						named, ok := strings.CutPrefix(value, "service:")
						if !ok {
							continue
						}
						value = named
					}
					to, _, _ := strings.Cut(value, ":")
					out[fr.Path] = append(out[fr.Path], impliedDep{from, to, item.Line})
				}
			}
		}
		slices.SortFunc(out[fr.Path], func(x, y impliedDep) int {
			return cmp.Or(cmp.Compare(x.line, y.line), cmp.Compare(x.from, y.from), cmp.Compare(x.to, y.to))
		})
	}
	return out
}

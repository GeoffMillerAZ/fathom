package compose

import (
	"maps"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
)

// FileFanIn counts the other tree files with an arc into one file. Rank is
// dense, 1 for the highest count, and 0 for a file nothing reaches.
type FileFanIn struct {
	Path        string
	FanIn, Rank int
}

// FanInReport holds one entry per tree file in path order. Unknown names the
// stop codes that may hide an arc. While it is not empty each count is a lower
// bound and the ranks are partial. Provisional.
type FanInReport struct {
	Files   []FileFanIn
	Unknown []string
}

// FanIn ranks the files of b. A file reaches another by an arc from itself or
// one of its symbols into the other file, one of its symbols, or a directory
// node that has an arc to it.
func FanIn(b *Graph) FanInReport {
	members := map[string][]string{} // directory node to the files it has arcs to
	for a := range b.arcs {
		if from, to := b.info[a.From], b.info[a.To]; from.Kind == "directory" && to.Kind == "file" {
			members[a.From] = append(members[a.From], to.Path)
		}
	}
	sources := map[string]map[string]bool{}
	for a := range b.arcs {
		from, to := b.info[a.From], b.info[a.To]
		if from.Kind != "file" && from.Kind != "symbol" {
			continue
		}
		targets := members[a.To]
		if to.Kind == "file" || to.Kind == "symbol" {
			targets = []string{to.Path}
		}
		for _, target := range targets {
			if target == from.Path {
				continue
			}
			if sources[target] == nil {
				sources[target] = map[string]bool{}
			}
			sources[target][from.Path] = true
		}
	}
	var counts []int
	for _, s := range sources {
		counts = append(counts, len(s))
	}
	slices.Sort(counts)
	counts = slices.Compact(counts)
	out := FanInReport{}
	for _, p := range slices.Sorted(maps.Keys(b.files)) {
		f := FileFanIn{Path: p, FanIn: len(sources[p])}
		if f.FanIn > 0 {
			i, _ := slices.BinarySearch(counts, f.FanIn)
			f.Rank = len(counts) - i
		}
		out.Files = append(out.Files, f)
	}
	unknown := map[string]bool{}
	for id, stops := range b.nodes {
		if b.stopperClass(depgraph.Stopper{ID: id, Stops: stops}) != classMay {
			continue
		}
		for _, s := range stops {
			if stopClassMay(s.Code) {
				unknown[s.Code] = true
			}
		}
		if b.treeRefused[id] {
			unknown["unmeasured-reader"] = true
		}
	}
	out.Unknown = slices.Sorted(maps.Keys(unknown))
	return out
}

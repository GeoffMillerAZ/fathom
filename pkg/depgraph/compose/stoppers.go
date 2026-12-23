package compose

import (
	"cmp"
	"maps"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
)

// RankedStopper is one file, directory or external node that blocks verdicts.
// A file stands for itself and its symbols, since one read answers for all of
// them. Provisional.
type RankedStopper struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Path string `json:"path"`
	// Codes are the ground codes: the distinct codes of its counted stops, sorted.
	Codes []string `json:"codes"`
	// Blocks counts the verdicts it is a stopper of.
	Blocks int `json:"blocks"`
	// Unblocks counts the verdicts it alone blocks. Clearing its stops
	// completes exactly these when the read adds no arc and no stop.
	Unblocks int `json:"unblocks"`
}

// StopperRank is the stoppers of a target set. Stoppers are sorted by Unblocks
// then Blocks, both descending, then ID. Provisional.
type StopperRank struct {
	Verdicts         int             `json:"verdicts"`
	CompleteVerdicts int             `json:"complete_verdicts"`
	Stoppers         []RankedStopper `json:"stoppers"`
}

// RankStoppers walks one closure per distinct target node id and counts how
// many of those verdicts each stopper blocks. A verdict is complete when its
// closure is (depgraph.Closure). Provisional.
func RankStoppers(b *Graph, targets []string, o depgraph.WalkOptions) (StopperRank, error) {
	targets = slices.Compact(slices.Sorted(slices.Values(targets)))
	rank := StopperRank{Verdicts: len(targets), Stoppers: []RankedStopper{}}
	rows := map[string]*RankedStopper{}
	for _, target := range targets {
		reach, err := depgraph.Closure(b.g, []string{target}, o)
		if err != nil {
			return StopperRank{}, err
		}
		if reach.Complete {
			rank.CompleteVerdicts++
			continue
		}
		blocking := map[string]bool{}
		for _, s := range reach.Stoppers {
			at := b.readUnit(s.ID)
			row := rows[at.ID]
			if row == nil {
				row = &at
				rows[at.ID] = row
			}
			blocking[at.ID] = true
			for _, stop := range s.Stops {
				if !slices.Contains(row.Codes, stop.Code) {
					row.Codes = append(row.Codes, stop.Code)
				}
			}
		}
		for id := range blocking {
			rows[id].Blocks++
			if len(blocking) == 1 {
				rows[id].Unblocks++
			}
		}
	}
	for row := range maps.Values(rows) {
		slices.Sort(row.Codes)
		rank.Stoppers = append(rank.Stoppers, *row)
	}
	slices.SortFunc(rank.Stoppers, func(x, y RankedStopper) int {
		return cmp.Or(cmp.Compare(y.Unblocks, x.Unblocks), cmp.Compare(y.Blocks, x.Blocks), cmp.Compare(x.ID, y.ID))
	})
	return rank, nil
}

// readUnit is the row of what one read of a node covers: the file of a symbol,
// or the node itself.
func (b *Graph) readUnit(id string) RankedStopper {
	info := b.info[id]
	if info.Kind == "symbol" {
		id, info.Kind = NodeID{Kind: nodeFile, Path: info.Path}.String(), "file"
		if info.Root != "" {
			id = info.Root + ":" + id
		}
	}
	return RankedStopper{ID: id, Kind: info.Kind, Path: info.Path}
}

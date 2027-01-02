package compose

import (
	"path"
	"slices"
)

const (
	rollupHelmChart        = "helm-chart"
	rollupChartLoadsUnread = "chart-loads-not-read"
)

// rollupCharts is a location view (LX-41). A chart owns regular files up to
// the next Chart.yaml, even files ignored by Helm or used in another graph.
// Loading, linking and rendering are separate claims. Never open the marker.
func rollupCharts(inv rollupInventory) []RollupUnit {
	const marker = "Chart.yaml"
	dirs := map[string][]string{}
	for _, name := range inv.Files {
		if path.Base(name) == marker {
			dirs[path.Dir(name)] = []string{name}
		}
	}
	if len(dirs) == 0 {
		return nil
	}
	// A skipped marker blocks assignment to an ancestor. A truncated walk may
	// have missed closer markers even in directories it has already visited.
	truncated := false
	for _, s := range inv.Skipped {
		if s.Reason == "entry-limit" {
			truncated = true
		}
		if path.Base(s.Path) == marker {
			dirs[path.Dir(s.Path)] = nil
		}
	}
	if !truncated {
		for _, name := range inv.Files {
			if path.Base(name) == marker {
				continue
			}
			for dir := path.Dir(name); ; dir = path.Dir(dir) {
				if files, ok := dirs[dir]; ok {
					if files != nil {
						dirs[dir] = append(files, name)
					}
					break
				}
				if dir == "." {
					break
				}
			}
		}
	}
	var units []RollupUnit
	for dir, files := range dirs {
		if files == nil {
			continue
		}
		slices.Sort(files)
		causes := []RollupCause{{Code: rollupChartLoadsUnread}}
		if truncated {
			causes = append(causes, RollupCause{Code: "entry-limit", Path: "."})
		}
		units = append(units, RollupUnit{ID: rollupHelmChart + ":" + dir, Kind: rollupHelmChart, Key: dir, Dir: dir, Members: files, Incomplete: causes})
	}
	return units
}

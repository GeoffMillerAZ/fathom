package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

func summarize(all []outcome, pending int) string {
	var b strings.Builder
	say := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	slices.SortFunc(all, func(x, y outcome) int {
		return cmp.Or(cmp.Compare(x.Project, y.Project), cmp.Compare(x.Commit, y.Commit), cmp.Compare(x.Path, y.Path))
	})
	say("pending cases: %d", pending)
	for _, format := range []string{"protobuf", "openapi"} {
		sum := map[string]int{}
		categories := map[string]map[string]int{}
		type commit struct {
			changes, rows int
			left          bool
		}
		commits := map[string]*commit{}
		reasons := map[string]int{}
		for _, p := range projects {
			if p.Format != format {
				continue
			}
			for _, o := range all {
				if o.Project != p.Name {
					continue
				}
				c := commits[p.Name+" "+o.Commit]
				if c == nil {
					c = &commit{}
					commits[p.Name+" "+o.Commit] = c
				}
				if o.LeftOut != "" {
					c.left = true
					sum["left out: "+o.LeftOut]++
					continue
				}
				c.changes += o.Changes
				c.rows += o.Rows
				sum["files"]++
				sum["native"] += o.Changes
				sum["found"] += o.Found
				sum["unknown"] += o.Unknown
				sum["missed"] += o.Missed
				sum["rows"] += o.Rows
				sum["wrong rows"] += len(o.Wrong)
				for k, n := range o.Native {
					if categories[k] == nil {
						categories[k] = map[string]int{}
					}
					categories[k][p.Name] += n
				}
				for k, n := range o.Reasons {
					reasons[k] += n
				}
			}
		}
		for _, c := range commits {
			if !c.left && c.changes == 0 {
				sum["equal commits"]++
				if c.rows > 0 {
					sum["equal commits with rows"]++
				}
			}
		}
		say("\n## %s", format)
		say("commits: %d", len(commits))
		for _, k := range sorted(sum) {
			say("%s: %d", k, sum[k])
		}
		say("unknown share: %.3f", float64(sum["unknown"])/float64(max(sum["native"], 1)))
		for _, k := range sorted(categories) {
			total, parts := 0, []string{}
			for _, p := range sorted(categories[k]) {
				total += categories[k][p]
				parts = append(parts, fmt.Sprintf("%s %d", p, categories[k][p]))
			}
			say("%s: %d (%s)", k, total, strings.Join(parts, ", "))
		}
		for _, k := range sorted(reasons) {
			say("unknown rows %s: %d", k, reasons[k])
		}
	}
	say("\n## Cases")
	for _, o := range all {
		at := o.Project + " " + o.Commit[:12] + " " + o.Path
		if o.LeftOut != "" {
			say("leftout | %s | %s", at, o.LeftOut)
		}
		for _, w := range o.Wrong {
			say("wrong | %s | %s", at, w)
		}
		for _, w := range o.Absent {
			say("absent | %s | %s", at, w)
		}
		if o.LeftOut == "" && o.Changes == 0 && o.Rows > 0 {
			say("equalrows | %s | %d", at, o.Rows)
		}
	}
	return b.String()
}

func sorted[V any](m map[string]V) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

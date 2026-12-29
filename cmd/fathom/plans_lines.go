package main

// plans_lines.go — `fathom plans lines [--json]` (SV-2, ADR-060 decision 2,
// vision 41 §4.1): one repository's local branches, linked worktrees and
// stashes, each classed landed, at risk, idle or active, with its age. For a
// landed line it prints the command that would remove it. The claims-rows and
// touches-rows classes were removed when SV-M1 read CUT (ADR-060 amendment
// 2026-10-01). It runs no git write, deletes nothing and rewrites no history
// (I63, P15): every git read goes through gitro, and the removal command is
// text for the operator.

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/internal/gitro"
	"github.com/geoffmilleraz/fathom/internal/kit/cli/collectionview"
	"github.com/geoffmilleraz/fathom/internal/kit/collection"
	"github.com/geoffmilleraz/fathom/internal/worklines"
)

// linesGitRunner runs the verb's git reads; a test swaps in a runner that
// refuses any write.
var linesGitRunner worklines.Runner = gitro.Output

func cmdPlansLines(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("plans lines", stderr)
	root := fs.String("root", "", "a working tree of the repository (default: the current directory)")
	integration := fs.String("integration", "main", "the integration branch lines are measured against")
	idleDays := fs.Int("idle-days", 14, "days without a commit before a line with no other fact reads idle")
	jsonOut := fs.Bool("json", false, "emit the full repository report (use --output json for a filtered list)")
	view := collectionview.Bind(fs, plansLinesCollection.Schema())
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if *jsonOut {
		// The report includes totals for every line. Never silently drop a selection.
		selection := fs.NArg() != 0
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "root", "integration", "idle-days", "json":
			default:
				selection = true
			}
		})
		if selection {
			fmt.Fprintln(stderr, "error: --json gives the full report. For list flags or a record ID use --output json instead.")
			return 1
		}
	}
	dir := *root
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		dir = wd
	}
	rep, err := worklines.ClassifyLines(context.Background(), worklines.Options{
		Root:        dir,
		Integration: *integration,
		Run:         linesGitRunner,
		IdleAfter:   time.Duration(*idleDays) * 24 * time.Hour,
	})
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
		return 0
	}
	format := fs.Lookup("output").Value.String()
	if format == "table" {
		printPlansLinesHeading(stdout, rep)
	}
	list := collectionview.List[worklines.Line]{
		Collection: plansLinesCollection,
		Load:       func(context.Context) ([]worklines.Line, error) { return rep.Lines, nil },
	}
	code := list.RunFlags(context.Background(), view, fs.Args(), stdout, stderr)
	if code == 0 && format == "table" {
		fmt.Fprintln(stdout, "fathom ran no git write; a removal command is for you to run (I63)")
	}
	return code
}

var plansLinesCollection = collection.MustNew(collection.Config[worklines.Line]{
	Name: "lines", One: "line", Many: "lines",
	ID:    func(l worklines.Line) string { return l.Kind + ":" + l.Name },
	Title: func(l worklines.Line) string { return lineName(l) },
	Fields: []collection.Field[worklines.Line]{
		collection.Category("class", "Class", func(l worklines.Line) string { return string(l.Class) },
			collection.Choice{Value: string(worklines.Landed), Tone: collection.TonePositive},
			collection.Choice{Value: string(worklines.AtRisk), Tone: collection.ToneDanger},
			collection.Choice{Value: string(worklines.Idle), Tone: collection.ToneMuted},
			collection.Choice{Value: string(worklines.Active), Tone: collection.ToneInfo}),
		collection.Category("kind", "Kind", func(l worklines.Line) string { return l.Kind },
			collection.Choice{Value: worklines.KindBranch},
			collection.Choice{Value: worklines.KindWorktree},
			collection.Choice{Value: worklines.KindStash}),
		collection.Number("age", "Age", func(l worklines.Line) (float64, bool) { return float64(l.AgeDays), true }).WithUnit("d"),
		collection.Text("note", "Note", lineNote),
		collection.Code("removal", "Command you could run", func(l worklines.Line) string { return l.Removal }),
	},
	Views:   []collection.View{collection.ViewTable, collection.ViewBoard, collection.ViewMatrix},
	Default: collection.Query{View: collection.ViewTable, Sort: []collection.Sort{}},
})

func lineName(l worklines.Line) string {
	if l.Kind == worklines.KindBranch {
		return l.Name
	}
	return l.Kind + " " + l.Name
}

func lineNote(l worklines.Line) string {
	var note []string
	if l.Landed != "" {
		note = append(note, l.Landed+"; would remove: "+l.Removal)
	}
	note = append(note, l.AtRisk...)
	if l.Kind == worklines.KindBranch && l.Worktree != "" {
		note = append(note, "worktree "+l.Worktree)
	}
	return strings.Join(note, "; ")
}

func printPlansLinesHeading(w io.Writer, rep worklines.Report) {
	tip := rep.IntegrationTip
	if len(tip) > 12 {
		tip = tip[:12]
	}
	fmt.Fprintf(w, "fathom plans lines — %s (integration %s at %s)\n", rep.Root, rep.Integration, tip)
	if len(rep.Lines) == 0 {
		fmt.Fprintln(w, "no lines besides the integration branch")
	}
	var parts []string
	for _, c := range worklines.Classes {
		if n := rep.Counts[c]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", c, n))
		}
	}
	if len(parts) > 0 {
		fmt.Fprintf(w, "lines: %s\n", strings.Join(parts, ", "))
	}
}

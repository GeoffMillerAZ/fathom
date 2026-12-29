package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const packDefaultBudget = 32 << 10

type packSpanRow struct {
	SchemaVersion int    `json:"schema_version"`
	Row           string `json:"row"`
	change.PackSpan
}

type packGapRow struct {
	SchemaVersion int    `json:"schema_version"`
	Row           string `json:"row"`
	change.PackGap
}

type packSummaryRow struct {
	SchemaVersion int    `json:"schema_version"`
	Row           string `json:"row"`
	Budget        int    `json:"budget"`
	Used          int    `json:"used"`
	FilesRead     int    `json:"files_read"`
	Spans         int    `json:"spans"`
	Omitted       int    `json:"omitted"`
	Unread        int    `json:"unread"`
	Stops         int    `json:"stops"`
	Unheld        int    `json:"unheld"`
	Brief         bool   `json:"brief,omitempty"`
}

type packOmittedCountRow struct {
	SchemaVersion int    `json:"schema_version"`
	Row           string `json:"row"`
	Step          string `json:"step"`
	Count         int    `json:"count"`
}

type packGapCountRow struct {
	SchemaVersion int    `json:"schema_version"`
	Row           string `json:"row"`
	briefSkip
}

type packFrameRow struct {
	SchemaVersion int    `json:"schema_version"`
	Row           string `json:"row"`
	change.TraceFrame
}

type packTraceRow struct {
	SchemaVersion int    `json:"schema_version"`
	Row           string `json:"row"`
	Read          int    `json:"read"`
	Frames        int    `json:"frames"`
	External      int    `json:"external"`
	Ambiguous     int    `json:"ambiguous"`
	Stale         int    `json:"stale"`
}

// packAnchors collects repeated -at flags.
type packAnchors []change.PackAnchor

func (a *packAnchors) String() string { return "" }

func (a *packAnchors) Set(arg string) error {
	q, err := parseAtQuery(arg)
	if err != nil {
		return err
	}
	*a = append(*a, change.PackAnchor{Path: path.Clean(q.path), Line: q.start, EndLine: q.end})
	return nil
}

func cmdPack(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("pack", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	root := flags.String("root", ".", "directory to read")
	budget := flags.Int("budget", packDefaultBudget, "the most bytes of source the spans may hold")
	diff := flags.String("diff", "", "unified diff whose new side is the tree, in place of -at")
	trace := flags.String("trace", "", "Go panic, Python traceback or Node stack of the tree, in place of -at")
	brief := flags.Bool("brief", false, "count the omitted spans by step and the gaps by reason (provisional)")
	var anchors packAnchors
	flags.Var(&anchors, "at", "PATH:LINE or PATH:LINE-END the change is at; may repeat")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if flags.NArg() != 0 || btoi(*diff != "")+btoi(*trace != "")+btoi(len(anchors) != 0) != 1 {
		return usageError{errors.New("pack takes -at PATH:LINE[-END] flags, -diff FILE or -trace FILE, and no other argument")}
	}
	if *budget < 1 {
		return usageError{errors.New("-budget must be 1 or more")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	var dropped []change.PackGap
	if *diff != "" {
		data, err := readRegular(*diff, change.PackDiffMaxBytes)
		if err != nil {
			return fmt.Errorf("pack: the -diff file is unreadable: %w", err)
		}
		if anchors, dropped, err = change.DiffAnchors(repo.FS(), data); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	var traced *change.TraceResult
	if *trace != "" {
		data, err := readRegular(*trace, change.PackTraceMaxBytes)
		if err != nil {
			return errors.New("pack: the -trace file is unreadable")
		}
		result, err := change.ReadTraceAnchors(ctx, repo.FS(), data)
		if err != nil {
			return timeLimitError(ctx, err)
		}
		traced, anchors, dropped = &result, result.Anchors, result.Gaps
	}
	plan, err := change.PlanPack(ctx, repo, anchors, *budget, lang.TreeBounds{
		Entries: treeLimits(ctx).entries, Files: treeLimits(ctx).files,
		Bytes: treeLimits(ctx).bytes, Deadline: treeLimits(ctx).timeout(),
	})
	if err != nil {
		return timeLimitError(ctx, err)
	}
	plan.Unheld = append(plan.Unheld, dropped...)
	slices.SortFunc(plan.Unheld, func(a, b change.PackGap) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Reason, b.Reason))
	})
	plan.Unheld = slices.Compact(plan.Unheld)
	writer := json.NewEncoder(out)
	if traced != nil {
		for _, f := range traced.Frames {
			if err := writer.Encode(packFrameRow{schemaVersion, "frame", f}); err != nil {
				return err
			}
		}
	}
	if err := writePackLists(writer, plan, *brief); err != nil {
		return err
	}
	if traced != nil {
		if err := writer.Encode(packTraceRow{schemaVersion, "trace", traced.Read, len(traced.Frames), traced.External, traced.Ambiguous, traced.Stale}); err != nil {
			return err
		}
	}
	if err := writer.Encode(packSummaryRow{
		SchemaVersion: schemaVersion, Row: "summary", Budget: plan.Budget, Used: plan.Used,
		FilesRead: plan.FilesRead, Spans: len(plan.Spans), Omitted: len(plan.Omitted),
		Unread: len(plan.Unread), Stops: len(plan.Stops), Unheld: len(plan.Unheld),
		Brief: *brief,
	}); err != nil {
		return err
	}
	for _, g := range plan.Unread {
		if g.Reason == string(view.SkipUnmeasuredDialect) {
			continue
		}
		if err := treeReadExit(ctx, []linkSkip{{Path: g.Path, Reason: g.Reason}}, "pack tree read incomplete; see unread rows"); err != nil {
			return err
		}
	}
	return nil
}

// writePackLists writes the span and omitted rows, then the gap rows. brief
// lists only the first omitted referrers, counts the omitted spans by step and
// writes each gap list as one count per reason.
func writePackLists(writer *json.Encoder, plan change.PackPlanResult, brief bool) error {
	omitted, steps := plan.Omitted, map[string]int{}
	if brief {
		omitted = nil
		for _, s := range plan.Omitted {
			steps[s.Step]++
			if s.Step == change.PackReferrerStep && len(omitted) < briefReferrers {
				omitted = append(omitted, s)
			}
		}
	}
	for _, list := range []struct {
		row   string
		spans []change.PackSpan
	}{{"span", plan.Spans}, {"omitted", omitted}} {
		for _, s := range list.spans {
			if err := writer.Encode(packSpanRow{schemaVersion, list.row, s}); err != nil {
				return err
			}
		}
	}
	for _, step := range slices.Sorted(maps.Keys(steps)) {
		if err := writer.Encode(packOmittedCountRow{schemaVersion, "omitted_counts", step, steps[step]}); err != nil {
			return err
		}
	}
	for _, list := range []struct {
		row  string
		gaps []change.PackGap
	}{{"unread", plan.Unread}, {"stop", plan.Stops}, {"unheld", plan.Unheld}} {
		if brief {
			skipped := make([]linkSkip, len(list.gaps))
			for i, g := range list.gaps {
				skipped[i] = linkSkip{Path: g.Path, Reason: g.Reason}
			}
			for _, count := range briefTreeSkips(treeSkipDisplay(skipped)) {
				if err := writer.Encode(packGapCountRow{schemaVersion, list.row + "_counts", count}); err != nil {
					return err
				}
			}
			continue
		}
		for _, g := range list.gaps {
			if err := writer.Encode(packGapRow{schemaVersion, list.row, g}); err != nil {
				return err
			}
		}
	}
	return nil
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

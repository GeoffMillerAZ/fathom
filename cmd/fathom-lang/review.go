package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/repofacts"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// reviewReport is the review output: the envelope version and the document.
type reviewReport struct {
	SchemaVersion int `json:"schema_version"`
	view.ReviewDoc
	Hazards    change.Hazards `json:"hazards"`
	Graph      *change.Graph  `json:"graph,omitempty"`
	Provenance *provenance    `json:"provenance,omitempty"`
}

var errReviewIncomplete = errors.New("review incomplete; see header.refused, header.limits_hit, header.canceled, header.skipped and files.residuals")

// cmdLangReview composes the review of two directory trees, or with -git two
// revisions of one repository, from the treedelta, delta, inventory, resource
// and fileclass views. It reads no network and no store, and runs no tool. File reads run in the
// supervised child links and inventory use, with the same memory ceiling,
// tree deadline and tree limits.
func cmdLangReview(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("review", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	oldLabel := flags.String("old-label", "old", "label of OLD in the header")
	newLabel := flags.String("new-label", "new", "label of NEW in the header")
	child := flags.Bool("supervised-child", false, "read bounded source bytes from the parent (internal)")
	maxMemory := flags.String("max-memory", defaultMaxMemory, "memory ceiling of the reader process")
	sarif := flags.Bool("sarif", false, "print SARIF 2.1.0 instead of JSON (provisional)")
	base := flags.String("base", "", "tree a unified diff applies to, with -diff, in place of OLD and NEW (provisional)")
	diff := flags.String("diff", "", "unified diff file applied to -base in memory; nothing is written (provisional)")
	graph := flags.Bool("graph", false, "also compare the dependency graphs of OLD and NEW (provisional)")
	catalogPath := flags.String("catalog", "", "CloudFormation catalog (catalog import -region) for replacement forecasts in hazards (provisional)")
	gitDir := flags.String("git", "", "repository holding OLD and NEW as revisions (provisional)")
	brief := flags.Bool("brief", false, "print the answer without the bulk (provisional)")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	memory, err := parseSize(*maxMemory)
	if err != nil {
		return usageError{err}
	}
	if *child {
		return serveReviewChild(ctx, memory, in, unredacted(out))
	}
	patched := *base != "" || *diff != ""
	switch {
	case *brief && *sarif:
		return usageError{errors.New("review -brief prints JSON, without -sarif")}
	case *gitDir != "" && (patched || *graph):
		return usageError{errors.New("review -git takes OLD and NEW revisions, without -base, -diff or -graph")}
	case *graph && (patched || *sarif):
		return usageError{errors.New("review -graph takes OLD and NEW and prints JSON, without -sarif, -base or -diff")}
	case patched && (*base == "" || *diff == "" || flags.NArg() != 0):
		return usageError{errors.New("review -base DIR -diff FILE takes both flags and no OLD or NEW")}
	case !patched && flags.NArg() != 2:
		return usageError{errors.New("review takes OLD and NEW")}
	}
	var catalog *iac.Catalog
	if *catalogPath != "" {
		if *sarif {
			return usageError{errors.New("review -catalog prints JSON, without -sarif")}
		}
		if catalog, err = iac.OpenCatalog(*catalogPath); err != nil {
			return err
		}
	}
	oldPath, newPath := flags.Arg(0), flags.Arg(1)
	var patch []byte
	if patched {
		oldPath = *base
		if patch, err = readPatchFile(*diff); err != nil {
			return err
		}
	}
	ctx, stop := supervisedInterrupt(ctx)
	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	oldSource, newSource := reviewSource{dir: oldPath}, reviewSource{dir: newPath}
	var refusal *view.PatchRefusal
	switch {
	case patched:
		newSource = patchSource(oldPath, patch)
		refusal = newSource.refusal
	case *gitDir != "":
		oldSource, newSource = gitSource(*gitDir, oldPath), gitSource(*gitDir, newPath)
	}
	defer newSource.close()
	reading := beginProvenance(ctx, provenanceSource{name: "old", dir: oldSource.dir, fsys: oldSource.fsys, unknown: oldSource.unknown()},
		provenanceSource{name: "new", dir: newSource.dir, fsys: newSource.fsys, unknown: newSource.unknown()})
	in2, testContext, err := reviewFrom(ctx, oldSource, newSource, *oldLabel, *newLabel, memory)
	var doc view.ReviewDoc
	var graphed *change.Graph
	switch {
	case err != nil:
	case *graph:
		var joined change.Doc
		joined, err = reviewGraph(ctx, oldPath, newPath, in2)
		doc, graphed = joined.ReviewDoc, joined.Graph
	default:
		doc = view.Review(in2)
	}
	if err == nil {
		view.AddReviewPythonTests(ctx, &doc, in2, testContext)
		view.AddReviewScriptTests(ctx, &doc, in2, testContext)
		view.AddReviewJavaTests(ctx, &doc, in2)
	}
	var semver []change.SurfaceChange
	if err == nil && !*sarif {
		semver, err = reviewSemver(ctx, oldSource, newSource, in2)
	}
	var header *provenance
	if err == nil {
		header, err = reading.finish(ctx, flags)
	}
	// stop cancels ctx, so read whether the run was interrupted first.
	interrupted := errors.Is(ctx.Err(), context.Canceled)
	stop()
	if err != nil {
		return err
	}
	doc.Header.Canceled = doc.Header.Canceled || interrupted
	if *sarif {
		err = writeVerbSARIF(out, "review", header, reviewSARIF(doc, change.ReadHazards(in2, catalog)))
	} else {
		hazards := change.ReadHazards(in2, catalog)
		hazards.Semver = semver
		report := reviewReport{SchemaVersion: view.ReviewSchemaVersion, ReviewDoc: doc,
			Hazards: hazards, Graph: graphed, Provenance: header}
		if *brief {
			err = writeBriefReview(out, report)
		} else {
			err = writeDocument(out, "review", report)
		}
	}
	if err != nil {
		return err
	}
	if refusal != nil {
		// The message carries the file section and diff line.
		return fmt.Errorf("%w: %w", errReviewIncomplete, refusal)
	}
	if graphed != nil && graphed.Unknown != "" {
		return errReviewIncomplete
	}
	if err := reviewExit(doc); err != nil {
		var skipped []linkSkip
		for _, s := range doc.Header.Skipped {
			skipped = append(skipped, linkSkip{Path: s.Path, Reason: s.Reason})
		}
		for _, reason := range doc.Header.LimitsHit {
			skipped = append(skipped, linkSkip{Reason: reason})
		}
		return fmt.Errorf("%w%s", err, stoppedBy(ctx, skipped))
	}
	return nil
}

// reviewSemver reads the semver candidates of the changed Go packages. A
// refused root reads none, as its other sections do.
func reviewSemver(ctx context.Context, oldSource, newSource reviewSource, in view.ReviewInput) ([]change.SurfaceChange, error) {
	none := []change.SurfaceChange{}
	if in.Delta.Old.Refused != "" || in.Delta.New.Refused != "" {
		return none, nil
	}
	oldSide := oldSource.open()
	if oldSide.refused != "" {
		return none, nil
	}
	defer oldSide.close()
	newSide := newSource.open()
	if newSide.refused != "" {
		return none, nil
	}
	defer newSide.close()
	reader, err := lang.New()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return change.ReadSurface(ctx, reader, oldSide.fsys, newSide.fsys, in), nil
}

// reviewGraph joins the review with the diff of the two roots' graphs.
func reviewGraph(ctx context.Context, oldPath, newPath string, in view.ReviewInput) (change.Doc, error) {
	graphs, unknown, err := loadTreeGraphs(ctx, oldPath, newPath, in.Delta)
	if err != nil {
		return change.Doc{}, err
	}
	return change.ReviewTrees(change.Trees{Review: in, Old: graphs[0], New: graphs[1], GraphUnknown: unknown})
}

// reviewExit is the verb's exit: 1 when the delta was incomplete, a limit
// was hit or the run was canceled, as links exits.
func reviewExit(doc view.ReviewDoc) error {
	if !doc.Header.Complete || len(doc.Header.LimitsHit) != 0 || doc.Header.Canceled {
		return errReviewIncomplete
	}
	return nil
}

// reviewChildResult is one file read in the supervised child: the door read
// and the resource read of its bytes, or the reason the child was killed.
type reviewChildResult struct {
	Result    lang.Result           `json:"result"`
	Resources *view.ReviewResources `json:"resources,omitempty"`
	Killed    string                `json:"killed,omitempty"`
	// Check is the check verb's observation of the file, made here by the
	// verb's code: from the reading above, or after the second reading for a
	// second-reading request. SyntaxRead says the reading ran a syntax check
	// (a non-nil SyntaxErrors), which Result's JSON drops for an empty list.
	Check      *checkObservation `json:"check,omitempty"`
	SyntaxRead bool              `json:"syntax_read,omitempty"`
	// SecondFailed and SecondAbandoned answer a second-reading request that
	// failed, or whose reading the child abandoned (it is recycled).
	SecondFailed    bool `json:"second_failed,omitempty"`
	SecondAbandoned bool `json:"second_abandoned,omitempty"`
}

// reviewRequest is one file sent to the child. Alone is set for a second
// reading (E3): the first reading's fields the check verb's verdict reads,
// with SyntaxRead from its reply, so the child does not read the file alone
// again.
type reviewRequest struct {
	Path       string
	Src        []byte
	Alone      *lang.Result `json:",omitempty"`
	SyntaxRead bool         `json:",omitempty"`
}

// reviewAlone is the part of a first reading the check verb's observation and
// second reading read, as the child receives it back: an empty syntax error
// list the JSON dropped is restored when the reading ran a syntax check.
func reviewAlone(r lang.Result, syntaxRead bool) lang.Result {
	alone := lang.Result{Dialect: r.Dialect, Skipped: r.Skipped, Incomplete: r.Incomplete, Notes: r.Notes,
		SyntaxErrors: r.SyntaxErrors, SyntaxErrorCount: r.SyntaxErrorCount, Structure: r.Structure}
	if syntaxRead && alone.SyntaxErrors == nil {
		alone.SyntaxErrors = []lang.SyntaxError{}
	}
	return alone
}

func serveReviewChild(ctx context.Context, memory uint64, in io.Reader, out io.Writer) error {
	return serveChild(ctx, memory, in, out, func(childHeader) (func(context.Context, string) (entry[*reviewChildResult], error), func(), error) {
		reader, err := lang.New()
		if err != nil {
			return nil, nil, err
		}
		checks := checkCapabilities(reader)
		read := func(ctx context.Context, request string) (entry[*reviewChildResult], error) {
			var src reviewRequest
			if err := json.Unmarshal([]byte(request), &src); err != nil || !fs.ValidPath(src.Path) ||
				len(src.Src) > lang.DefaultMaxFileBytes {
				return entry[*reviewChildResult]{}, errors.New("invalid supervised review input")
			}
			if src.Alone != nil {
				// The confirmation must run the parser again.
				return reviewSecondReading(lang.WithResultCache(ctx, nil), reader, checks, src), nil
			}
			if beforeRead != nil {
				beforeRead(src.Path)
			}
			result, err := reader.Extract(ctx, lang.File{Path: src.Path, Src: src.Src})
			if err != nil {
				return entry[*reviewChildResult]{}, err
			}
			observation := observeSyntax(result, checks[result.Dialect])
			out := &reviewChildResult{Result: result, Check: &observation, SyntaxRead: result.SyntaxErrors != nil}
			switch result.Skipped {
			case "":
				out.Resources = reviewResourceRead(ctx, src.Path, src.Src)
			// The resource reader takes files no symbol reader does, such as a
			// .template CloudFormation file, and the replacement forecast reads them.
			case lang.SkipUnclassified:
				if read := reviewResourceRead(ctx, src.Path, src.Src); read != nil && slices.ContainsFunc(read.Resources,
					func(r view.ReviewResource) bool { return r.Tool == iac.ToolCloudFormation }) {
					out.Resources = read
				}
			}
			return entry[*reviewChildResult]{Path: src.Path, Result: out}, nil
		}
		return read, func() { reader.Close() }, nil
	})
}

// reviewSecondReading is the check verb's second reading of one side, in the
// child, from the first reading the parent sends back (N43e-D3, D6). A reading
// that fails is reported as failed; the child carries on.
func reviewSecondReading(ctx context.Context, reader *lang.Reader, checks map[string]lang.FactCapability,
	src reviewRequest) entry[*reviewChildResult] {
	alone := reviewAlone(*src.Alone, src.SyntaxRead)
	observation, recycle, err := checkSecondReading(ctx, reader, "", src.Path, src.Src, alone,
		observeSyntax(alone, checks[alone.Dialect]))
	if err != nil {
		return entry[*reviewChildResult]{Path: src.Path, Result: &reviewChildResult{SecondFailed: true}}
	}
	return entry[*reviewChildResult]{Path: src.Path, Result: &reviewChildResult{Check: &observation, SecondAbandoned: recycle}}
}

// reviewResourceRead maps the static resource read of one file: nil when no
// resource reader takes the file, Err when the read failed.
func reviewResourceRead(ctx context.Context, name string, src []byte) *view.ReviewResources {
	set, err := iac.ReadFile(ctx, name, src, iac.WithValues())
	// A read with values has bounds of its own. Past them the classes and the
	// resources are still read, and every attribute is marked uncompared.
	compared := err == nil
	if !compared {
		set, err = iac.ReadFile(ctx, name, src)
	}
	var none *iac.NoReaderError
	switch {
	case errors.As(err, &none):
		return nil
	case err != nil || set == nil:
		return &view.ReviewResources{Err: "read-failed"}
	}
	mapped := &view.ReviewResources{Complete: set.SyntaxErrors == 0 && len(set.Evidence.Unread) == 0 &&
		len(set.Evidence.Unknowns) == 0, Resources: []view.ReviewResource{}}
	for _, r := range set.Resources {
		attrs := map[string]string{}
		written := make([]view.ReviewWritten, 0, len(r.Attrs)+1)
		add := func(path string, class iac.Class, value any, refs []string, s iac.Span) {
			attrs[path] = string(class)
			written = append(written, view.ReviewWritten{Path: path, Value: value, Refs: refs,
				Withheld:  class == iac.ClassDefaulted && value == nil,
				StartLine: s.StartLine, StartCol: s.StartCol, EndLine: s.EndLine, EndCol: s.EndCol})
		}
		for _, a := range r.Attrs {
			add(a.Path, a.Class, a.Value, a.Refs, a.Span)
		}
		// count and for_each are no attribute of the resource reader.
		if m := r.Multiplicity; m.Kind != iac.MultiSingle {
			add(string(m.Kind), m.Class, nil, m.Refs, m.Span)
		}
		resource := view.ReviewResource{Tool: r.Tool, Mode: r.Mode,
			Type: r.Type, Name: r.Name, Provider: r.Provider, Attrs: attrs}
		if compared {
			resource.Mark(name, src, written)
		} else {
			resource.Marks = map[string]string{}
			for path := range attrs {
				resource.Marks[path] = ""
			}
		}
		mapped.Resources = append(mapped.Resources, resource)
	}
	return mapped
}

// reviewKilledReason names why the child could not finish a file.
func reviewKilledReason(why string) string {
	switch {
	case strings.Contains(why, "memory limit"):
		return "memory-limit"
	case strings.Contains(why, "read deadline"):
		return lang.SkipDeadline
	}
	return "read-killed"
}

func review(ctx context.Context, oldPath, newPath, oldLabel, newLabel string, memory uint64) (view.ReviewDoc, error) {
	in, testContext, err := reviewFrom(ctx, reviewSource{dir: oldPath}, reviewSource{dir: newPath}, oldLabel, newLabel, memory)
	if err != nil {
		return view.ReviewDoc{}, err
	}
	doc := view.Review(in)
	view.AddReviewPythonTests(ctx, &doc, in, testContext)
	view.AddReviewScriptTests(ctx, &doc, in, testContext)
	view.AddReviewJavaTests(ctx, &doc, in)
	return doc, nil
}

// reviewFrom reviews the OLD side against the NEW side.
func reviewFrom(ctx context.Context, oldSource, newSource reviewSource, oldLabel, newLabel string, memory uint64) (view.ReviewInput, []view.TestSource, error) {
	if memory == 0 {
		var err error
		if memory, err = parseSize(defaultMaxMemory); err != nil {
			return view.ReviewInput{}, nil, err
		}
	}
	refused := func(side, reason string) (view.ReviewInput, []view.TestSource, error) {
		return view.ReviewInput{OldLabel: oldLabel, NewLabel: newLabel, Delta: view.RefusedRoot(side, reason)}, nil, nil
	}
	if oldSource.refused != "" {
		return refused("old", oldSource.refused)
	}
	if newSource.refused != "" {
		return refused("new", newSource.refused)
	}
	in := view.ReviewInput{OldLabel: oldLabel, NewLabel: newLabel, Delta: newSource.delta(ctx, oldSource)}
	if in.Delta.Old.Refused != "" || in.Delta.New.Refused != "" {
		return in, nil, nil
	}
	oldTree := oldSource.open()
	if oldTree.refused != "" {
		return refused("old", oldTree.refused)
	}
	defer oldTree.close()
	newTree := newSource.open()
	if newTree.refused != "" {
		return refused("new", newTree.refused)
	}
	defer newTree.close()
	depsReader, err := deps.New()
	if err != nil {
		return view.ReviewInput{}, nil, err
	}
	measured := map[string]bool{}
	for _, d := range depsReader.Dialects() {
		measured[d.ID] = d.Measured
	}
	sup := supervisor[*reviewChildResult]{
		deadline: linksDeadline, memory: memory,
		task: task[*reviewChildResult]{
			childArgs: func(_ string, memory uint64) []string {
				args := []string{"review", "-supervised-child", "-max-memory", strconv.FormatUint(memory, 10)}
				if cache := treeResultCache(ctx); cache != "" {
					args = append(args, "-result-cache", cache)
				}
				return args
			},
			killed: func(path, why string) entry[*reviewChildResult] {
				return entry[*reviewChildResult]{Path: path, Result: &reviewChildResult{Killed: reviewKilledReason(why)}}
			},
			abandoned: func(e entry[*reviewChildResult]) bool {
				return e.Result != nil && (abandoned(fileResult{Result: &e.Result.Result}) || e.Result.SecondAbandoned)
			},
		},
	}
	defer sup.kill()
	oldSide := newReviewTree(ctx, oldTree.root, oldTree.fsys, in.Delta.Old, &sup)
	newSide := newReviewTree(ctx, newTree.root, newTree.fsys, in.Delta.New, &sup)
	for _, e := range in.Delta.Entries {
		oldSide.list(e.Path, e.Old != nil)
		newSide.list(e.Path, e.New != nil)
	}
	for _, m := range in.Delta.Moves {
		oldSide.list(m.From, true)
		newSide.list(m.To, true)
	}
	oldSide.classify()
	newSide.classify()
	for _, e := range in.Delta.Entries {
		f := view.ReviewFile{Path: e.Path}
		if e.Old != nil {
			f.Old = oldSide.read(e.Path, e.Old.Kind)
		}
		if e.New != nil {
			f.New = newSide.read(e.Path, e.New.Kind)
		}
		in.Files = append(in.Files, f)
	}
	for _, m := range in.Delta.Moves {
		in.Moved = append(in.Moved, view.ReviewMoveFile{From: m.From, To: m.To,
			Old: oldSide.read(m.From, m.Identity.Kind), New: newSide.read(m.To, m.Identity.Kind)})
	}
	testContext := reviewTestContext(oldSide, newSide, in.Delta)
	in.Settings = reviewSettings(oldSide, newSide, in.Delta)
	in.DepsErr.Old = readReviewDeps(ctx, depsReader, oldTree.fsys, measured, in.Files, func(f view.ReviewFile) *view.ReviewRead { return f.Old })
	in.DepsErr.New = readReviewDeps(ctx, depsReader, newTree.fsys, measured, in.Files, func(f view.ReviewFile) *view.ReviewRead { return f.New })
	// E3's second readings are optional work: they run after every incumbent
	// read, so a deadline they reach stops E3 alone (N43e-D6) and is reported
	// as that side's E3 failure.
	if reviewBeforeSecond != nil {
		reviewBeforeSecond()
	}
	reviewSecondReadings(&in, oldSide, newSide)
	return in, testContext, nil
}

// reviewTestContext reads what the test section needs beside the reviewed
// files: pytest's configs for a change to Python files, as raw bytes of each
// side, and the new tree's unchanged Python or script test files a removed
// test's body may be in.
func reviewTestContext(oldSide, newSide *reviewTree, delta view.DeltaResult) []view.TestSource {
	python, tests, scripts := false, false, false
	changed := func(name string, old bool) {
		python = python || strings.HasSuffix(name, ".py")
		tests = tests || old && view.PythonTestFile(name)
		scripts = scripts || old && view.ScriptTestFile(name)
	}
	for _, e := range delta.Entries {
		changed(e.Path, e.Old != nil)
	}
	for _, m := range delta.Moves {
		changed(m.From, true)
	}
	if !python && !scripts {
		return nil
	}
	var out []view.TestSource
	for _, e := range delta.Entries {
		if !python || !view.PytestConfigFile(e.Path) {
			continue
		}
		s := view.TestSource{Path: e.Path}
		if e.Old != nil {
			s.Old, s.OldUnread = oldSide.bytes(e.Path)
		}
		if e.New != nil {
			s.New, s.NewUnread = newSide.bytes(e.Path)
		}
		out = append(out, s)
	}
	for _, name := range delta.New.Unchanged {
		if python && view.PytestConfigFile(name) || tests && view.PythonTestFile(name) || scripts && view.ScriptTestFile(name) {
			s := view.TestSource{Path: name}
			s.New, s.NewUnread = newSide.bytes(name)
			out = append(out, s)
		}
	}
	return out
}

// bytes reads one path of the tree in this process, or says why it cannot.
func (t *reviewTree) bytes(name string) ([]byte, string) {
	src, err := t.readSource(name)
	switch {
	case t.ctx.Err() != nil:
		return nil, treeContextReason(t.ctx)
	case errors.Is(err, errLinksByteLimit):
		return nil, "byte-limit"
	case errors.Is(err, errPathFilterSize):
		return nil, lang.SkipOversize
	case err != nil:
		return nil, view.ReviewUnreadable
	}
	return src, ""
}

// reviewSettings reads the changed files that may set values or variables,
// both sides, and the new tree's files that may read them.
func reviewSettings(oldSide, newSide *reviewTree, delta view.DeltaResult) view.ReviewSettings {
	out := view.ReviewSettings{Partial: newSide.partial}
	values := false
	modules := map[string]bool{}
	for _, e := range delta.Entries {
		isValues := view.ReviewValuesFile(e.Path)
		if !isValues && !view.ReviewTerraformFile(e.Path) {
			continue
		}
		f := view.ReviewSettingFile{Path: e.Path}
		var oldUnread, newUnread string
		if e.Old != nil {
			f.Old, oldUnread = oldSide.bytes(e.Path)
		}
		if e.New != nil {
			f.New, newUnread = newSide.bytes(e.Path)
		}
		f.Unread = cmp.Or(newUnread, oldUnread)
		out.Changed = append(out.Changed, f)
		if isValues {
			values = true
		} else {
			modules[path.Dir(e.Path)] = true
		}
	}
	if len(out.Changed) == 0 {
		return out
	}
	names := slices.Clone(newSide.paths)
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		base := path.Base(name)
		chartFile := values && (base == "Chart.yaml" || base == "requirements.yaml" ||
			strings.HasPrefix(name, "templates/") || strings.Contains(name, "/templates/"))
		terraform := view.ReviewTerraformFile(name) && !strings.Contains(base, ".tfvars") && (values || modules[path.Dir(name)])
		if !chartFile && !terraform {
			continue
		}
		src, unread := newSide.bytes(name)
		out.Tree = append(out.Tree, view.FileResult{Path: name, Src: src, Err: unread})
	}
	return out
}

// reviewBeforeSecond is a test seam that runs before E3's second readings.
// It is nil in the command.
var reviewBeforeSecond func()

// reviewSecondReadings runs the check verb's second reading for each side of
// a file the first readings would list in E3, and only for those (N43e-D6).
func reviewSecondReadings(in *view.ReviewInput, oldSide, newSide *reviewTree) {
	files := map[string]view.ReviewFile{}
	for _, f := range in.Files {
		files[f.Path] = f
	}
	for _, e := range view.ReviewSyntax(*in) {
		f := files[e.Path]
		if e.Case == view.ReviewSyntaxChanged {
			oldSide.second(e.Path, f.Old)
		}
		newSide.second(e.Path, f.New)
	}
}

// second replaces a side's check observation with the one its second reading
// gives, or records why that reading did not finish.
func (t *reviewTree) second(name string, read *view.ReviewRead) {
	alone := reviewAlone(read.Result, false)
	request, err := json.Marshal(reviewRequest{Path: name, Src: read.Source, Alone: &alone, SyntaxRead: t.syntaxRead[name]})
	if err != nil {
		read.CheckFailure = view.ReviewSecondReadingFailed
		return
	}
	got, err := t.sup.readInput(t.ctx, string(request), name)
	switch {
	case err != nil && t.ctx.Err() != nil:
		read.CheckFailure = treeContextReason(t.ctx)
	case err != nil || got.Error != "" || got.Result == nil || got.Result.SecondFailed:
		read.CheckFailure = view.ReviewSecondReadingFailed
	case got.Result.Killed == lang.SkipDeadline || got.Result.SecondAbandoned:
		read.CheckFailure = view.ReviewSecondReadingAbandoned
	case got.Result.Killed != "" || got.Result.Check == nil:
		read.CheckFailure = view.ReviewSecondReadingFailed
	default:
		read.Check = reviewCheck(got.Result.Check)
	}
}

// reviewCheck is the part of a check observation E3 reads.
func reviewCheck(o *checkObservation) *view.ReviewCheck {
	if o == nil {
		return nil
	}
	return &view.ReviewCheck{Dialect: o.Dialect, CheckState: o.CheckState, Checked: o.Checked,
		Incomplete: o.Incomplete, Count: o.SyntaxErrorCount}
}

// reviewTree reads the paths of one root through the shared supervised
// child, under the tree limits links uses.
type reviewTree struct {
	ctx      context.Context
	root     *os.Root // nil for a patched or git tree
	fsys     fs.FS
	sup      *supervisor[*reviewChildResult]
	budget   linkByteBudget
	files    int
	limits   linkLimits
	paths    []string
	partial  bool // the delta left a subtree of this root unread
	classer  *repofacts.FileClasser
	classes  map[string]*view.ReviewFileClass
	reviewed map[string]*view.ReviewRead
	// syntaxRead records, per path, that the child's reading ran a syntax
	// check, for the second reading (see reviewChildResult).
	syntaxRead map[string]bool
}

func newReviewTree(ctx context.Context, root *os.Root, fsys fs.FS, delta view.DeltaRoot, sup *supervisor[*reviewChildResult]) *reviewTree {
	limits := treeLimits(ctx)
	t := &reviewTree{ctx: ctx, root: root, fsys: fsys, sup: sup, limits: limits,
		budget:  linkByteBudget{remaining: limits.bytes, perFile: limits.fileBytes},
		classes: map[string]*view.ReviewFileClass{}, reviewed: map[string]*view.ReviewRead{}, syntaxRead: map[string]bool{}}
	t.paths = append(t.paths, delta.Unchanged...)
	for _, s := range append(append([]view.TreeSkip{}, delta.Skipped...), delta.Residuals...) {
		switch {
		case s.Path == ".git":
		case s.Subtree || s.Reason == view.ResidualNestedRepo || s.Reason == view.ResidualUnderSkip:
			t.partial = true
		default:
			t.paths = append(t.paths, s.Path)
		}
	}
	return t
}

// list adds a path the tree holds to the listing the fileclass rules read.
func (t *reviewTree) list(name string, present bool) {
	if present {
		t.paths = append(t.paths, name)
	}
}

// reviewListingUnknown is the fileclass reason of a side whose tree listing
// is incomplete.
const reviewListingUnknown = "listing: the tree delta left a subtree unread, so an unread .gitattributes, go.mod or vendor/modules.txt could decide the class"

func (t *reviewTree) classify() {
	if t.partial {
		return
	}
	var tree repofacts.FileClassTree = fsClassTree{t.fsys}
	if t.root != nil {
		tree = repofacts.RootTree(t.root)
	}
	t.classer = repofacts.NewFileClasser(tree, t.paths)
}

// class is the fileclass fact of one path, passed through unchanged.
func (t *reviewTree) class(name string) *view.ReviewFileClass {
	if c, ok := t.classes[name]; ok {
		return c
	}
	out := &view.ReviewFileClass{Unknown: []string{reviewListingUnknown}}
	if t.classer != nil {
		fc := t.classer.Classify(name)
		out = &view.ReviewFileClass{Primary: fc.Primary, Conflict: fc.Conflict, ConflictUnknown: fc.ConflictUnknown, Unknown: fc.Unknown}
		for _, m := range fc.Matches {
			out.Matches = append(out.Matches, view.ReviewClassMatch{Rule: m.Rule, Class: m.Class})
		}
		for _, m := range fc.Negations {
			out.Negations = append(out.Negations, view.ReviewClassMatch{Rule: m.Rule, Class: m.Class})
		}
	}
	t.classes[name] = out
	return out
}

// read reads one path of the tree, bounded, never through a symlink, in the
// supervised child. A path that is not a regular file carries its class only.
func (t *reviewTree) read(name, kind string) *view.ReviewRead {
	if r, ok := t.reviewed[name]; ok {
		return r
	}
	out := t.readFile(name, kind)
	out.Class = t.class(name)
	t.reviewed[name] = out
	return out
}

func (t *reviewTree) readFile(name, kind string) *view.ReviewRead {
	if kind != "file" {
		return &view.ReviewRead{Err: view.ReviewNotRegular}
	}
	switch {
	case t.ctx.Err() != nil:
		return &view.ReviewRead{Err: treeContextReason(t.ctx)}
	case t.files >= t.limits.files:
		return &view.ReviewRead{Err: "file-limit"}
	case t.budget.remaining == 0:
		return &view.ReviewRead{Err: "byte-limit"}
	}
	t.files++
	src, err := t.readSource(name)
	switch {
	case t.ctx.Err() != nil:
		return &view.ReviewRead{Err: treeContextReason(t.ctx)}
	case errors.Is(err, errLinksByteLimit):
		return &view.ReviewRead{Err: "byte-limit"}
	case errors.Is(err, errPathFilterSize):
		return &view.ReviewRead{Err: lang.SkipOversize}
	case err != nil:
		return &view.ReviewRead{Err: view.ReviewUnreadable}
	}
	request, err := json.Marshal(reviewRequest{Path: name, Src: src})
	if err != nil {
		return &view.ReviewRead{Err: view.ReviewUnreadable}
	}
	got, err := t.sup.readInput(t.ctx, string(request), name)
	switch {
	case err != nil && t.ctx.Err() != nil:
		return &view.ReviewRead{Err: treeContextReason(t.ctx)}
	case err != nil || got.Error != "" || got.Result == nil:
		return &view.ReviewRead{Err: view.ReviewUnreadable}
	case got.Result.Killed != "":
		return &view.ReviewRead{Err: got.Result.Killed}
	}
	read := &view.ReviewRead{Result: got.Result.Result, Check: reviewCheck(got.Result.Check)}
	t.syntaxRead[name] = got.Result.SyntaxRead
	// The child reads the resources of a skipped file only where they are
	// CloudFormation, and the forecast needs its bytes. Suppressions are also
	// read of a stub the reader does not classify.
	if read.Result.Skipped == "" || got.Result.Resources != nil ||
		read.Result.Skipped == lang.SkipUnclassified && view.SuppressionDialect(name) != "" {
		read.Source = src
		read.Resources = got.Result.Resources
	}
	return read
}

// readReviewDeps reads the dependencies of one side's files in one batch, so
// readers that index the tree index it once. Only measured readers are read:
// review's complete flag never counts an unmeasured or trusted one. A failed
// batch leaves every file of the side without a dependency read and returns
// its reason for the header.
func readReviewDeps(ctx context.Context, reader *deps.Reader, root fs.FS, measured map[string]bool,
	files []view.ReviewFile, side func(view.ReviewFile) *view.ReviewRead) string {
	var inputs []deps.Input
	reads := map[string]*view.ReviewRead{}
	for _, f := range files {
		read := side(f)
		if read == nil || read.Source == nil || !measured[read.Result.Dialect] {
			continue
		}
		inputs = append(inputs, deps.Input{Path: f.Path, Dialect: read.Result.Dialect})
		reads[f.Path] = read
	}
	if len(inputs) == 0 {
		return ""
	}
	got, err := reader.ReadFiles(ctx, root, inputs)
	if err != nil {
		if ctx.Err() != nil {
			return treeContextReason(ctx)
		}
		return "read-failed"
	}
	for _, fd := range got {
		read := reads[fd.Path]
		if read == nil || fd.Dialect == "" {
			continue
		}
		mapped := &view.ReviewDeps{Complete: fd.Complete && fd.Measured, Edges: []view.ReviewEdge{}}
		for _, edge := range fd.Edges {
			mapped.Edges = append(mapped.Edges, view.ReviewEdge{Kind: string(edge.Kind),
				Resolution: string(edge.Resolution), To: edge.To, Version: edge.Version})
		}
		read.Deps = mapped
	}
	return ""
}

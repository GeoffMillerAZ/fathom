package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"io/fs"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// reviewReport is the review output: the envelope version and the document.
type reviewReport struct {
	SchemaVersion int `json:"schema_version"`
	view.ReviewDoc
}

var errReviewIncomplete = errors.New("review incomplete; see header.refused, header.skipped and files.residuals")

// cmdReview composes the review of two directory trees from the treedelta,
// delta, inventory and resource views. It reads no version control, no
// network and no store, and runs no tool.
func cmdReview(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("review", flag.ContinueOnError)
	oldLabel := flags.String("old-label", "old", "label of OLD in the header")
	newLabel := flags.String("new-label", "new", "label of NEW in the header")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 2 {
		return usageError{errors.New("review takes OLD and NEW")}
	}
	doc, err := review(ctx, flags.Arg(0), flags.Arg(1), *oldLabel, *newLabel)
	if err != nil {
		return err
	}
	if err := writeJSON(out, reviewReport{SchemaVersion: view.ReviewSchemaVersion, ReviewDoc: doc}); err != nil {
		return err
	}
	if !doc.Header.Complete {
		return errReviewIncomplete
	}
	return nil
}

func review(ctx context.Context, oldPath, newPath, oldLabel, newLabel string) (view.ReviewDoc, error) {
	in := view.ReviewInput{OldLabel: oldLabel, NewLabel: newLabel,
		Delta: treeDelta(ctx, oldPath, newPath, false, 0)}
	if in.Delta.Old.Refused != "" || in.Delta.New.Refused != "" {
		return view.Review(in), nil
	}
	oldRoot, reason := openDeltaRoot(oldPath)
	if reason != "" {
		return view.Review(view.ReviewInput{OldLabel: oldLabel, NewLabel: newLabel, Delta: view.RefusedRoot("old", reason)}), nil
	}
	defer oldRoot.Close()
	newRoot, reason := openDeltaRoot(newPath)
	if reason != "" {
		return view.Review(view.ReviewInput{OldLabel: oldLabel, NewLabel: newLabel, Delta: view.RefusedRoot("new", reason)}), nil
	}
	defer newRoot.Close()
	reader, err := lang.New()
	if err != nil {
		return view.ReviewDoc{}, err
	}
	defer reader.Close()
	depsReader, err := deps.New()
	if err != nil {
		return view.ReviewDoc{}, err
	}
	measured := map[string]bool{}
	for _, d := range depsReader.Dialects() {
		measured[d.ID] = d.Measured
	}
	var oldReads, newReads []*view.ReviewRead
	for _, e := range in.Delta.Entries {
		f := view.ReviewFile{Path: e.Path}
		if e.Old != nil && e.Old.Kind == "file" {
			f.Old = readReviewSide(ctx, reader, oldRoot.FS(), e.Path)
			oldReads = append(oldReads, f.Old)
		}
		if e.New != nil && e.New.Kind == "file" {
			f.New = readReviewSide(ctx, reader, newRoot.FS(), e.Path)
			newReads = append(newReads, f.New)
		}
		in.Files = append(in.Files, f)
	}
	readReviewDeps(ctx, depsReader, oldRoot.FS(), measured, in.Files, func(f view.ReviewFile) *view.ReviewRead { return f.Old })
	readReviewDeps(ctx, depsReader, newRoot.FS(), measured, in.Files, func(f view.ReviewFile) *view.ReviewRead { return f.New })
	return view.Review(in), nil
}

// readReviewDeps reads the dependencies of one side's files in one batch, so
// readers that index the tree index it once. Only measured readers are read:
// review's complete flag never counts an unmeasured or trusted one. A failed
// batch leaves every file of the side without a dependency read (unknown).
func readReviewDeps(ctx context.Context, reader *deps.Reader, root fs.FS, measured map[string]bool,
	files []view.ReviewFile, side func(view.ReviewFile) *view.ReviewRead) {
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
		return
	}
	got, err := reader.ReadFiles(ctx, root, inputs)
	if err != nil {
		return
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
}

// readReviewSide reads one regular file of a root, bounded, never through a
// symlink, and maps its resource read for the view.
func readReviewSide(ctx context.Context, reader *lang.Reader, root fs.FS, name string) *view.ReviewRead {
	info, err := fs.Lstat(root, name)
	if err != nil || !info.Mode().IsRegular() {
		return &view.ReviewRead{Err: "not a regular file"}
	}
	if info.Size() > lang.DefaultMaxFileBytes {
		return &view.ReviewRead{Result: lang.Result{Skipped: lang.SkipOversize}}
	}
	file, err := root.Open(name)
	if err != nil {
		return &view.ReviewRead{Err: "unreadable"}
	}
	src, err := io.ReadAll(io.LimitReader(file, lang.DefaultMaxFileBytes+1))
	file.Close()
	switch {
	case err != nil:
		return &view.ReviewRead{Err: "unreadable"}
	case int64(len(src)) > lang.DefaultMaxFileBytes:
		return &view.ReviewRead{Result: lang.Result{Skipped: lang.SkipOversize}}
	}
	result, err := reader.Extract(ctx, lang.File{Path: name, Src: src})
	if err != nil {
		return &view.ReviewRead{Err: "unreadable"}
	}
	read := &view.ReviewRead{Result: result}
	if result.Skipped != "" {
		return read
	}
	read.Source = src
	set, err := iac.ReadFile(ctx, name, src)
	var none *iac.NoReaderError
	switch {
	case errors.As(err, &none):
	case err != nil || set == nil:
		read.Resources = &view.ReviewResources{}
	default:
		mapped := &view.ReviewResources{Complete: set.SyntaxErrors == 0 && len(set.Evidence.Unread) == 0 &&
			len(set.Evidence.Unknowns) == 0, Resources: []view.ReviewResource{}}
		for _, r := range set.Resources {
			attrs := map[string]string{}
			for _, a := range r.Attrs {
				attrs[a.Path] = string(a.Class)
			}
			mapped.Resources = append(mapped.Resources, view.ReviewResource{Tool: r.Tool, Mode: r.Mode,
				Type: r.Type, Name: r.Name, Provider: r.Provider, Attrs: attrs})
		}
		read.Resources = mapped
	}
	return read
}

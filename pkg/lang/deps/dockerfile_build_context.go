package deps

import (
	"context"
	"fmt"
	"io/fs"
)

// BuildContext is one Dockerfile read against a declared build context.
// Edge targets and IgnoreFile are tree-root relative. IgnoreFile is empty
// when no ignore file applied.
type BuildContext struct {
	Context    string
	IgnoreFile string
	File       FileDeps
}

// ReadBuildContext reads the Dockerfile at dockerfile and resolves its local
// COPY, ADD and bind-mount sources against dir. Both are slash paths in repo,
// and the Dockerfile may sit outside dir. The Dockerfile's own ignore file
// wins over the one in dir. A source that cannot be read is an unknown on
// File. Supplied resolvers are not consulted, because they know no context.
// An unreadable Dockerfile is returned incomplete with an error.
func (r *Reader) ReadBuildContext(ctx context.Context, repo fs.FS, dir, dockerfile string) (BuildContext, error) {
	out := BuildContext{Context: dir}
	if err := validateInput(repo, Input{Path: dockerfile, Dialect: "dockerfile"}); err != nil {
		return out, err
	}
	view := repositoryFS{view: repo}
	if info, err := view.Stat(dir); err != nil || !info.IsDir() {
		return out, fmt.Errorf("%w: build context is not a directory in the tree", ErrInput)
	}
	sub, err := fs.Sub(repo, dir)
	if err != nil {
		return out, fmt.Errorf("%w: build context is not a directory in the tree", ErrInput)
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	f := newResult(dockerfile, "dockerfile")
	src, code := readSource(view, dockerfile)
	var readErr error
	switch code {
	case "":
		d := dockerRead{ctx: ctx, repo: view, src: repositoryFS{view: sub}, base: dir, out: &f, aliases: make(map[string]int)}
		d.read(src)
		out.IgnoreFile = d.ignoreName
	case UnknownReadLimit:
		f.addUnknown(Unknown{Code: code, DecidableBy: []DecidableBy{DecideObservation}})
	default:
		f.addUnknown(Unknown{Code: code, DecidableBy: []DecidableBy{DecideObservation}})
		readErr = fmt.Errorf("%w: cannot read Dockerfile", ErrInput)
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	r.applyDeclarations(&f)
	r.finish(&f)
	out.File = f.FileDeps
	return out, readErr
}

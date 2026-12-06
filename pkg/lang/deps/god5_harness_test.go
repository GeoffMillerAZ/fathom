package deps

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

// god5Harness projects only the F73 workspace recognition model. The real
// reader supplies both the baseline and the extension edge validation.
type god5Harness struct {
	view     fs.FS
	repo     repositoryFS
	baseline *Reader
	models   map[string]god5Workspace
}

type god5Workspace struct {
	modules  map[string]string // module identity to tree directory
	refusals []string
}

type god5Observation struct {
	before, after FileDeps
	workspaceOnly bool
	bindings      int
	refusals      []string
}

type god5EmptyResolver struct{}

func (god5EmptyResolver) Resolve(_ context.Context, req ResolveRequest) ResolveResult {
	return ResolveResult{Unknown: &Unknown{Code: UnknownUnresolvedAlias,
		DecidableBy: []DecidableBy{DecideToolchain, DecideConfigFile}}}
}

func newGOD5Harness(view fs.FS) (*god5Harness, error) {
	baseline, err := New(TrustUnmeasured("go"))
	if err != nil {
		return nil, err
	}
	return &god5Harness{view, repositoryFS{view: view}, baseline, map[string]god5Workspace{}}, nil
}

func god5WorkspaceUnknown(u Unknown) bool {
	return u.Code == UnknownUnsupportedConstruct && u.Line == 0 && path.Base(u.Raw) == "go.work" &&
		slices.Equal(u.DecidableBy, []DecidableBy{DecideConfigFile, DecideToolchain})
}

// Keep the pre-LX-72 baseline for the historical F76 harness. A supplied
// resolver disables workspace admission and reproduces the old import refusal.
func (h *god5Harness) legacyRead(ctx context.Context, input Input, src []byte) (FileDeps, error) {
	reader := h.baseline
	for dir := path.Dir(input.Path); ; dir = path.Dir(dir) {
		if _, err := h.repo.Stat(path.Join(dir, "go.work")); err == nil {
			var createErr error
			reader, createErr = New(TrustUnmeasured("go"), WithResolver("go", god5EmptyResolver{}))
			if createErr != nil {
				return FileDeps{}, createErr
			}
			break
		}
		if dir == "." {
			break
		}
	}
	before, err := reader.ReadFile(ctx, h.view, input, src)
	before.SuppliedResolver = false
	return before, err
}

func (h *god5Harness) read(ctx context.Context, input Input, src []byte) (god5Observation, error) {
	before, err := h.legacyRead(ctx, input, src)
	o := god5Observation{before: before, after: before}
	if err != nil {
		return o, err
	}
	var workspaces []string
	independent := false
	for _, u := range before.Unknowns {
		if god5WorkspaceUnknown(u) {
			workspaces = append(workspaces, u.Raw)
		} else if u.Code != UnknownUnresolvedAlias {
			independent = true
		}
	}
	if len(workspaces) == 0 {
		return o, nil
	}
	o.workspaceOnly = !independent
	if len(workspaces) != 1 {
		o.refusals = []string{"multiple-workspace-manifests"}
		return o, nil
	}
	name := workspaces[0]
	model, ok := h.models[name]
	if !ok {
		model = god5Recognize(h.repo, name)
		h.models[name] = model
	}
	o.refusals = model.refusals
	if len(o.refusals) > 0 {
		return o, nil
	}

	sourceDir := path.Dir(input.Path)
	scratch := newResult(input.Path, "go")
	cfg := (goRead{ctx: ctx, repo: h.repo, out: &scratch}).config(sourceDir)
	if cfg.manifest == nil || model.modules[cfg.manifest.Module.Mod.Path] != cfg.dir {
		o.refusals = []string{"source-outside-declared-modules"}
		return o, nil
	}

	// Before removing a bound alias, distinguish workspace ambiguity from
	// the independent vendor and module-directive refusals in the reader.
	var edges []Edge
	if _, err := h.repo.Stat(path.Join(cfg.dir, "vendor")); errors.Is(err, fs.ErrNotExist) {
		reader, err := New(TrustUnmeasured("go"), WithResolver("go", god5Resolver{h.repo, model, cfg}))
		if err != nil {
			return o, err
		}
		extended, err := reader.ReadFile(ctx, h.view, input, src)
		if err != nil {
			return o, err
		}
		for _, e := range extended.Edges {
			if e.Kind == KindImport && e.Provenance == ProvenanceExtension {
				edges = append(edges, e)
			}
		}
	}

	// The extension arm overrides all import resolution. Project its relevant
	// edges onto the baseline so its fallback cannot change other findings.
	modeled := result{FileDeps: before}
	modeled.Edges = append(slices.Clone(before.Edges), edges...)
	modeled.Unknowns = slices.DeleteFunc(slices.Clone(before.Unknowns), func(u Unknown) bool {
		if god5WorkspaceUnknown(u) && u.Raw == name {
			return true
		}
		return u.Code == UnknownUnresolvedAlias && u.Line > 0 &&
			slices.Equal(u.DecidableBy, []DecidableBy{DecideConfigFile, DecideToolchain}) &&
			slices.ContainsFunc(edges, func(e Edge) bool { return e.Line == u.Line && e.Raw == u.Raw })
	})
	modeled.SuppliedResolver = len(edges) > 0
	modeled.finish(unmeasured, true, true)
	o.after, o.bindings = modeled.FileDeps, len(edges)
	return o, nil
}

func god5Recognize(repo repositoryFS, name string) god5Workspace {
	model := god5Workspace{modules: map[string]string{}}
	src, code := readSource(repo, name)
	if code != "" {
		model.refusals = []string{"workspace-unreadable"}
		return model
	}
	work, err := modfile.ParseWork(name, src, nil)
	if err != nil {
		model.refusals = []string{"workspace-parse"}
		return model
	}
	if len(work.Replace) > 0 {
		model.refusals = append(model.refusals, "workspace-replace")
	}
	if issue := goModConfigurationIssue(&modfile.File{Go: work.Go, Toolchain: work.Toolchain}); issue != "" {
		model.refusals = append(model.refusals, "workspace-go-version")
	}
	if len(work.Godebug) > 0 {
		model.refusals = append(model.refusals, "workspace-godebug")
	}
	for _, use := range work.Use {
		root, reason := god5UseDirectory(repo, path.Dir(name), use.Path)
		if reason != "" {
			model.refusals = append(model.refusals, reason)
			continue
		}
		mod, code := readSource(repo, path.Join(root, "go.mod"))
		if code != "" {
			model.refusals = append(model.refusals, "use-without-module-file")
			continue
		}
		identity := modfile.ModulePath(mod)
		if module.CheckImportPath(identity) != nil {
			model.refusals = append(model.refusals, "use-module-identity")
			continue
		}
		if _, exists := model.modules[identity]; exists {
			model.refusals = append(model.refusals, "multiple-use-roots-for-module")
		}
		model.modules[identity] = root
	}
	slices.Sort(model.refusals)
	model.refusals = slices.Compact(model.refusals)
	return model
}

func god5UseDirectory(repo repositoryFS, at, operand string) (string, string) {
	if operand == "" || path.IsAbs(operand) || strings.ContainsAny(operand, "\\:") {
		return "", "use-outside-tree"
	}
	// Check each traversed directory before following a parent step.
	for _, component := range strings.Split(operand, "/") {
		if component == ".." && at == "." {
			return "", "use-outside-tree"
		}
		at = path.Join(at, component)
		info, err := repo.Stat(at)
		if err != nil || !info.IsDir() {
			return "", "use-directory-unavailable"
		}
	}
	return at, ""
}

type god5Resolver struct {
	repo  repositoryFS
	model god5Workspace
	cfg   goConfig
}

func (r god5Resolver) Resolve(ctx context.Context, req ResolveRequest) ResolveResult {
	if req.Kind != KindImport || r.cfg.refusesImport(req.Raw) ||
		!goInternalImportVisible(&r.cfg, path.Dir(req.From), req.Raw) {
		return ResolveResult{}
	}
	var target string
	for identity, root := range r.model.modules {
		suffix, ok := importSuffix(req.Raw, identity)
		if !ok {
			continue
		}
		candidate := path.Join(root, suffix)
		if candidate == path.Dir(req.From) {
			continue
		}
		scratch := newResult(req.From, "go")
		g := goRead{ctx: ctx, repo: r.repo, out: &scratch}
		if g.withinPackage(root, candidate) && g.packageSources(candidate, "", "", false) && len(scratch.Unknowns) == 0 {
			if target != "" {
				return ResolveResult{}
			}
			target = candidate
		}
	}
	if target == "" {
		return ResolveResult{}
	}
	return ResolveResult{Edges: []Edge{{Kind: KindImport, To: target, Resolution: ResolvedDirectory}}}
}

func god5Fixture(work, source string) fstest.MapFS {
	return fstest.MapFS{
		"go.work":          {Data: []byte(work)},
		"go.work.sum":      {Data: []byte{}},
		"app/go.mod":       {Data: []byte("module example.org/app\ngo 1.26\n")},
		"app/app.go":       {Data: []byte(source)},
		"lib/go.mod":       {Data: []byte("module example.org/lib\ngo 1.26\n")},
		"lib/pkg/value.go": {Data: []byte("package pkg\n")},
	}
}

func TestGOD5HarnessReachability(t *testing.T) {
	const work = "go 1.26\ntoolchain go1.27.4\nuse (\n ./app\n ./lib\n)\n"
	const source = "package app\nimport _ \"example.org/lib/pkg\"\n"
	view := god5Fixture(work, source)
	h, err := newGOD5Harness(view)
	if err != nil {
		t.Fatal(err)
	}
	input := Input{Path: "app/app.go", Dialect: "go"}
	observed, err := h.read(t.Context(), input, []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if observed.before.Complete || !observed.after.Complete || observed.bindings != 1 || !observed.workspaceOnly {
		t.Fatalf("workspace reachability before=%+v after=%+v", observed.before, observed.after)
	}
	if !slices.ContainsFunc(observed.after.Edges, func(e Edge) bool {
		return e.To == "lib/pkg" && e.Kind == KindImport && e.Provenance == ProvenanceExtension
	}) {
		t.Fatal("workspace package binding missing")
	}
	for _, ref := range []string{"go.work", "go.work.sum"} {
		for _, file := range []FileDeps{observed.before, observed.after} {
			if !slices.ContainsFunc(file.Edges, func(e Edge) bool { return e.Kind == KindConfigRef && e.To == ref }) {
				t.Fatalf("missing workspace reference %s", ref)
			}
		}
	}
	unused, err := h.legacyRead(t.Context(), input, []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	beforeJSON, err := json.Marshal(observed.before)
	if err != nil {
		t.Fatal(err)
	}
	unusedJSON, err := json.Marshal(unused)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beforeJSON, unusedJSON) {
		t.Fatal("the baseline reader changed after the model ran")
	}
	t.Logf("%s reads complete under the F73 harness and incomplete with the baseline reader", input.Path)
}

func TestGOD5HarnessPreservesRefusals(t *testing.T) {
	const prefix = "go 1.26\nuse (\n ./app\n ./lib\n)\n"
	const source = "package app\nimport _ \"example.org/lib/pkg\"\n"
	for _, tc := range []struct{ work, reason string }{
		{"use (", "workspace-parse"},
		{prefix + "replace example.org/lib => ./lib\n", "workspace-replace"},
		{"go 1.28.0\nuse (\n ./app\n ./lib\n)\n", "workspace-go-version"},
		{prefix + "toolchain not-go\n", "workspace-parse"},
		{prefix + "use ../outside\n", "use-outside-tree"},
		{prefix + "use ./lib/pkg\n", "use-without-module-file"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			h, err := newGOD5Harness(god5Fixture(tc.work, source))
			if err != nil {
				t.Fatal(err)
			}
			o, err := h.read(t.Context(), Input{Path: "app/app.go", Dialect: "go"}, []byte(source))
			if err != nil {
				t.Fatal(err)
			}
			if o.after.Complete || o.bindings != 0 || !slices.Contains(o.refusals, tc.reason) ||
				!slices.EqualFunc(o.before.Unknowns, o.after.Unknowns, func(a, b Unknown) bool { return compareUnknowns(a, b) == 0 }) {
				t.Fatalf("workspace refusal changed product output: %+v", o)
			}
		})
	}

	t.Run("independent-import-refusals", func(t *testing.T) {
		input := Input{Path: "app/app.go", Dialect: "go"}
		src := source + "import _ \"fmt\"\n"
		view := god5Fixture(prefix, src)
		view["app/go.mod"].Data = append(view["app/go.mod"].Data, []byte("replace example.org/lib => ./non-workspace\n")...)
		h, err := newGOD5Harness(view)
		if err != nil {
			t.Fatal(err)
		}
		o, err := h.read(t.Context(), input, []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		remaining := slices.DeleteFunc(slices.Clone(o.before.Unknowns), god5WorkspaceUnknown)
		if o.after.Complete || o.bindings != 0 ||
			!slices.EqualFunc(remaining, o.after.Unknowns, func(a, b Unknown) bool { return compareUnknowns(a, b) == 0 }) {
			t.Fatalf("workspace model changed independent unknowns: %+v", o)
		}
	})
}

// GOD5HarnessFile is exported only for the external census test in this
// package, which reuses the frozen-tree fixture and pin verification helpers.
type GOD5HarnessFile struct {
	Baseline      FileDeps
	Modeled       FileDeps
	WorkspaceOnly bool
	Bindings      int
	Refusals      []string
	Rejected      bool
}

func ReadGOD5Harness(ctx context.Context, view fs.FS, inputs []Input) ([]GOD5HarnessFile, error) {
	harness, err := newGOD5Harness(view)
	if err != nil {
		return nil, err
	}
	files := make([]GOD5HarnessFile, 0, len(inputs))
	for _, input := range inputs {
		src, err := fs.ReadFile(view, input.Path)
		if err != nil {
			return nil, err
		}
		result, err := harness.read(ctx, input, src)
		if errors.Is(err, ErrInput) {
			files = append(files, GOD5HarnessFile{Rejected: true})
			continue
		}
		if err != nil {
			return nil, err
		}
		files = append(files, GOD5HarnessFile{
			Baseline: result.before, Modeled: result.after,
			WorkspaceOnly: result.workspaceOnly, Bindings: result.bindings,
			Refusals: result.refusals,
		})
	}
	return files, nil
}

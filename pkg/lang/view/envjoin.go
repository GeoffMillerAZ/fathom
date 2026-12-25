package view

import (
	"cmp"
	"context"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The outcomes of an environment key. A joined key and a key that no code reads
// are unknown with the reason status-withdrawn: a reading found both answers
// right less often than its bar (LP2-59c).
const (
	EnvKeyReadUnmatched = "read-unmatched"
	EnvKeyUnknown       = "unknown"
)

// What a pair says of the program the writer's container runs: it holds the
// reader, it does not, or the tree does not say.
const (
	EnvProgramSame    = "same"
	EnvProgramOther   = "other"
	EnvProgramUnknown = "unknown"
)

// EnvRun names containers that run one image. An empty Owner or Container
// stands for every one of the file.
type EnvRun struct {
	Path, Owner, Container string
}

func (r EnvRun) covers(w EnvWriter) bool {
	return r.Path == w.Path && (r.Owner == "" || r.Owner == w.Owner) && (r.Container == "" || r.Container == w.Container)
}

// EnvProgram is one image the tree builds. Files are the sorted source paths it
// holds. Complete says that no other file can be among them.
type EnvProgram struct {
	Dockerfile string
	Files      []string
	Complete   bool
	Runs       []EnvRun
}

// EnvPrograms are the images the tree builds and the containers whose image it
// does not build. A writer that neither lists runs an unknown image.
type EnvPrograms struct {
	Images  []EnvProgram
	Unbuilt []EnvRun
}

// The sides of a gap. A source gap can hide a reader and a manifest gap can
// hide a writer.
const (
	envSideSource   = "source"
	envSideManifest = "manifest"
)

// EnvWriter is one manifest slot that sets a key. Object names the ConfigMap or
// Secret of an envFrom entry. ImageBuilt says that the tree builds the image of
// the slot's container.
type EnvWriter struct {
	Path       string `json:"path"`
	Line       int    `json:"line"`
	Owner      string `json:"owner"`
	Slot       string `json:"slot"`
	Container  string `json:"container,omitempty"`
	Object     string `json:"object,omitempty"`
	ImageBuilt bool   `json:"image_built"`
}

// EnvCandidate pairs one writer and one reader of an equal name by their index.
type EnvCandidate struct {
	Writer  int    `json:"writer"`
	Reader  int    `json:"reader"`
	Program string `json:"program"`
}

// EnvKey is one exact name with every site that writes or reads it. Reasons say
// why a key is unknown.
type EnvKey struct {
	Key        string         `json:"key"`
	Outcome    string         `json:"outcome"`
	Reasons    []string       `json:"reasons"`
	Writers    []EnvWriter    `json:"writers"`
	Readers    []CallKeySite  `json:"readers"`
	Candidates []EnvCandidate `json:"candidates"`
}

// EnvGap is one place that was not read. Line is 0 for a whole path.
type EnvGap struct {
	Path   string `json:"path"`
	Line   int    `json:"line,omitempty"`
	Side   string `json:"side"`
	Reason string `json:"reason"`
}

// EnvJoinResult is the join of one tree. Unmatched speaks of this tree and the
// exact-name strategy, never of the running program. WritersWithheld counts the
// slots whose name is not printed.
type EnvJoinResult struct {
	Strategy        string   `json:"strategy"`
	Keys            []EnvKey `json:"keys"`
	Gaps            []EnvGap `json:"gaps"`
	WritersWithheld int      `json:"writers_withheld"`
}

// envNoReader lists the extensions of source that no call table reads.
var envNoReader = func() map[string]bool {
	out := map[string]bool{}
	for _, ext := range strings.Fields(".astro .bash .c .cc .clj .cpp .cs .cxx .dart .erl .ex .exs .fs .groovy .h .hpp .hs " +
		".ipynb .java .jl .kt .kts .lua .m .ml .nim .php .pl .ps1 .pyw .pyx .r .rb .rs .scala .sh .svelte .swift .vue .zig .zsh") {
		out[ext] = true
	}
	return out
}()

// envSettings finds an import of a library that reads the environment by
// reflection. A hit inside a comment only turns an answer into unknown.
var envSettings = map[string]*regexp.Regexp{
	".go": regexp.MustCompile(`"github\.com/(spf13/viper|kelseyhightower/envconfig|sethvargo/go-envconfig|caarlos0/env(/v[0-9]+)?)"`),
	".py": regexp.MustCompile(`(?m)^[ \t]*(from|import)[ \t][^#\n]*\b(pydantic_settings|BaseSettings|environs|decouple)\b`),
	".js": regexp.MustCompile("(from|require[ \\t]*\\(|import[ \\t]*\\(?)[ \\t]*[\"'`]envalid[\"'`]"),
}

// envPrefixKey finds the envFrom field that renames every key of a set. The
// facts do not carry it.
var envPrefixKey = regexp.MustCompile(`(?m)(^|[{,\-])[ \t]*["']?prefix["']?[ \t]*:`)

func envSourceExt(name string) string {
	switch ext := path.Ext(name); {
	case ext == ".go" || ext == ".py":
		return ext
	case scriptGrammar(ext) != "":
		return ".js"
	}
	return ""
}

func envManifestName(name string) bool {
	base := path.Base(name)
	ext := path.Ext(base)
	return ext == ".yaml" || ext == ".yml" || ext == ".dockerfile" ||
		strings.HasPrefix(base, "Dockerfile") || strings.HasPrefix(base, "Containerfile")
}

// ReadEnvTree reads a tree for JoinEnvKeys. It differs from ReadTree in two
// ways. A Dockerfile with a suffix, such as Dockerfile.base, is read as a
// Dockerfile. FileResult.Src is set on the files the join reads again: source
// a call table reads, manifests with an envFrom entry and chart templates. A file it could not
// read again has no Src, and the join reports it. Provisional.
func ReadEnvTree(ctx context.Context, fsys fs.FS, opts TreeOptions) TreeResult {
	read := opts.Read
	if read == nil {
		reader, err := lang.New()
		if err == nil {
			defer reader.Close()
			read = func(ctx context.Context, file lang.File) (*lang.Result, error) {
				result, err := reader.Extract(ctx, file)
				return &result, err
			}
		}
	}
	if read != nil {
		opts.Read = func(ctx context.Context, file lang.File) (*lang.Result, error) {
			if envDockerVariant(file.Path) {
				file.Path = path.Join(path.Dir(file.Path), "Dockerfile")
			}
			return read(ctx, file)
		}
	}
	tree := ReadTree(ctx, fsys, opts)
	for i, file := range tree.Files {
		needs := envSourceExt(file.Path) != "" || slices.ContainsFunc(file.Result.Facts, func(f lang.Fact) bool {
			return strings.HasPrefix(f.Key, "k8s.envfrom.")
		}) || helmTemplate(file.Path) || path.Base(file.Path) == "skaffold.yaml" || path.Base(file.Path) == "skaffold.yml"
		if file.Err == "" && needs {
			if src, err := fs.ReadFile(fsys, file.Path); err == nil {
				tree.Files[i].Src = src
			}
		}
	}
	return tree
}

func envDockerVariant(name string) bool {
	base := path.Base(name)
	switch path.Ext(base) {
	case ".md", ".dockerignore":
		return false
	}
	return strings.HasPrefix(base, "Dockerfile.") || strings.HasPrefix(base, "Containerfile.")
}

type envJoin struct {
	writers  map[string][]EnvWriter
	readers  map[string][]CallKeySite
	gaps     []EnvGap
	withheld int
	programs EnvPrograms
	holds    []map[string]bool
	// owners names the one owner of a set that was not read.
	owners   map[EnvGap][]string
	subtrees map[string]bool
}

func (j *envJoin) gap(name string, line int, side, reason string) {
	j.gaps = append(j.gaps, EnvGap{Path: name, Line: line, Side: side, Reason: reason})
}

func (j *envJoin) write(key string, w EnvWriter) {
	// A name that is not printed cannot equal the key of a literal read.
	if !printableKey(key) {
		j.withheld++
		return
	}
	j.writers[key] = append(j.writers[key], w)
}

// JoinEnvKeys joins the environment keys that Kubernetes, Compose and
// Dockerfile slots write to the keys that source reads, on the exact name. It
// takes the results of ReadEnvTree and of ReadCallKeys over the same tree with
// the env table, and the programs of that tree, and opens no file. A pair is of
// the same program on the file list of the image alone, which does not prove
// that the program runs the reader. Provisional.
func JoinEnvKeys(tree TreeResult, reads CallKeyResult, programs EnvPrograms) EnvJoinResult {
	j := &envJoin{writers: map[string][]EnvWriter{}, readers: map[string][]CallKeySite{}, programs: programs, owners: map[EnvGap][]string{}, subtrees: map[string]bool{}}
	for _, image := range programs.Images {
		held, source := map[string]bool{}, false
		for _, name := range image.Files {
			held[name] = true
			source = source || envSourceExt(name) != "" || envNoReader[strings.ToLower(path.Ext(name))]
		}
		j.holds = append(j.holds, held)
		// An image with no source file in the tree takes its program from elsewhere.
		if !source {
			j.programs.Images = slices.Clone(j.programs.Images)
			j.programs.Images[len(j.holds)-1].Complete = false
		}
	}
	for _, skip := range tree.Skipped {
		if skip.Subtree && skip.Reason != "vcs-metadata" {
			j.subtrees[skip.Path] = true
			j.gap(skip.Path, 0, envSideSource, "source-unread")
			j.gap(skip.Path, 0, envSideManifest, "manifest-unread")
		}
	}
	for _, skip := range reads.Skipped {
		if skip.Reason != SkipUnmeasuredDialect && skip.Reason != "vcs-metadata" && !skip.Subtree {
			// A path with no extension may be either.
			if envSourceExt(skip.Path) != "" || path.Ext(skip.Path) == "" {
				j.gap(skip.Path, 0, envSideSource, "source-unread")
			}
		}
	}

	byPath := map[string][]FileResult{}
	for _, file := range tree.Files {
		byPath[file.Path] = append(byPath[file.Path], file)
	}
	index := newConfigKeyIndex(byPath)
	for _, file := range tree.Files {
		j.source(file)
		j.manifest(file)
		if file.Err == "" && file.Result.Dialect == "helm" && helmManifest(file.Path, byPath) {
			j.chartTemplate(file)
		}
		j.slots(file, index)
	}

	for _, site := range reads.Sites {
		if site.Class != CallKeyLiteral {
			j.gap(site.Path, int(site.Range.Line), envSideSource, site.Class+"-read")
			continue
		}
		key := site.Key
		site.Key = ""
		j.readers[key] = append(j.readers[key], site)
	}
	return j.result()
}

// source records what a source file hides from the join.
func (j *envJoin) source(file FileResult) {
	ext := envSourceExt(file.Path)
	switch {
	case file.Err == "vcs-metadata":
	case ext == "":
		// A script with no extension is known by the dialect its first line picks.
		script := path.Ext(file.Path) == "" && slices.Contains([]string{"bash", "javascript", "python", "ruby", "typescript"}, file.Result.Dialect)
		if envNoReader[strings.ToLower(path.Ext(file.Path))] || script {
			j.gap(file.Path, 0, envSideSource, "source-no-reader")
		}
	case file.Src == nil:
		j.gap(file.Path, 0, envSideSource, "source-unread")
	case envSettings[ext].Match(file.Src):
		j.gap(file.Path, 0, envSideSource, "settings-library")
	}
}

// manifest records a manifest that was not fully read. A YAML file that no
// dialect claims is not a manifest.
func (j *envJoin) manifest(file FileResult) {
	switch {
	case file.Err == "vcs-metadata":
		return
	case file.Err != "":
		// A path with no extension may be either.
		if envManifestName(file.Path) || path.Ext(file.Path) == "" {
			j.gap(file.Path, 0, envSideManifest, "manifest-unread")
		}
		return
	}
	switch file.Result.Dialect {
	case "kubernetes", "docker-compose", "dockerfile", "kustomize":
	default:
		if !envManifestName(file.Path) {
			return
		}
	}
	// A file named as a Dockerfile that no dialect claims may still set keys.
	ext := path.Ext(file.Path)
	unclaimed := file.Result.Skipped == "unclassified" && (ext == ".yaml" || ext == ".yml" || ext == ".dockerignore")
	if file.Result.Incomplete || file.Result.Skipped != "" && !unclaimed {
		j.gap(file.Path, 0, envSideManifest, "manifest-unread")
	}
	named := map[[2]string]bool{}
	for _, fact := range file.Result.Facts {
		if slot, ok := strings.CutSuffix(fact.Key, ".value_class"); ok && !strings.HasPrefix(slot, "k8s.envfrom.") {
			named[[2]string{fact.Entity, slot}] = true
		}
	}
	for _, u := range file.Result.Unresolved {
		set := slices.ContainsFunc([]string{"k8s.env", "k8s.envfrom", "compose.env", "compose.envfile", "compose.merge", "docker.env", "docker.onbuild", "docker.parse"},
			func(prefix string) bool { return u.Edge == prefix || strings.HasPrefix(u.Edge, prefix+".") })
		if set && !named[[2]string{u.From, u.Edge}] {
			gap := EnvGap{Path: file.Path, Line: u.Line, Side: envSideManifest, Reason: "set-unread"}
			j.owners[gap] = append(j.owners[gap], u.From)
			j.gaps = append(j.gaps, gap)
		}
	}
}

// chartTemplate records the literal names of one chart template as writers, and
// every site only a render decides as a gap.
func (j *envJoin) chartTemplate(file FileResult) {
	if file.Src == nil {
		j.gap(file.Path, 0, envSideManifest, "manifest-unread")
		return
	}
	for _, found := range helmTemplateLiterals(file.Src) {
		switch {
		case found.text == "":
			j.gap(file.Path, found.line, envSideManifest, "helm-template")
		case found.list == helmListEnv:
			owner := found.owner
			if owner == "" {
				owner = "helm-template"
			}
			j.write(found.text, EnvWriter{Path: file.Path, Line: found.line, Owner: owner, Slot: "helm-template"})
		}
	}
}

// slots records the writers of one file.
func (j *envJoin) slots(file FileResult, index configKeyIndex) {
	var objects map[string]k8sLinkObject
	entries := map[[2]string]string{}
	for _, fact := range file.Result.Facts {
		w := EnvWriter{Path: file.Path, Line: fact.Line, Owner: fact.Entity}
		if rest, ok := strings.CutPrefix(fact.Key, "k8s.envfrom."); ok {
			if at, ok := strings.CutSuffix(rest, ".value_class"); ok {
				entries[[2]string{fact.Entity, at}] = fact.Value
			}
			continue
		}
		slot, ok := strings.CutSuffix(fact.Key, ".value_class")
		if !ok {
			continue
		}
		var key string
		if rest, ok := strings.CutPrefix(slot, "k8s.env."); ok {
			// list.container.index.NAME, where NAME may hold dots.
			parts := strings.SplitN(rest, ".", 4)
			if len(parts) != 4 {
				continue
			}
			w.Slot, w.Container, key = "kubernetes-env", parts[1], parts[3]
		} else if rest, ok := strings.CutPrefix(slot, "compose.env."); ok {
			_, key, _ = strings.Cut(rest, ".")
			w.Slot = "compose-environment"
		} else if key, ok = strings.CutPrefix(slot, "docker.env."); ok {
			// The tree holds the Dockerfile, so it builds this image.
			w.Slot, w.ImageBuilt = "dockerfile-env", true
		} else {
			if strings.HasPrefix(slot, "compose.envfile.") {
				gap := EnvGap{Path: file.Path, Line: fact.Line, Side: envSideManifest, Reason: "set-unread"}
				j.owners[gap] = append(j.owners[gap], fact.Entity)
				j.gaps = append(j.gaps, gap)
			}
			continue
		}
		j.write(key, w)
	}
	for _, fact := range file.Result.Facts {
		at, ok := strings.CutSuffix(strings.TrimPrefix(fact.Key, "k8s.envfrom."), ".object")
		if !ok || !strings.HasPrefix(fact.Key, "k8s.envfrom.") {
			continue
		}
		if objects == nil {
			objects = k8sLinkObjects(file)
		}
		ref := configKeyRef{entity: fact.Entity, kind: "ConfigMap", name: fact.Value, line: fact.Line}
		if entries[[2]string{fact.Entity, at}] == "secret-reference" {
			ref.kind = "Secret"
		}
		keys, whole := index.keySet(file.Path, objects[fact.Entity].fields["namespace"], ref)
		if file.Src == nil || envPrefixKey.Match(file.Src) {
			keys, whole = nil, false
		}
		if !whole {
			j.gap(file.Path, fact.Line, envSideManifest, "set-unread")
		}
		parts := strings.Split(at, ".")
		if len(parts) != 3 {
			continue
		}
		for _, key := range keys {
			j.write(key, EnvWriter{
				Path: file.Path, Line: fact.Line, Owner: fact.Entity, Slot: "kubernetes-envfrom",
				Container: parts[1], Object: ref.name,
			})
		}
	}
}

// keySet lists the keys an envFrom entry may take and reports whether they are
// all of them. It picks declarations as outcome does.
func (index configKeyIndex) keySet(from, namespace string, ref configKeyRef) ([]string, bool) {
	var near, far []configKeyObject
	for _, object := range index.objects {
		if object.kind != ref.kind || object.name != ref.name || object.namespace != namespace {
			continue
		}
		if index.together(from, object.path) {
			near = append(near, object)
		} else if namespace != "" {
			far = append(far, object)
		}
	}
	if len(near) == 0 {
		near = far
	}
	whole := len(near) != 0 && !index.rewritten(from, ref)
	keys := map[string]bool{}
	for _, object := range near {
		maps.Copy(keys, object.keys)
		if object.unknown || index.hidden(from, object) || index.mayAdd(from, object) ||
			!maps.Equal(object.keys, near[0].keys) {
			whole = false
		}
	}
	return slices.Sorted(maps.Keys(keys)), whole
}

// images lists the images the container of a writer runs. It is nil when one of
// them is not built in the tree or none is known.
func (j *envJoin) images(w EnvWriter) []int {
	if slices.ContainsFunc(j.programs.Unbuilt, func(r EnvRun) bool { return r.covers(w) }) {
		return nil
	}
	var out []int
	for i, image := range j.programs.Images {
		if slices.ContainsFunc(image.Runs, func(r EnvRun) bool { return r.covers(w) }) {
			out = append(out, i)
		}
	}
	return out
}

// program says whether the images of a writer hold a reader.
func (j *envJoin) program(images []int, reader string) string {
	out := EnvProgramOther
	if len(images) == 0 {
		out = EnvProgramUnknown
	}
	for _, i := range images {
		if j.holds[i][reader] {
			return EnvProgramSame
		}
		if !j.programs.Images[i].Complete {
			out = EnvProgramUnknown
		}
	}
	return out
}

// sourceReasons lists why the images may read a key no site shows. A skipped
// subtree may belong to any of them.
func (j *envJoin) sourceReasons(images []int, gaps []EnvGap, subtrees map[string]bool, reasons map[string]bool) {
	for _, i := range images {
		if !j.programs.Images[i].Complete {
			reasons["build-context-unread"] = true
		}
		for _, gap := range gaps {
			if gap.Side == envSideSource && (subtrees[gap.Path] || j.holds[i][gap.Path]) {
				reasons[gap.Reason] = true
			}
		}
	}
}

// hidesWriter reports whether a manifest gap can hide a writer of a program that
// holds a reader. A set that was not read counts only for the programs its owner
// runs, when all of them are known.
func (j *envJoin) hidesWriter(gap EnvGap, readers []CallKeySite) bool {
	if gap.Reason != "set-unread" {
		return true
	}
	owners := j.owners[gap]
	if len(owners) == 0 {
		owners = []string{""}
	}
	for _, owner := range owners {
		on := func(r EnvRun) bool { return r.Path == gap.Path && (owner == "" || r.Owner == "" || r.Owner == owner) }
		if slices.ContainsFunc(j.programs.Unbuilt, on) {
			return true
		}
		known := false
		for i, image := range j.programs.Images {
			if !slices.ContainsFunc(image.Runs, on) {
				continue
			}
			known = true
			if !image.Complete || slices.ContainsFunc(readers, func(r CallKeySite) bool { return j.holds[i][r.Path] }) {
				return true
			}
		}
		if !known {
			return true
		}
	}
	return false
}

func (j *envJoin) result() EnvJoinResult {
	out := EnvJoinResult{Strategy: "exact-name", Keys: []EnvKey{}, Gaps: []EnvGap{}, WritersWithheld: j.withheld}
	slices.SortFunc(j.gaps, func(a, b EnvGap) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Side, b.Side), cmp.Compare(a.Reason, b.Reason))
	})
	out.Gaps = append(out.Gaps, slices.Compact(j.gaps)...)
	// A source gap with no file of its own is a skipped subtree.
	subtrees, source := map[string]bool{}, map[string]bool{}
	for _, gap := range out.Gaps {
		if gap.Side == envSideSource {
			source[gap.Reason] = true
			subtrees[gap.Path] = j.subtrees[gap.Path]
		}
	}
	keys := map[string]bool{}
	for key := range j.writers {
		keys[key] = true
	}
	for key := range j.readers {
		keys[key] = true
	}
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		row := EnvKey{
			Key: key, Outcome: EnvKeyUnknown, Reasons: []string{},
			Writers: []EnvWriter{}, Readers: []CallKeySite{}, Candidates: []EnvCandidate{},
		}
		slices.SortFunc(j.writers[key], func(a, b EnvWriter) int {
			return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Owner, b.Owner),
				cmp.Compare(a.Slot, b.Slot), cmp.Compare(a.Container, b.Container), cmp.Compare(a.Object, b.Object))
		})
		slices.SortFunc(j.readers[key], func(a, b CallKeySite) int {
			return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Range.StartByte, b.Range.StartByte), cmp.Compare(a.Row, b.Row))
		})
		row.Writers = append(row.Writers, slices.Compact(j.writers[key])...)
		row.Readers = append(row.Readers, j.readers[key]...)
		reasons := map[string]bool{}
		linked := false
		for w := range row.Writers {
			images := j.images(row.Writers[w])
			row.Writers[w].ImageBuilt = row.Writers[w].Slot == "dockerfile-env" || len(images) != 0
			for r := range row.Readers {
				program := j.program(images, row.Readers[r].Path)
				linked = linked || program == EnvProgramSame
				row.Candidates = append(row.Candidates, EnvCandidate{Writer: w, Reader: r, Program: program})
			}
			if len(row.Readers) != 0 {
				continue
			}
			if len(images) == 0 {
				maps.Copy(reasons, source)
				reasons["image-not-built"] = true
			}
			j.sourceReasons(images, out.Gaps, subtrees, reasons)
		}
		switch {
		case len(row.Readers) == 0:
		case len(row.Writers) == 0:
			row.Outcome = EnvKeyReadUnmatched
			for _, gap := range out.Gaps {
				if gap.Side == envSideManifest && j.hidesWriter(gap, row.Readers) {
					reasons[gap.Reason] = true
				}
			}
		case !linked:
			reasons["program-not-linked"] = true
		}
		// Only a key that no manifest writes keeps a definite answer.
		if len(reasons) == 0 && row.Outcome != EnvKeyReadUnmatched {
			reasons["status-withdrawn"] = true
		}
		if len(reasons) != 0 {
			row.Outcome = EnvKeyUnknown
			row.Reasons = slices.Sorted(maps.Keys(reasons))
		}
		out.Keys = append(out.Keys, row)
	}
	return out
}

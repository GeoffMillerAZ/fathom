package view

import (
	"encoding/json"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

func dockerCallFile(name string) bool {
	base := path.Base(name)
	return !installedPath(name) && !strings.HasSuffix(base, ".dockerignore") &&
		(base == "Dockerfile" || base == "Containerfile" || strings.HasPrefix(base, "Dockerfile.") ||
			strings.HasSuffix(base, ".Dockerfile") || strings.HasSuffix(base, ".dockerfile"))
}

// imageCopy is what one COPY or ADD puts at a path of the image. src is the
// tree folder or file, and is empty for what is not a copy of the tree.
type imageCopy struct {
	dst, src string
	dir      bool
}

// imageStage is what a build stage fixes for a RUN. workdir is empty when
// reason says why it is not known.
type imageStage struct {
	workdir, reason, shell string
	copies                 []imageCopy
}

// buildContext returns the folder a Dockerfile is built in: the root, or for a
// Dockerfile in a folder the one of the root and that folder that holds every
// literal COPY source. known is false when both or neither do.
func (r *callReader) buildContext(name string, src []byte) (dir string, known bool) {
	own := path.Dir(name)
	if own == "." {
		return ".", true
	}
	root, folder := true, true
	parser := extractor.NewDockerParser(src)
	for parser.Next() {
		in := parser.Instruction
		if in.Name != "COPY" && in.Name != "ADD" || len(in.Heredocs) != 0 ||
			slices.ContainsFunc(in.Flags, func(f extractor.DockerFlag) bool { return f.Key == "from" }) {
			continue
		}
		words, ok := extractor.DockerCopyWords(in.Args, in.Escape)
		if !ok || len(words) < 2 {
			continue
		}
		for _, source := range words[:len(words)-1] {
			if strings.ContainsAny(source, "$*?[") || strings.Contains(source, "://") || strings.HasPrefix(source, "git@") {
				continue
			}
			from := path.Clean(strings.TrimLeft(source, "/"))
			holds := func(at string) bool {
				to := path.Join(at, from)
				return r.dirs[to] || r.source.listed[to]
			}
			if from != "." {
				root, folder = root && holds("."), folder && holds(own)
			}
		}
	}
	switch {
	case root == folder:
		return ".", false
	case root:
		return ".", true
	}
	return own, true
}

// dockerCalls reads each shell-form RUN. It starts in the last literal WORKDIR,
// which is a folder of the image, so its tree folder is the one a literal COPY
// puts there.
func (r *callReader) dockerCalls(name string, src []byte) {
	lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	context, known := r.buildContext(name, src)
	ignored := r.dockerIgnore(name, context)
	parser := extractor.NewDockerParser(src)
	stage := imageStage{reason: "no-workdir"}
	stages := map[string]imageStage{}
	var alias string
	for parser.Next() {
		in := parser.Instruction
		switch in.Name {
		case "FROM":
			if alias != "" {
				stages[alias] = stage
			}
			words := strings.Fields(in.Args)
			alias = ""
			if len(words) == 3 && strings.EqualFold(words[1], "as") {
				alias = strings.ToLower(words[2])
			}
			stage = imageStage{reason: "no-workdir"}
			if len(words) > 0 {
				if base, ok := stages[strings.ToLower(words[0])]; ok {
					stage = base
					stage.copies = slices.Clip(base.copies)
				} else if strings.Contains(strings.ToLower(words[0]), "windows") {
					stage.shell = "cmd"
				}
			}
		case "WORKDIR":
			stage.changeDir(strings.Trim(in.Args, `"'`))
		case "SHELL":
			var words []string
			stage.shell = "other"
			if json.Unmarshal([]byte(in.Args), &words) == nil && len(words) > 0 {
				stage.shell = strings.TrimSuffix(path.Base(words[0]), ".exe")
			}
		case "COPY", "ADD":
			r.imageCopies(&stage, in, context)
		case "RUN":
			r.dockerRun(name, lines, in, stage, ignored, known)
		}
	}
	if parser.Failed != 0 {
		r.gap(name, parser.Failed, "invalid-dockerfile")
	}
}

func (s *imageStage) changeDir(to string) {
	switch {
	case to == "" || strings.Contains(to, "$"):
		s.workdir, s.reason = "", "computed-directory"
	case path.IsAbs(to):
		s.workdir, s.reason = path.Clean(to), ""
	case s.workdir != "":
		s.workdir = path.Join(s.workdir, to)
	}
}

func (r *callReader) imageCopies(stage *imageStage, in extractor.DockerInstruction, context string) {
	words, ok := extractor.DockerCopyWords(in.Args, in.Escape)
	opaque := func(dst string) { stage.copies = append(stage.copies, imageCopy{dst: dst}) }
	if !ok || len(words) < 2 {
		opaque("/")
		return
	}
	written, sources := words[len(words)-1], words[:len(words)-1]
	dst := path.Clean(written)
	switch {
	case strings.Contains(written, "$") || !path.IsAbs(written) && stage.workdir == "":
		// Where it lands is not known.
		opaque("/")
		return
	case !path.IsAbs(written):
		dst = path.Join(stage.workdir, written)
	}
	if slices.ContainsFunc(in.Flags, func(f extractor.DockerFlag) bool {
		return f.Key == "from" || f.Key == "parents" || f.Key == "exclude"
	}) || len(in.Heredocs) != 0 {
		opaque(dst)
		return
	}
	// A destination written as a folder takes a file under its own name.
	folder := len(sources) > 1 || strings.HasSuffix(written, "/") || path.Base(written) == "." || dst == stage.workdir
	file := func(from string) {
		to := dst
		if folder {
			to = path.Join(dst, path.Base(from))
		}
		stage.copies = append(stage.copies, imageCopy{dst: to, src: from})
	}
	for _, source := range sources {
		from := path.Clean(strings.TrimLeft(source, "/"))
		switch {
		case strings.Contains(source, "$") || strings.Contains(source, "://") || strings.HasPrefix(source, "git@") ||
			from == ".." || strings.HasPrefix(from, "../"):
			opaque(dst)
		case strings.ContainsAny(from, "*?["):
			folder = true
			for _, name := range r.names {
				rest, inside := imageRel(context, name)
				if ok, _ := path.Match(from, rest); ok && inside {
					file(name)
				}
			}
		case r.dirs[path.Join(context, from)]:
			stage.copies = append(stage.copies, imageCopy{dst: dst, src: path.Join(context, from), dir: true})
		case r.source.listed[path.Join(context, from)] && !(in.Name == "ADD" && archiveName(from)):
			file(path.Join(context, from))
		default:
			opaque(dst)
		}
	}
}

func archiveName(name string) bool {
	return slices.ContainsFunc([]string{".tar", ".tgz", ".gz", ".bz2", ".xz", ".zst"}, func(end string) bool {
		return strings.HasSuffix(name, end)
	})
}

// imageRel returns the path of name under dir, both clean.
func imageRel(dir, name string) (string, bool) {
	switch {
	case dir == name:
		return ".", true
	case dir == "." || dir == "/":
		return strings.TrimPrefix(name, "/"), true
	}
	return strings.CutPrefix(name, dir+"/")
}

// folder returns the tree folder that a folder of the image is a copy of, and
// the folder of the COPY that puts it there.
func (r *callReader) folder(stage imageStage, dir string) (at, root, reason string) {
	for _, c := range stage.copies {
		rest, ok := imageRel(c.dst, dir)
		if !ok || !c.dir {
			continue
		}
		if tree := path.Join(c.src, rest); r.dirs[tree] {
			if at != "" && at != tree {
				return "", "", "several-copies"
			}
			at, root = tree, c.src
		}
	}
	if at == "" {
		return "", "", "not-copied"
	}
	// Whatever else lands in the folder, or over it, must be the same files.
	for _, c := range stage.copies {
		if rest, ok := imageRel(dir, c.dst); ok {
			if c.src != path.Join(at, rest) {
				return "", "", "other-copy"
			}
		} else if _, over := imageRel(c.dst, dir); over && c.src == "" {
			return "", "", "other-copy"
		}
	}
	return at, root, ""
}

// dockerIgnore reports whether the ignore file of a build leaves a path out.
func (r *callReader) dockerIgnore(name, context string) func(string) bool {
	file := name + ".dockerignore"
	if !r.source.listed[file] {
		file = path.Join(context, ".dockerignore")
	}
	if !r.source.listed[file] {
		return func(string) bool { return false }
	}
	src, reason := r.source.read(file)
	if reason != "" {
		r.gap(file, 0, reason)
		return func(string) bool { return true }
	}
	var patterns []string
	for line := range strings.SplitSeq(string(src), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			patterns = append(patterns, line)
		}
	}
	return func(name string) bool {
		name, inside := imageRel(context, name)
		if !inside {
			return false
		}
		parts := strings.Split(name, "/")
		out := false
		for _, pattern := range patterns {
			pattern, back := strings.CutPrefix(pattern, "!")
			want := strings.Split(strings.TrimPrefix(path.Clean(pattern), "/"), "/")
			// A pattern that names a folder also takes what it holds.
			for n := 1; n <= len(parts); n++ {
				if ignoreMatch(want, parts[:n]) {
					out = !back
					break
				}
			}
		}
		return out
	}
}

func ignoreMatch(pattern, name []string) bool {
	if len(pattern) == 0 {
		return len(name) == 0
	}
	if pattern[0] == "**" {
		for skip := range len(name) + 1 {
			if ignoreMatch(pattern[1:], name[skip:]) {
				return true
			}
		}
		return false
	}
	if len(name) == 0 {
		return false
	}
	ok, _ := path.Match(pattern[0], name[0])
	return ok && ignoreMatch(pattern[1:], name[1:])
}

// dockerText is a RUN's script with the file line of each of its lines.
type dockerText struct {
	text   strings.Builder
	starts []int
	lines  []int
}

func (t *dockerText) add(part string, line int) {
	t.starts, t.lines = append(t.starts, t.text.Len()), append(t.lines, line)
	t.text.WriteString(part)
}

func (t *dockerText) line(at int) int {
	i, exact := slices.BinarySearch(t.starts, at)
	if !exact {
		i--
	}
	return t.lines[max(i, 0)]
}

// runText joins the lines of a RUN as BuildKit does, keeping where each is.
func runText(lines []string, in extractor.DockerInstruction) (string, func(int) int, string) {
	escape := string(in.Escape)
	joined := &dockerText{}
	for n := in.Line; n <= in.EndLine && n <= len(lines); n++ {
		part := lines[n-1]
		if trimmed := strings.TrimSpace(part); n > in.Line && (trimmed == "" || strings.HasPrefix(trimmed, "#")) {
			continue
		}
		if end := strings.TrimRight(part, " \t"); strings.HasSuffix(end, escape) && !strings.HasSuffix(end, escape+escape) {
			part = strings.TrimSuffix(end, escape)
		}
		joined.add(part, n)
	}
	at := strings.LastIndex(joined.text.String(), in.Args)
	if at < 0 {
		return "", nil, "not-read"
	}
	line := func(offset int) int { return joined.line(at + offset) }
	if len(in.Heredocs) == 0 {
		return in.Args, line, ""
	}
	// A RUN that is one heredoc runs its body as the script.
	words := strings.Fields(in.Args)
	bare := false
	if len(words) == 1 {
		_, bare = extractor.DockerHeredoc(words[0])
	}
	out := &dockerText{}
	if !bare {
		out.add(in.Args+"\n", line(0))
	}
	for _, doc := range in.Heredocs {
		for n := doc.StartLine; n <= doc.EndLine && n <= len(lines); n++ {
			part := lines[n-1]
			if doc.StripTabs {
				part = strings.TrimLeft(part, "\t")
			}
			if bare && n == doc.StartLine && strings.HasPrefix(part, "#!") {
				fields := strings.Fields(part[2:])
				if len(fields) == 0 || !slices.Contains([]string{"sh", "bash"}, path.Base(fields[len(fields)-1])) &&
					!slices.Contains([]string{"sh", "bash"}, path.Base(fields[0])) {
					return "", nil, "shell-not-sh"
				}
			}
			out.add(part+"\n", n)
		}
		if !bare {
			out.add(doc.Name+"\n", doc.EndLine+1)
		}
	}
	return out.text.String(), out.line, ""
}

func (r *callReader) dockerRun(name string, lines []string, in extractor.DockerInstruction, stage imageStage, ignored func(string) bool, known bool) {
	var argv []string
	if strings.HasPrefix(in.Args, "[") && json.Unmarshal([]byte(in.Args), &argv) == nil {
		r.gap(name, in.Line, "exec-form-run")
		return
	}
	text, line, reason := runText(lines, in)
	if reason != "" {
		r.gap(name, in.Line, reason)
		return
	}
	refused := ""
	if !known {
		refused = "build-context"
	}
	// A mount puts other files over the image's while the step runs.
	for _, flag := range in.Flags {
		if flag.Key == "mount" && !slices.ContainsFunc([]string{"type=cache", "type=secret", "type=ssh", "type=tmpfs"},
			func(kind string) bool { return strings.Contains(flag.Value, kind) }) {
			refused = "mount"
		}
	}
	// The script runs in the image, written here without its leading slash, and
	// each call's folder is mapped to the tree after its own moves.
	dir := taskDir{path: path.Join(".", strings.TrimPrefix(stage.workdir, "/")), rooted: true}
	if stage.workdir == "" {
		dir = taskDir{unknown: stage.reason}
	}
	roots := map[string]string{}
	mapped := func(image string) taskDir {
		if refused != "" {
			return taskDir{unknown: refused}
		}
		if image == ".." || strings.HasPrefix(image, "../") {
			return taskDir{unknown: "outside-tree"}
		}
		at, root, reason := r.folder(stage, path.Join("/", image))
		if reason != "" {
			return taskDir{unknown: reason}
		}
		roots[at] = root
		return taskDir{path: at, rooted: true}
	}
	for _, call := range r.collect(scriptSite{file: name, source: CallInDocker, text: text, shell: stage.shell, dir: dir, line: line, mapped: mapped}) {
		if call.Status != CallUnknown {
			_, listed := imageRel(roots[call.Dir], call.Entry)
			switch {
			case !listed:
				call.Status, call.Reason = CallUnknown, "outside-copy"
			case ignored(call.Entry) || call.TargetFile != "" && ignored(call.TargetFile):
				call.Status, call.Reason = CallUnknown, "dockerignore"
			}
			if call.Status == CallUnknown {
				call.TargetFile, call.TargetLine = "", 0
			}
		}
		r.report.Calls = append(r.report.Calls, call)
	}
}

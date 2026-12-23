package extractor

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// What a Dockerfile downloads. Only positions and closed classes are recorded:
// no URL, host or command text leaves this file.

var (
	dockerSCPSource = regexp.MustCompile(`^[a-zA-Z0-9\-_]+@[a-zA-Z0-9\-.]+:`)
	dockerCommit    = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
	dockerDigest    = regexp.MustCompile(`^(sha256:[0-9a-f]{64}|sha384:[0-9a-f]{96}|sha512:[0-9a-f]{128})$`)
	dockerEndsInVar = regexp.MustCompile(`(\$\{[^}]*\}|\$[A-Za-z0-9_]+)$`)
)

// dockerRemoteSource is the remote test of pkg/lang/deps. A test keeps the two equal.
func dockerRemoteSource(source string) bool {
	return strings.Contains(source, "://") || strings.Contains(source, "@") && strings.Contains(source, ":")
}

type dockerFetcher struct {
	d             *dockerFacts
	src           []string
	shell         bool // a SHELL instruction was seen
	adds, fetches int
}

func readDockerFetches(d *dockerFacts, f *dockerFetcher, in DockerInstruction) {
	switch in.Name {
	case "SHELL":
		f.shell = true
	case "ADD":
		f.add(in)
	case "RUN":
		f.run(in)
	}
}

func (f *dockerFetcher) add(in DockerInstruction) {
	words, ok := DockerCopyWords(in.Args, in.Escape)
	if !ok || len(words) < 2 {
		f.d.unknown(f.d.owner(), "docker.add", "", "parse-error", in.Line)
		return
	}
	checksum := ""
	for _, flag := range in.Flags {
		if flag.Key == "checksum" {
			checksum = flag.Value
		}
	}
	sources := words[:len(words)-1]
	for _, source := range sources {
		if _, here := DockerHeredoc(source); here {
			continue
		}
		if !dockerRemoteSource(source) {
			// A leading variable may expand to a remote source.
			if strings.HasPrefix(source, "$") {
				f.d.unknown(f.d.owner(), "docker.add", "", "expression", in.Line)
			}
			continue
		}
		kind, integrity := dockerAddClass(source, checksum, len(sources))
		key := "docker.add." + strconv.Itoa(f.adds) + "."
		f.adds++
		f.d.fact(f.d.owner(), key+"kind", kind, in.Line)
		f.d.fact(f.d.owner(), key+"integrity", integrity, in.Line)
		if kind == "unknown" || integrity == "unknown" {
			f.d.unknown(f.d.owner(), "docker.add", "", "unsupported-form", in.Line)
		}
	}
}

// dockerAddClass follows BuildKit: http(s) is a git source when its path ends
// in .git, and ssh, git and scp forms always are.
func dockerAddClass(source, checksum string, sources int) (kind, integrity string) {
	kind = "unknown"
	web := false
	bare, fragment, _ := strings.Cut(source, "#")
	bare, query, _ := strings.Cut(bare, "?")
	scheme, rest, hasScheme := strings.Cut(bare, "://")
	switch {
	case hasScheme && (scheme == "http" || scheme == "https"):
		web = true
		_, file, _ := strings.Cut(rest, "/")
		switch {
		case strings.HasSuffix(file, ".git"):
			kind = "git"
		case !dockerEndsInVar.MatchString(bare):
			kind = "http"
		}
	case hasScheme && (scheme == "ssh" || scheme == "git"), !hasScheme && dockerSCPSource.MatchString(source):
		kind = "git"
	}

	ref, _, _ := strings.Cut(fragment, ":")
	pin := ""
	if kind == "git" {
		values, err := url.ParseQuery(query)
		if err != nil {
			return kind, "unknown"
		}
		if v := values.Get("ref"); v != "" {
			ref = v
		}
		pin = values.Get("checksum")
		if pin == "" {
			pin = values.Get("commit")
		}
	}
	switch {
	case strings.Contains(checksum, "$"):
		return kind, "expression"
	case checksum != "":
		// BuildKit refuses one checksum for several sources, and an HTTP
		// checksum that is not a digest.
		if sources != 1 || web && kind != "git" && !dockerDigest.MatchString(checksum) {
			return kind, "unknown"
		}
		return kind, "checksum"
	case web && kind != "git":
		return kind, "none"
	case kind == "unknown":
		if strings.Contains(source, "$") {
			return kind, "expression"
		}
		return kind, "unknown"
	case strings.Contains(pin, "$"):
		return kind, "expression"
	case dockerCommit.MatchString(pin) || pin == "" && dockerCommit.MatchString(ref):
		return kind, "commit"
	case pin != "":
		return kind, "checksum"
	case strings.Contains(ref, "$"):
		return kind, "expression"
	}
	return kind, "none"
}

// dockerScript is one shell text and the Dockerfile line of each of its bytes.
type dockerScript struct {
	text   string
	line   int   // line of the first byte
	starts []int // offsets where a continued line begins, in order
	lines  []int // the Dockerfile line of each start
}

func (s dockerScript) lineAt(offset int) int {
	if s.starts == nil {
		return s.line + strings.Count(s.text[:offset], "\n")
	}
	line := s.line
	for i, start := range s.starts {
		if start > offset {
			break
		}
		line = s.lines[i]
	}
	return line
}

// joined rebuilds an instruction's logical line as the parser did, keeping the
// Dockerfile line of each part.
func (f *dockerFetcher) joined(in DockerInstruction) (dockerScript, bool) {
	out := dockerScript{line: in.Line}
	var text strings.Builder
	for i := in.Line - 1; i < len(f.src); i++ {
		raw := f.src[i]
		if i == in.Line-1 {
			raw = strings.TrimLeft(raw, " \t\ufeff")
		} else if t := strings.TrimSpace(raw); t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		part, continued := dockerContinuation(raw, in.Escape)
		out.starts = append(out.starts, text.Len())
		out.lines = append(out.lines, i+1)
		text.WriteString(part)
		if !continued {
			break
		}
	}
	all := text.String()
	at := strings.LastIndex(all, in.Args)
	if at < 0 {
		return out, false
	}
	out.text = in.Args
	for i := range out.starts {
		out.starts[i] -= at
		if out.starts[i] <= 0 {
			out.line = out.lines[i]
		}
	}
	return out, true
}

func (f *dockerFetcher) run(in DockerInstruction) {
	owner := f.d.owner()
	unknown := func(reason string, line int) { f.d.unknown(owner, "docker.run", "", reason, line) }
	if f.shell {
		unknown("shell-instruction", in.Line)
		return
	}
	var argv []string
	if strings.HasPrefix(in.Args, "[") && json.Unmarshal([]byte(in.Args), &argv) == nil {
		f.exec(argv, in.Line)
		return
	}
	var scripts []dockerScript
	gaps := false // something that may hold a check was not read
	body := func(doc DockerInlineFile) dockerScript {
		from, to := min(doc.StartLine-1, len(f.src)), min(doc.EndLine, len(f.src))
		lines := slices.Clone(f.src[from:max(from, to)])
		if doc.StripTabs {
			for i := range lines {
				lines[i] = strings.TrimLeft(lines[i], "\t")
			}
		}
		return dockerScript{text: strings.Join(lines, "\n") + "\n", line: doc.StartLine}
	}
	bare := len(in.Heredocs) > 0
	for _, word := range strings.Fields(in.Args) {
		if _, here := DockerHeredoc(word); !here {
			bare = false
		}
	}
	if bare {
		// BuildKit runs a lone heredoc as a script, under its shebang if any.
		for _, doc := range in.Heredocs {
			script := body(doc)
			first, _, _ := strings.Cut(script.text, "\n")
			if strings.HasPrefix(first, "#!") && !dockerShellShebang(first) {
				unknown("script-interpreter", doc.StartLine)
				gaps = true
				continue
			}
			scripts = append(scripts, script)
		}
	} else {
		command, ok := f.joined(in)
		if !ok {
			unknown("parse-error", in.Line)
			return
		}
		if len(in.Heredocs) > 0 {
			// The grammar reads the bodies where they stand in the file.
			for _, doc := range in.Heredocs {
				inner := body(doc)
				if command.lines == nil || doc.StartLine != command.lines[len(command.lines)-1]+1 || len(in.Heredocs) > 1 {
					unknown("unsupported-form", in.Line)
					return
				}
				command.starts = append(command.starts, len(command.text)+1)
				command.lines = append(command.lines, doc.StartLine)
				for i, c := range inner.text {
					if c == '\n' && i+1 < len(inner.text) {
						command.starts = append(command.starts, len(command.text)+1+i+1)
						command.lines = append(command.lines, doc.StartLine+strings.Count(inner.text[:i+1], "\n"))
					}
				}
				command.text += "\n" + inner.text + doc.Name + "\n"
				// A heredoc fed to a shell is a script of its own.
				switch dockerHeredocReader(in.Args) {
				case "shell":
					scripts = append(scripts, inner)
				case "data":
				default:
					unknown("script-interpreter", doc.StartLine)
					gaps = true
				}
			}
		}
		scripts = append(scripts, command)
	}

	var found []dockerDownload
	verified := false
	for _, script := range scripts {
		read, reason := readDockerShell(script.text)
		if reason != "" {
			unknown(reason, script.line)
			gaps = true
			continue
		}
		verified = verified || read.verified
		for _, gap := range read.gaps {
			unknown(gap.reason, script.lineAt(gap.offset))
			gaps = true
		}
		for _, c := range read.downloads {
			found = append(found, dockerDownload{script.lineAt(c.offset), c.piped})
		}
	}
	slices.SortStableFunc(found, func(a, b dockerDownload) int { return a.offset - b.offset })
	f.emit(found, verified, gaps)
}

// dockerDownload is one curl or wget command. offset is a byte offset in a
// script until the caller turns it into a line.
type dockerDownload struct {
	offset int
	piped  string
}

func (f *dockerFetcher) emit(found []dockerDownload, verified, gaps bool) {
	verification := "absent"
	switch {
	case verified:
		verification = "present"
	case gaps:
		verification = "unknown"
	}
	for _, c := range found {
		key := "docker.download." + strconv.Itoa(f.fetches) + "."
		f.fetches++
		f.d.fact(f.d.owner(), key+"piped_to_shell", c.piped, c.offset)
		f.d.fact(f.d.owner(), key+"verification", verification, c.offset)
	}
}

// exec reads the JSON form, which no shell expands.
func (f *dockerFetcher) exec(argv []string, line int) {
	words := make([]dockerShellWord, len(argv))
	for i, arg := range argv {
		words[i] = dockerShellWord{text: arg, literal: true}
	}
	run := resolveDockerCommand(words)
	switch {
	case run.gap != "":
		f.d.unknown(f.d.owner(), "docker.run", "", run.gap, line)
	case run.download:
		f.emit([]dockerDownload{{line, "no"}}, false, false)
	}
}

func dockerShellShebang(line string) bool {
	fields := strings.Fields(strings.TrimPrefix(line, "#!"))
	if len(fields) == 0 {
		return false
	}
	name := path.Base(fields[0])
	if name == "env" && len(fields) > 1 {
		name = fields[1]
	}
	return dockerShells[name]
}

// dockerHeredocReader says what reads a heredoc on a RUN line.
func dockerHeredocReader(args string) string {
	fields := strings.Fields(args)
	if len(fields) == 0 {
		return ""
	}
	switch name := path.Base(fields[0]); {
	case dockerShells[name]:
		return "shell"
	case name == "cat" || name == "tee":
		if !strings.Contains(args, "|") {
			return "data"
		}
	}
	return ""
}

var (
	dockerShells   = map[string]bool{"sh": true, "bash": true, "dash": true, "ash": true, "zsh": true, "ksh": true}
	dockerWrappers = map[string]bool{"sudo": true, "env": true, "exec": true, "nohup": true, "time": true, "nice": true, "command": true, "xargs": true, "timeout": true, "gosu": true, "su-exec": true}
	// These run a command given among their arguments in ways not read here.
	dockerRunners = map[string]bool{"find": true, "flock": true, "chroot": true, "strace": true, "setsid": true, "stdbuf": true, "ionice": true, "retry": true, "su": true, "parallel": true, "busybox": true}
	dockerSums    = map[string]bool{"sha1sum": true, "sha224sum": true, "sha256sum": true, "sha384sum": true, "sha512sum": true, "md5sum": true, "b2sum": true, "shasum": true, "sha256": true, "sha512": true, "gpgv": true, "gpgv2": true}
)

type dockerShellWord struct {
	text    string
	literal bool // no variable or substitution
}

type dockerCommandRead struct {
	download, shell, stdinShell, verifies bool
	gap                                   string
}

// resolveDockerCommand names what one command runs, through known wrappers.
func resolveDockerCommand(words []dockerShellWord) dockerCommandRead {
	wrapped := false
	for len(words) > 0 {
		if !words[0].literal {
			return dockerCommandRead{gap: "variable-command"}
		}
		name := path.Base(words[0].text)
		args := words[1:]
		mentions := slices.ContainsFunc(args, func(w dockerShellWord) bool { return w.text == "curl" || w.text == "wget" })
		switch {
		case name == "curl" || name == "wget":
			return dockerCommandRead{download: true}
		case name == "eval":
			return dockerCommandRead{gap: "nested-shell"}
		case name == "source" || name == ".":
			// They run what they read, which may be the pipe.
			return dockerCommandRead{shell: true}
		case dockerShells[name]:
			fromStdin := true
			for _, arg := range args {
				flag := strings.HasPrefix(arg.text, "-") && !strings.HasPrefix(arg.text, "--")
				if flag && strings.Contains(arg.text, "c") {
					return dockerCommandRead{shell: true, gap: "nested-shell"}
				}
				if flag && strings.Contains(arg.text, "s") || arg.text == "-" {
					break
				}
				if !strings.HasPrefix(arg.text, "-") {
					fromStdin = false // a script file
					break
				}
			}
			return dockerCommandRead{shell: true, stdinShell: fromStdin}
		case dockerWrappers[name]:
			if name == "command" && len(args) > 0 && (args[0].text == "-v" || args[0].text == "-V") {
				return dockerCommandRead{}
			}
			rest, known := dockerWrapperArgs(name, args)
			if !known {
				return dockerCommandRead{gap: "wrapped-command"}
			}
			words, wrapped = rest, true
			continue
		case dockerRunners[name] && mentions:
			return dockerCommandRead{gap: "wrapped-command"}
		}
		has := func(flags ...string) bool {
			return slices.ContainsFunc(args, func(w dockerShellWord) bool { return slices.Contains(flags, w.text) })
		}
		return dockerCommandRead{verifies: dockerSums[name] ||
			(name == "gpg" || name == "gpg2") && has("--verify", "--verify-files") ||
			name == "cosign" && slices.ContainsFunc(args, func(w dockerShellWord) bool { return strings.HasPrefix(w.text, "verify") }) ||
			name == "minisign" && has("-V", "-Vm") ||
			name == "rpm" && has("-K", "--checksig") ||
			name == "openssl" && has("dgst")}
	}
	if wrapped {
		return dockerCommandRead{}
	}
	return dockerCommandRead{gap: "variable-command"}
}

// dockerOptions are a wrapper's options: the short letters and long names that
// take a value, and those that do not. Any other option is not read, and nor is
// one that starts a shell (sudo -s, env -S).
type dockerOptions struct{ value, flags, longValue, longFlags string }

var dockerWrapperOptions = map[string]dockerOptions{
	"sudo":    {"ugpChDrtTRU", "AbEHknPSB", "user group prompt close-from host chdir role type command-timeout chroot other-user", "preserve-env set-home non-interactive stdin"},
	"env":     {"uC", "i0v", "unset chdir", "ignore-environment null debug"},
	"exec":    {"a", "cl", "", ""},
	"nohup":   {},
	"time":    {"fo", "pvaq", "format output", "portability verbose append quiet"},
	"nice":    {"n", "0123456789", "adjustment", ""},
	"command": {"", "p", "", ""},
	"xargs":   {"adEILnPs", "0rtpxo", "arg-file delimiter max-args max-procs max-chars", "null no-run-if-empty verbose interactive exit"},
	"timeout": {"sk", "fv", "signal kill-after", "foreground preserve-status verbose"},
	"gosu":    {},
	"su-exec": {},
}

// dockerWrapperArgs skips a wrapper's options, their values, assignments and
// leading operands, and returns the command it runs.
func dockerWrapperArgs(name string, args []dockerShellWord) ([]dockerShellWord, bool) {
	spec := dockerWrapperOptions[name]
	for len(args) > 0 {
		word := args[0].text
		long, isLong := strings.CutPrefix(word, "--")
		switch {
		case word == "--":
			args = args[1:]
		case isLong:
			long, _, attached := strings.Cut(long, "=")
			switch {
			case attached || slices.Contains(strings.Fields(spec.longFlags), long):
				args = args[1:]
			case slices.Contains(strings.Fields(spec.longValue), long):
				args = args[min(2, len(args)):]
			default:
				return nil, false
			}
			continue
		case strings.HasPrefix(word, "-"):
			skip := 1
			for i, c := range word[1:] {
				if strings.ContainsRune(spec.value, c) {
					if i == len(word)-2 {
						skip = 2 // the value is the next word
					}
					break
				}
				if !strings.ContainsRune(spec.flags, c) {
					return nil, false
				}
			}
			args = args[min(skip, len(args)):]
			continue
		case strings.Contains(word, "="):
			args = args[1:]
			continue
		}
		break
	}
	if name == "timeout" || name == "gosu" || name == "su-exec" {
		args = args[min(1, len(args)):] // the duration or the user
	}
	return args, true
}

type dockerShellRead struct {
	downloads []dockerDownload
	gaps      []struct {
		offset int
		reason string
	}
	verified bool
}

type dockerNode struct {
	kind       string
	start, end int
	parent     int
}

const dockerShellQuery = `
(_) @node
[(ERROR) (MISSING)] @invalid
`

func dockerShellNodes(src string) ([]dockerNode, error) {
	nodes, invalid, err := shellNodes(src)
	if err == nil && invalid >= 0 {
		err = errDockerShell
	}
	if err != nil {
		return nil, err
	}
	return nodes, nil
}

// shellNodes returns the named nodes of a shell text, and the byte offset of
// the first place the grammar could not read, or -1.
func shellNodes(src string) ([]dockerNode, int, error) {
	lease, err := tsengine.AcquireParser(context.Background(), "dockerfile-fetch", "bash", "tree_sitter_bash")
	if err != nil {
		return nil, -1, err
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached("docker-shell").(*tsengine.Query)
	if !ok {
		if query, err = parser.CompileQuery(dockerShellQuery); err != nil {
			return nil, -1, err
		}
		query.CaptureNodeTypes()
		parser.SetCached("docker-shell", query)
	}
	tree, err := parser.Parse([]byte(src))
	if err != nil {
		return nil, -1, err
	}
	defer tree.Close()
	matches, err := query.Run(tree)
	if err != nil {
		return nil, -1, err
	}
	var nodes []dockerNode
	invalid := -1
	for _, match := range matches {
		for _, c := range match.Captures {
			if c.Name == "invalid" {
				if at := int(c.Node.StartByte); invalid < 0 || at < invalid {
					invalid = at
				}
				continue
			}
			nodes = append(nodes, dockerNode{c.Type, int(c.Node.StartByte), int(c.Node.EndByte), -1})
		}
	}
	// Outermost first, so the nearest open node is the parent.
	slices.SortStableFunc(nodes, func(a, b dockerNode) int {
		if a.start != b.start {
			return a.start - b.start
		}
		return b.end - a.end
	})
	var open []int
	for i := range nodes {
		for len(open) > 0 && nodes[open[len(open)-1]].end < nodes[i].end {
			open = open[:len(open)-1]
		}
		if len(open) > 0 {
			nodes[i].parent = open[len(open)-1]
		}
		open = append(open, i)
	}
	return nodes, invalid, nil
}

var errDockerShell = errors.New("shell grammar cannot read the text")

// readDockerShell reads one shell text. A reason means nothing in it was read.
func readDockerShell(src string) (dockerShellRead, string) {
	var out dockerShellRead
	nodes, err := dockerShellNodes(src)
	if err != nil {
		return out, "parse-error"
	}
	children := make([][]int, len(nodes))
	for i, n := range nodes {
		if n.parent >= 0 {
			children[n.parent] = append(children[n.parent], i)
		}
	}
	commands := map[int]dockerCommandRead{}
	for i, n := range nodes {
		if n.kind != "command" {
			continue
		}
		var words []dockerShellWord
		for _, child := range children[i] {
			c := nodes[child]
			switch {
			case c.kind == "variable_assignment" || strings.HasSuffix(c.kind, "_redirect"):
				continue
			case c.kind == "command_name":
				words = nil
			case len(words) == 0:
				continue
			}
			words = append(words, dockerWordOf(src[c.start:c.end]))
		}
		if len(words) == 0 {
			continue
		}
		run := resolveDockerCommand(words)
		commands[i] = run
		out.verified = out.verified || run.verifies
		if run.gap != "" {
			out.gaps = append(out.gaps, struct {
				offset int
				reason string
			}{n.start, run.gap})
		}
	}
	// within reports the commands at or under a node.
	within := func(node int) (list []dockerCommandRead) {
		for i := range nodes {
			if run, ok := commands[i]; ok && nodes[i].start >= nodes[node].start && nodes[i].end <= nodes[node].end {
				list = append(list, run)
			}
		}
		return list
	}
	for i, n := range nodes {
		if !commands[i].download {
			continue
		}
		piped := "no"
		for child, parent := i, n.parent; parent >= 0; child, parent = parent, nodes[parent].parent {
			switch nodes[parent].kind {
			case "pipeline":
				for _, stage := range children[parent] {
					if nodes[stage].start <= nodes[child].start {
						continue
					}
					simple := nodes[stage].kind == "command" || nodes[stage].kind == "redirected_statement"
					for _, run := range within(stage) {
						switch {
						case run.stdinShell && simple:
							piped = "yes"
						case (run.shell || run.gap != "") && piped == "no":
							piped = "unknown"
						}
					}
				}
			case "command_substitution", "process_substitution":
				// A shell may run the substituted text, with no pipe.
				for up := nodes[parent].parent; up >= 0; up = nodes[up].parent {
					run, ok := commands[up]
					fields := strings.Fields(src[nodes[up].start:nodes[up].end])
					if (ok && (run.shell || run.gap == "nested-shell") || len(fields) > 0 && (fields[0] == "source" || fields[0] == ".")) && piped == "no" {
						piped = "unknown"
					}
				}
			}
		}
		out.downloads = append(out.downloads, dockerDownload{n.start, piped})
	}
	return out, ""
}

func dockerWordOf(raw string) dockerShellWord {
	literal := !strings.ContainsAny(raw, "$`") || len(raw) > 1 && raw[0] == '\'' && raw[len(raw)-1] == '\''
	return dockerShellWord{strings.NewReplacer(`"`, "", `'`, "", `\`, "").Replace(raw), literal}
}

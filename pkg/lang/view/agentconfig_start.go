package view

import (
	"errors"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

func unknownStart(runner, reason string) MCPStart {
	return MCPStart{Kind: "unknown", Runner: runner, Unknown: reason}
}

var program = MCPStart{Kind: "program"}

// workspacePrefixes are the written forms of the repository root.
var workspacePrefixes = []string{"${workspaceFolder}", "${CLAUDE_PROJECT_DIR}", "${CLAUDE_PROJECT_DIR:-.}"}

// inWorkspace strips a written repository root and reports whether one was there.
func inWorkspace(p string) (string, bool) {
	for _, prefix := range workspacePrefixes {
		if rest, ok := strings.CutPrefix(p, prefix); ok && (rest == "" || rest[0] == '/') {
			return "./" + strings.TrimPrefix(rest, "/"), true
		}
	}
	return p, false
}

var drivePath = regexp.MustCompile(`^[A-Za-z]:/`)

func absolutePath(p string) bool {
	return strings.HasPrefix(p, "/") || strings.HasPrefix(p, "~") || drivePath.MatchString(p)
}

func mcpStart(fsys fs.FS, m map[string]any) MCPStart {
	command, ok := m["command"].(string)
	if !ok || command == "" {
		return unknownStart("", "not-a-string")
	}
	var args []string
	if v, written := m["args"]; written {
		list, ok := v.([]any)
		if !ok {
			return unknownStart("", "not-a-string")
		}
		for _, item := range list {
			arg, ok := item.(string)
			if !ok {
				return unknownStart("", "not-a-string")
			}
			args = append(args, arg)
		}
	}
	if strings.ContainsAny(command, " \t\r\n") {
		return unknownStart("", "command-is-a-line")
	}
	command, rooted := inWorkspace(strings.ReplaceAll(command, `\`, "/"))
	if strings.Contains(command, "${") {
		return unknownStart("", "reference")
	}
	cwd := m["cwd"]
	if rooted || !absolutePath(command) && strings.Contains(command, "/") {
		return fileStart(fsys, cwd, command, rooted, false)
	}
	runner := strings.ToLower(path.Base(command))
	for _, ext := range []string{".cmd", ".exe", ".bat"} {
		runner = strings.TrimSuffix(runner, ext)
	}
	switch runner {
	case "npx", "bunx":
		return packageStart(runner, args, npmFlags, npmClass)
	case "pnpm", "yarn":
		return dlxStart(runner, args, "dlx")
	case "npm":
		return dlxStart(runner, args, "exec", "x")
	case "cmd":
		// cmd /c starts what follows it.
		if len(args) > 1 && strings.EqualFold(args[0], "/c") {
			rest := make([]any, len(args)-2)
			for i, arg := range args[2:] {
				rest[i] = arg
			}
			return mcpStart(fsys, map[string]any{"command": args[1], "args": rest, "cwd": m["cwd"]})
		}
	case "uvx":
		return packageStart(runner, args, pythonFlags, pythonClass)
	case "uv":
		if len(args) > 1 && args[0] == "tool" && args[1] == "run" {
			return packageStart("uvx", args[2:], pythonFlags, pythonClass)
		}
	case "pipx":
		if len(args) > 0 && args[0] == "run" {
			return packageStart(runner, args[1:], pythonFlags, pythonClass)
		}
	case "docker", "podman":
		return containerStart(runner, args)
	case "node", "python", "python3", "ruby", "bun", "deno", "sh", "bash", "zsh":
		if runner == "bun" && len(args) > 0 && args[0] == "x" {
			return packageStart("bunx", args[1:], npmFlags, npmClass)
		}
		return scriptStart(fsys, cwd, runner, args)
	}
	return program
}

// dlxStart reads pnpm, yarn and npm, whose subcommands subs run a package. Flags before one can name the
// package, so they are read with the flags after it. Any other subcommand is another program.
func dlxStart(runner string, args []string, subs ...string) MCPStart {
	isSub := func(arg string) bool { return slices.Contains(subs, arg) }
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if isSub(arg) {
			rest := slices.Concat(args[:i], args[i+1:])
			if runner == "npm" {
				return npmExecStart(rest)
			}
			return packageStart(runner, rest, npmFlags, npmClass)
		}
		if !strings.HasPrefix(arg, "-") {
			break
		}
		name, _, joined := strings.Cut(arg, "=")
		switch {
		case joined || slices.Contains(npmFlags.bare, name):
		case slices.Contains(npmFlags.pkg, name) || slices.Contains(npmFlags.value, name):
			if i+1 < len(args) && !isSub(args[i+1]) {
				i++
			}
		case slices.ContainsFunc(args[i+1:], isSub):
			// The next argument may be this flag's value, so where the subcommand stands is not known.
			return unknownStart(runner, "unknown-flag")
		}
	}
	return program
}

// npmExecStart reads npm exec, which takes its own flags after the command too, up to "--". In it -p is
// --parseable, not --package.
func npmExecStart(args []string) MCPStart {
	read := npmFlags
	read.pkg = []string{"--package"}
	read.bare = append(slices.Clip(read.bare), "-p")
	var flags, command []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			if command == nil && i+1 < len(args) {
				command = args[i+1 : i+2]
			}
			break
		}
		name, _, joined := strings.Cut(arg, "=")
		if !strings.HasPrefix(arg, "-") {
			if command == nil {
				command = args[i : i+1]
			}
			continue
		}
		// After the command, only these can change what runs.
		if command != nil && name != "--package" && !slices.Contains(read.opaque, name) {
			continue
		}
		flags = append(flags, arg)
		if !joined && (slices.Contains(read.pkg, name) || slices.Contains(read.value, name)) && i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return packageStart("npm", slices.Concat(flags, command), read, npmClass)
}

// runnerFlags says which flags of a package runner take no value, which take one, which name a
// package and which make the answer unreadable.
type runnerFlags struct{ bare, value, pkg, opaque []string }

var npmFlags = runnerFlags{
	bare:   []string{"-y", "--yes", "--no", "-q", "--quiet", "-s", "--silent", "--no-install", "--prefer-offline", "--prefer-online", "--offline", "--ignore-existing", "--bun"},
	value:  []string{"--registry", "--cache", "--prefix", "-w", "--workspace", "--loglevel"},
	pkg:    []string{"-p", "--package"},
	opaque: []string{"-c", "--call", "--shell-mode"},
}

// The first pkg flag of a Python runner replaces the command as the package. --with adds to it.
var pythonFlags = runnerFlags{
	bare:   []string{"-q", "--quiet", "-v", "--verbose", "-n", "--no-cache", "--isolated", "--refresh", "--offline", "--native-tls", "--no-progress"},
	value:  []string{"-p", "--python", "--index-url", "--extra-index-url", "--index", "--default-index", "--prerelease", "--env-file", "--directory", "--pip-args", "--index-strategy"},
	pkg:    []string{"--from", "--spec", "--with"},
	opaque: []string{"--with-requirements", "--with-editable", "--editable", "-e"},
}

func packageStart(runner string, args []string, flags runnerFlags, class func(string) (string, string)) MCPStart {
	var specs []string
	replaced, command := false, ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			if i+1 < len(args) {
				command = args[i+1]
			}
			break
		}
		if !strings.HasPrefix(arg, "-") {
			command = arg
			break
		}
		name, value, joined := strings.Cut(arg, "=")
		switch {
		case slices.Contains(flags.opaque, name):
			return unknownStart(runner, "opaque-flag")
		case slices.Contains(flags.bare, name):
		case slices.Contains(flags.pkg, name), slices.Contains(flags.value, name):
			if !joined {
				if i++; i >= len(args) {
					return unknownStart(runner, "flag-without-value")
				}
				value = args[i]
			}
			if slices.Contains(flags.pkg, name) {
				specs = append(specs, value)
				replaced = replaced || name != "--with"
			}
		default:
			return unknownStart(runner, "unknown-flag")
		}
	}
	if !replaced {
		if command == "" {
			return unknownStart(runner, "no-package")
		}
		specs = append(specs, command)
	}
	// One floating package makes the start floating. Else one unread package makes it unknown.
	out := MCPStart{Kind: "package", Runner: runner, Class: "exact"}
	for _, spec := range specs {
		got, reason := class(spec)
		switch {
		case got == "floating":
			return MCPStart{Kind: "package", Runner: runner, Class: got}
		case got == "unknown":
			out.Class, out.Unknown = got, reason
		}
	}
	return out
}

var (
	commitID   = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
	npmName    = regexp.MustCompile(`^(@[A-Za-z0-9~-][A-Za-z0-9._~-]*/)?[A-Za-z0-9~-][A-Za-z0-9._~-]*$`)
	npmExact   = regexp.MustCompile(`^[v=]*\d+\.\d+\.\d+(-?[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)
	gitShort   = regexp.MustCompile(`^(github:|gitlab:|bitbucket:|gist:|git@|git:|git\+|ssh://)|^[^@./~][^:@]*/`)
	tagOrRange = regexp.MustCompile(`^[0-9A-Za-z.*^~<>=|+ _-]+$`)
)

// gitClass reads a repository spec: only a full commit id pins it.
func gitClass(commit string) (string, string) {
	if commitID.MatchString(commit) {
		return "exact", ""
	}
	return "floating", ""
}

func npmClass(spec string) (string, string) {
	switch {
	case strings.Contains(spec, "${"):
		return "unknown", "reference"
	case strings.HasPrefix(spec, ".") || strings.HasPrefix(spec, "/") || strings.HasPrefix(spec, "~") || strings.HasPrefix(spec, "file:"):
		return "unknown", "local"
	case strings.HasPrefix(spec, "http://") || strings.HasPrefix(spec, "https://"):
		return "unknown", "url"
	}
	name, version, versioned := spec, "", false
	if i := strings.Index(spec[min(1, len(spec)):], "@"); i >= 0 {
		name, version, versioned = spec[:i+1], spec[i+2:], true
	}
	if !npmName.MatchString(name) {
		if gitShort.MatchString(spec) {
			_, commit, _ := strings.Cut(spec, "#")
			return gitClass(commit)
		}
		return "unknown", "not-a-package"
	}
	switch {
	case !versioned || version == "":
		return "floating", ""
	case strings.HasPrefix(version, "npm:"):
		return npmClass(strings.TrimPrefix(version, "npm:"))
	case npmExact.MatchString(version):
		return "exact", ""
	case tagOrRange.MatchString(version):
		return "floating", ""
	case strings.HasPrefix(version, "http://") || strings.HasPrefix(version, "https://"):
		return "unknown", "url"
	case gitShort.MatchString(version):
		_, commit, _ := strings.Cut(version, "#")
		return gitClass(commit)
	}
	return "unknown", "not-a-package"
}

// pythonVersion is a PEP 440 version without a wildcard.
const pythonVersion = `[vV]?(\d+!)?\d+(\.\d+)*([-_.]?(a|b|c|rc|alpha|beta|pre|preview)[-_.]?\d*)?(-\d+|[-_.]?(post|rev|r)[-_.]?\d*)?([-_.]?dev[-_.]?\d*)?(\+[A-Za-z0-9]+([-_.][A-Za-z0-9]+)*)?`

var (
	pythonAt        = regexp.MustCompile(`^` + pythonVersion + `$`)
	pythonRequire   = regexp.MustCompile(`^([A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?)\s*(\[[A-Za-z0-9._,\s-]*\])?\s*(.*)$`)
	pythonSpecifier = regexp.MustCompile(`^(===|==|!=|~=|<=|>=|<|>)\s*([A-Za-z0-9.*+!_-]+)$`)
)

func pythonClass(spec string) (string, string) {
	switch {
	case strings.Contains(spec, "${"):
		return "unknown", "reference"
	case strings.HasPrefix(spec, ".") || strings.HasPrefix(spec, "/") || strings.HasPrefix(spec, "~") || strings.HasPrefix(spec, "file:"):
		return "unknown", "local"
	case strings.HasPrefix(spec, "git+"):
		rest := spec[strings.Index(spec, "://")+1:]
		rest, _, _ = strings.Cut(rest, "#")
		commit := ""
		if i := strings.LastIndex(rest, "@"); i > strings.LastIndex(rest, "/") {
			commit = rest[i+1:]
		}
		return gitClass(commit)
	case strings.HasPrefix(spec, "http://") || strings.HasPrefix(spec, "https://"):
		return "unknown", "url"
	}
	spec, _, _ = strings.Cut(spec, ";")
	parts := pythonRequire.FindStringSubmatch(strings.TrimSpace(spec))
	if parts == nil {
		return "unknown", "not-a-package"
	}
	rest := parts[4]
	if after, ok := strings.CutPrefix(rest, "@"); ok {
		after = strings.TrimSpace(after)
		switch {
		case after == "latest":
			return "floating", ""
		case pythonAt.MatchString(after):
			return "exact", ""
		case strings.Contains(after, "://"):
			return pythonClass(after)
		}
		return "unknown", "not-a-package"
	}
	if rest == "" {
		return "floating", ""
	}
	class := "floating"
	for _, clause := range strings.Split(strings.Trim(rest, "() "), ",") {
		m := pythonSpecifier.FindStringSubmatch(strings.TrimSpace(clause))
		switch {
		case m == nil || m[1] != "===" && !pythonAt.MatchString(strings.TrimSuffix(m[2], ".*")):
			return "unknown", "not-a-package"
		case m[1] == "===" || m[1] == "==" && pythonAt.MatchString(m[2]):
			class = "exact"
		}
	}
	return class, ""
}

var containerFlags = struct{ bare, value []string }{
	bare: []string{"--rm", "--interactive", "--tty", "--detach", "--init", "--privileged", "--read-only", "--no-healthcheck", "--publish-all", "--quiet", "--sig-proxy"},
	value: []string{"-e", "--env", "-v", "--volume", "--mount", "-p", "--publish", "--name", "--network", "--net", "-w", "--workdir", "-u", "--user",
		"--entrypoint", "--env-file", "-l", "--label", "--platform", "--pull", "-m", "--memory", "--cpus", "--security-opt", "--cap-add", "--cap-drop",
		"--add-host", "--dns", "-h", "--hostname", "--restart", "--tmpfs", "--device", "--gpus", "--shm-size", "--ulimit", "--log-driver", "--ipc", "--pid", "--userns"},
}

func containerStart(runner string, args []string) MCPStart {
	if len(args) > 0 && args[0] == "container" {
		args = args[1:]
	}
	if len(args) == 0 || args[0] != "run" {
		// A global flag before the subcommand is not read.
		if len(args) > 0 && strings.HasPrefix(args[0], "-") {
			return unknownStart(runner, "unknown-flag")
		}
		return program
	}
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			continue
		}
		if !strings.HasPrefix(arg, "-") {
			class, reason := imageClass(arg)
			return MCPStart{Kind: "container", Runner: runner, Class: class, Unknown: reason}
		}
		name, _, joined := strings.Cut(arg, "=")
		switch {
		case slices.Contains(containerFlags.bare, name):
		case slices.Contains(containerFlags.value, name):
			if !joined {
				i++
			}
		case !strings.HasPrefix(arg, "--"):
			// A cluster of short flags. The first one that takes a value takes the rest or the next argument.
			for j := 1; j < len(arg); j++ {
				if slices.Contains(containerFlags.value, "-"+arg[j:j+1]) {
					if j == len(arg)-1 {
						i++
					}
					break
				}
				if !strings.Contains("itdPq", arg[j:j+1]) {
					return unknownStart(runner, "unknown-flag")
				}
			}
		default:
			return unknownStart(runner, "unknown-flag")
		}
	}
	return unknownStart(runner, "no-image")
}

const (
	imageDomainPart = `(?:[A-Za-z0-9]|[A-Za-z0-9][A-Za-z0-9-]*[A-Za-z0-9])`
	imagePathPart   = `[a-z0-9]+(?:(?:\.|_|__|-+)[a-z0-9]+)*`
)

var (
	imageDomain = regexp.MustCompile(`^(?:` + imageDomainPart + `(?:\.` + imageDomainPart + `)*|\[[a-fA-F0-9:]+\])(?::\d+)?$`)
	imagePath   = regexp.MustCompile(`^` + imagePathPart + `(?:/` + imagePathPart + `)*$`)
	imageTag    = regexp.MustCompile(`^\w[\w.-]{0,127}$`)
	imageDigest = regexp.MustCompile(`^(sha256:[a-f0-9]{64}|sha512:[a-f0-9]{128})$`)
	imageID     = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

// imageClass reads an image reference. Only a digest pins an image: a tag can be moved.
func imageClass(ref string) (string, string) {
	if strings.Contains(ref, "$") {
		return "unknown", "reference"
	}
	name, digest, pinned := strings.Cut(ref, "@")
	tag, tagged := "", false
	if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		name, tag, tagged = name[:i], name[i+1:], true
	}
	repo := name
	if first, rest, ok := strings.Cut(name, "/"); ok && (strings.ContainsAny(first, ".:") || first == "localhost" || first != strings.ToLower(first)) {
		if !imageDomain.MatchString(first) {
			return "unknown", "not-a-reference"
		}
		repo = rest
	}
	if imageID.MatchString(name) || len(name) > 255 || !imagePath.MatchString(repo) ||
		tagged && !imageTag.MatchString(tag) || pinned && !imageDigest.MatchString(digest) {
		return "unknown", "not-a-reference"
	}
	if pinned {
		return "exact", ""
	}
	return "floating", ""
}

// scriptFlags are the flags of each interpreter that take no value, take one, or give the program
// some other way than as a file.
var scriptFlags = map[string]runnerFlags{
	"node":   {bare: []string{"--no-warnings", "--enable-source-maps", "--no-deprecation"}, value: []string{"-r", "--require", "--import", "--loader", "--experimental-loader", "--env-file"}, opaque: []string{"-e", "--eval", "-p", "--print"}},
	"python": {bare: []string{"-u", "-B", "-O", "-I", "-E", "-s"}, value: []string{"-X", "-W"}, opaque: []string{"-c", "-m"}},
	"sh":     {bare: []string{"-e", "-u", "-x", "-l"}, opaque: []string{"-c", "-lc", "-ic"}},
	"ruby":   {opaque: []string{"-e"}},
	"bun":    {bare: []string{"--silent", "--smol"}, opaque: []string{"-e", "--eval", "x"}},
	"deno":   {bare: []string{"-A", "-q", "--quiet", "--no-check", "--no-lock"}, opaque: []string{"eval"}},
}

var scriptFile = regexp.MustCompile(`\.(js|mjs|cjs|jsx|ts|mts|tsx|py|rb|sh)$`)

func scriptStart(fsys fs.FS, cwd any, runner string, args []string) MCPStart {
	kind := map[string]string{"python3": "python", "bash": "sh", "zsh": "sh"}[runner]
	if kind == "" {
		kind = runner
	}
	flags := scriptFlags[kind]
	if (kind == "bun" || kind == "deno") && len(args) > 0 && args[0] == "run" {
		args = args[1:]
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, _, joined := strings.Cut(arg, "=")
		switch {
		case slices.Contains(flags.opaque, name):
			return program
		case !strings.HasPrefix(arg, "-"):
			target, rooted := inWorkspace(strings.ReplaceAll(arg, `\`, "/"))
			switch {
			case strings.Contains(target, "${"):
				return unknownStart(runner, "reference")
			case absolutePath(target) || strings.Contains(target, ":"):
				return program
			case (kind == "bun" || kind == "deno") && !rooted && !strings.Contains(target, "/") && !scriptFile.MatchString(target):
				return program
			}
			return fileStart(fsys, cwd, target, rooted, kind == "node")
		case slices.Contains(flags.bare, name), kind == "node" && strings.HasPrefix(name, "--experimental-") && name != "--experimental-loader",
			kind == "deno" && strings.HasPrefix(name, "--allow-"):
		case slices.Contains(flags.value, name):
			if !joined {
				i++
			}
		case joined && strings.HasPrefix(name, "--"):
		default:
			return unknownStart(runner, "unknown-flag")
		}
	}
	return program
}

// fileStart looks for a file the command names. rooted says it was written from the repository
// root, so a working directory does not move it. resolved says the interpreter may add an
// extension, so a name without one is not missing.
func fileStart(fsys fs.FS, cwd any, target string, rooted, resolved bool) MCPStart {
	unknown := func(reason string) MCPStart { return MCPStart{Kind: "file", File: "unknown", Unknown: reason} }
	dir := "."
	if cwd != nil && !rooted {
		written, ok := cwd.(string)
		written, _ = inWorkspace(written)
		if !ok || strings.Contains(written, "${") || absolutePath(written) {
			return unknown("working-directory")
		}
		dir = written
	}
	name := path.Join(dir, target)
	if !fs.ValidPath(name) {
		return unknown("outside-the-tree")
	}
	if linkedOutside(fsys, name) {
		return unknown("outside-the-tree")
	}
	switch _, err := fs.Stat(fsys, name); {
	case err == nil:
		return MCPStart{Kind: "file", File: "present"}
	case !errors.Is(err, fs.ErrNotExist):
		return unknown("unreadable")
	case resolved && path.Ext(name) == "":
		return unknown("module-resolution")
	}
	return MCPStart{Kind: "file", File: "missing"}
}

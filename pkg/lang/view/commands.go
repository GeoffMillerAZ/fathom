package view

import (
	"bytes"
	"cmp"
	"context"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The tools whose declarations ReadCommands reads.
const (
	ToolMake = "make"
	ToolNPM  = "npm"
	ToolTask = "task"
)

// The status of one command file.
const (
	CommandFileRead    = "read"
	CommandFilePartial = "partial"
	CommandFileUnknown = "unknown"
)

// The kinds of a Make target.
const (
	MakePhony   = "phony"
	MakeFile    = "file"
	MakePattern = "pattern"
)

// Command is one declared command. File and Line place the declaration. Entry
// is the file the tool is started on, and Dir is where the command runs.
// NameUnknown, DirUnknown and KindUnknown hold the reason a value was not read.
type Command struct {
	Tool        string `json:"tool"`
	Name        string `json:"name,omitempty"`
	NameUnknown string `json:"name_unknown,omitempty"`
	// Aliases are the other names go-task runs a task by.
	Aliases     []string `json:"aliases,omitempty"`
	Entry       string   `json:"entry"`
	File        string   `json:"file"`
	Line        int      `json:"line"`
	Namespace   string   `json:"namespace,omitempty"`
	Dir         string   `json:"dir,omitempty"`
	DirUnknown  string   `json:"dir_unknown,omitempty"`
	Kind        string   `json:"kind,omitempty"`
	KindUnknown string   `json:"kind_unknown,omitempty"`
	Callable    bool     `json:"callable"`
}

// CommandGap is why a file's command list may be incomplete.
type CommandGap struct {
	File   string `json:"file"`
	Line   int    `json:"line,omitempty"`
	Reason string `json:"reason"`
}

// CommandInclude is one Taskfile include that was read.
type CommandInclude struct {
	File       string `json:"file"`
	Line       int    `json:"line"`
	Namespace  string `json:"namespace,omitempty"`
	Target     string `json:"target"`
	Dir        string `json:"dir,omitempty"`
	DirUnknown string `json:"dir_unknown,omitempty"`
}

// CommandFile is one file a tool is started on.
type CommandFile struct {
	Path string `json:"path"`
	Tool string `json:"tool"`
	// Vendored is true for a file under a directory named vendor.
	Vendored bool             `json:"vendored,omitempty"`
	Status   string           `json:"status"`
	Gaps     []CommandGap     `json:"gaps"`
	Includes []CommandInclude `json:"includes"`
	// absent holds the names an optional include that is not in the tree could
	// declare. One ending in ":" or empty is a prefix.
	absent []string
	// phonyGlobs are the glob words of .PHONY lines, and openPhony says a
	// .PHONY line holds a word that could be any name.
	phonyGlobs []string
	openPhony  bool
}

// UnreadCommandFile is a file that may declare commands and was not read as
// an entry: another tool's file, a shadowed file or a Make fragment that no
// read Makefile includes.
type UnreadCommandFile struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
}

// CommandsReport lists the commands a tree declares.
type CommandsReport struct {
	KindsRead []string            `json:"kinds_read"`
	Files     []CommandFile       `json:"files"`
	Commands  []Command           `json:"commands"`
	NotRead   []UnreadCommandFile `json:"not_read"`
	FilesRead int                 `json:"files_read"`
	Skipped   []TreeSkip          `json:"skipped"`
	// tasks are the read task definitions, for ChangedTasks.
	tasks []taskBody
}

// taskfileNames is go-task's search order for the Taskfile of a directory.
var taskfileNames = []string{
	"Taskfile.yml", "taskfile.yml", "Taskfile.yaml", "taskfile.yaml",
	"Taskfile.dist.yml", "taskfile.dist.yml", "Taskfile.dist.yaml", "taskfile.dist.yaml",
}

// makefileNames is GNU make's search order.
var makefileNames = []string{"GNUmakefile", "makefile", "Makefile"}

var unreadCommandKinds = map[string]string{
	"justfile": "just", "Justfile": "just", ".justfile": "just", "Rakefile": "rake", "Procfile": "procfile",
	"tox.ini": "tox", "noxfile.py": "nox", "deno.json": "deno", "deno.jsonc": "deno", "composer.json": "composer",
	"magefile.go": "mage",
}

const notCommandFile = "not-a-command-file"

// commandSource reads the listed files of one tree.
type commandSource struct {
	ctx    context.Context
	fsys   fs.FS
	listed map[string]bool
	// failed holds why the scan did not read a file.
	failed   map[string]string
	data     map[string][]byte
	maxBytes int64
	left     int64
	used     map[string]bool
	// tasks are the task definitions of every read Taskfile.
	tasks []taskBody
}

// read returns a listed regular file's bytes, or the reason it was not read.
func (s *commandSource) read(name string) ([]byte, string) {
	if src, ok := s.data[name]; ok {
		s.used[name] = true
		return src, ""
	}
	if reason, ok := s.failed[name]; ok {
		return nil, reason
	}
	if !s.listed[name] {
		return nil, "not-in-tree"
	}
	if s.ctx.Err() != nil {
		return nil, "time-limit"
	}
	file, err := s.fsys.Open(name)
	if err != nil {
		return nil, "unreadable"
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, "unreadable"
	}
	limit := min(s.maxBytes, s.left)
	src, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, "unreadable"
	}
	if int64(len(src)) > limit {
		return nil, "size-limit"
	}
	s.left -= int64(len(src))
	s.data[name], s.used[name] = src, true
	return src, ""
}

// first returns the first of names that dir holds.
func (s *commandSource) first(dir string, names []string) string {
	for _, name := range names {
		if candidate := path.Join(dir, name); s.listed[candidate] {
			return candidate
		}
	}
	return ""
}

// ReadCommands lists the commands declared by package.json scripts, Taskfiles
// and Makefiles in a bounded tree. It runs nothing and returns no command
// text. Installed packages under node_modules are not declarations of the
// tree. The tree uses the same inventory, time and data bounds as ReadTree.
func ReadCommands(ctx context.Context, fsys fs.FS, opts TreeOptions) CommandsReport {
	report, _ := readCommandTree(ctx, fsys, opts, nil)
	return report
}

// readCommandTree is ReadCommands, keeping the bytes of the files also names.
func readCommandTree(ctx context.Context, fsys fs.FS, opts TreeOptions, also func(string) bool) (CommandsReport, *commandSource) {
	if ctx == nil {
		ctx = context.Background()
	}
	opts = opts.limits()
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	skipFile := func(name string) string {
		base := path.Base(name)
		if !installedPath(name) && (base == "package.json" || slices.Contains(taskfileNames, base) ||
			slices.Contains(makefileNames, base) || makeFragment(base)) || also != nil && also(name) {
			return ""
		}
		return notCommandFile
	}
	scanned := scanTree(ctx, fsys, opts, skipFile, func() (treeReader[[]byte], func(), error) {
		return func(_ context.Context, file lang.File) (*[]byte, string) {
			src := bytes.Clone(file.Src)
			return &src, ""
		}, func() {}, nil
	})
	report := CommandsReport{
		KindsRead: []string{ToolMake, ToolNPM, ToolTask}, Files: []CommandFile{}, Commands: []Command{},
		NotRead: []UnreadCommandFile{}, Skipped: []TreeSkip{},
	}
	source := &commandSource{
		ctx: ctx, fsys: fsys, listed: map[string]bool{}, failed: map[string]string{}, data: map[string][]byte{}, used: map[string]bool{},
		maxBytes: opts.MaxFileBytes, left: opts.MaxBytes,
	}
	for _, file := range scanned.files {
		source.listed[file.path] = true
		if file.result != nil {
			source.data[file.path] = *file.result
			source.left -= int64(len(*file.result))
		} else if file.reason != notCommandFile {
			source.failed[file.path] = file.reason
		}
	}
	for _, skip := range scanned.skipped {
		if skip.Reason != notCommandFile {
			report.Skipped = append(report.Skipped, skip)
		}
	}

	var fragments []string
	for _, file := range scanned.files {
		name, base, dir := file.path, path.Base(file.path), path.Dir(file.path)
		if installedPath(name) {
			continue
		}
		if kind := unreadCommandKinds[base]; kind != "" {
			report.NotRead = append(report.NotRead, UnreadCommandFile{Kind: kind, Path: name})
		}
		var tool string
		switch {
		case base == "package.json":
			tool = ToolNPM
		case slices.Contains(taskfileNames, base):
			tool = ToolTask
		case slices.Contains(makefileNames, base):
			tool = ToolMake
		case makeFragment(base):
			fragments = append(fragments, name)
			continue
		default:
			continue
		}
		if tool == ToolTask && source.first(dir, taskfileNames) != name ||
			tool == ToolMake && source.first(dir, makefileNames) != name {
			report.NotRead = append(report.NotRead, UnreadCommandFile{Kind: "shadowed-" + tool, Path: name})
			continue
		}
		entry := CommandFile{Path: name, Tool: tool, Vendored: slices.Contains(strings.Split(dir, "/"), "vendor"), Status: CommandFileRead, Gaps: []CommandGap{}, Includes: []CommandInclude{}}
		var commands []Command
		src, reason := source.read(name)
		switch {
		case reason != "":
		case tool == ToolNPM:
			commands, reason = readNPMCommands(&entry, src)
		case tool == ToolTask:
			commands, reason = readTaskCommands(source, &entry, src)
		default:
			commands = readMakeCommands(source, &entry, src)
		}
		if reason != "" {
			entry.Status, entry.Gaps = CommandFileUnknown, []CommandGap{{File: name, Reason: reason}}
			commands = nil
		} else if len(entry.Gaps) != 0 {
			entry.Status = CommandFilePartial
		}
		slices.SortFunc(entry.Gaps, func(a, b CommandGap) int {
			return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Reason, b.Reason))
		})
		entry.Gaps = slices.Compact(entry.Gaps)
		slices.SortFunc(entry.Includes, func(a, b CommandInclude) int {
			return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Namespace, b.Namespace))
		})
		report.Files = append(report.Files, entry)
		report.Commands = append(report.Commands, commands...)
	}
	for _, name := range fragments {
		if !source.used[name] {
			report.NotRead = append(report.NotRead, UnreadCommandFile{Kind: "make-fragment", Path: name})
		}
	}
	report.FilesRead = len(source.used)
	slices.SortFunc(report.NotRead, func(a, b UnreadCommandFile) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Kind, b.Kind))
	})
	slices.SortFunc(report.Commands, func(a, b Command) int {
		return cmp.Or(cmp.Compare(a.Entry, b.Entry), cmp.Compare(a.Name, b.Name), cmp.Compare(a.File, b.File),
			cmp.Compare(a.Line, b.Line), cmp.Compare(a.Namespace, b.Namespace))
	})
	source.ctx = context.WithoutCancel(ctx)
	report.tasks = source.tasks
	return report, source
}

func installedPath(name string) bool {
	return slices.Contains(strings.Split(path.Dir(name), "/"), "node_modules")
}

func makeFragment(base string) bool {
	return strings.HasSuffix(base, ".mk") || strings.HasSuffix(base, ".make")
}

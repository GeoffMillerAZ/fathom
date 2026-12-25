package view

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	// workflowRoot and actionRoot stand for the two folders a step can name.
	workflowRoot = "./__workspace__"
	actionRoot   = "./__action__"
)

var (
	workspaceVar = regexp.MustCompile(`\$\{\{\s*github\.workspace\s*\}\}|\$\{GITHUB_WORKSPACE\}|\$GITHUB_WORKSPACE\b`)
	actionVar    = regexp.MustCompile(`\$\{\{\s*github\.action_path\s*\}\}|\$\{GITHUB_ACTION_PATH\}|\$GITHUB_ACTION_PATH\b`)
	hereWord     = regexp.MustCompile(`^<<(-?)\s*\\?["']?([A-Za-z_]\w*)`)
	// quietCommands write no file but through a redirect.
	quietCommands = []string{"echo", "printf", "cd", "pushd", "popd", "test", "[", "[[", "pwd", "ls", "cat", "grep",
		"date", "true", "false", ":", "exit", "sleep", "export", "set", "shopt", "which", "chmod", "mkdir", "uname",
		"whoami", "id", "head", "tail", "wc", "for", "case"}
	shellKeywords = []string{"if", "then", "elif", "else", "fi", "do", "done", "while", "until", "esac", "{", "}", "!"}
)

// isWorkflowName reports a path that may hold a workflow or a composite action.
func isWorkflowName(name string) bool {
	switch base := path.Base(name); {
	case base == "action.yml" || base == "action.yaml":
		return true
	case path.Ext(base) != ".yml" && path.Ext(base) != ".yaml":
		return false
	}
	dir := path.Dir(name)
	return dir == ".github/workflows" || strings.HasSuffix(dir, "/.github/workflows")
}

// workflowJob is what the steps before this one did to the tree of a job.
type workflowJob struct {
	checkedOut, moved, fetched bool
	// written are the base names an earlier command writes. mentioned is
	// each earlier command text.
	written   map[string]bool
	mentioned []string
}

// workflowRunSites reads the scripts that the run steps of a workflow or a
// composite action call. A call whose file cannot be told is unknown.
func workflowRunSites(file FileResult, byPath map[string][]FileResult, out []Link) []Link {
	// A skipped file is listed as such. One whose facts are incomplete is
	// still read here, because the steps come from its own bytes.
	if file.Src == nil || file.Result.Skipped != "" || !isWorkflowName(file.Path) {
		return out
	}
	add := func(key string, line int, reason string) *Link {
		out = append(out, Link{Family: "github-actions", Edge: "runs", From: LinkEnd{Path: file.Path, Key: key},
			Strategy: "repo-root", Line: line, Status: "unknown", Reason: reason})
		return &out[len(out)-1]
	}
	var doc yaml.Node
	switch {
	case yaml.Unmarshal(file.Src, &doc) != nil:
		add("", 0, "parse-error")
		return out
	case len(doc.Content) == 0:
		return out
	}
	root := doc.Content[0]
	base := path.Base(file.Path)
	composite := base == "action.yml" || base == "action.yaml"
	// steps reads one job.
	steps := func(key, dir, shell string, windows bool, list *yaml.Node) {
		if list == nil || list.Kind != yaml.SequenceNode {
			return
		}
		job := workflowJob{written: map[string]bool{}}
		for _, step := range list.Content {
			if uses := yamlScalar(step, "uses"); uses != "" {
				job.uses(uses, yamlValue(step, "with"))
				continue
			}
			run := yamlValue(step, "run")
			if run == nil || run.Kind != yaml.ScalarNode {
				continue
			}
			stepDir, stepShell := dir, shell
			if d := yamlScalar(step, "working-directory"); d != "" {
				stepDir = d
			}
			if s := yamlScalar(step, "shell"); s != "" {
				stepShell = s
			}
			program := ""
			if fields := strings.Fields(stepShell); len(fields) > 0 {
				program = path.Base(fields[0])
			}
			read := program == "bash" || program == "sh" || stepShell == "" && !windows && !composite
			quoted := false
			shellLines(run, true, func(text string, line int, sites []runSite) {
				// A line may make a file and run it.
				job.ran(text, sites)
				for _, s := range sites {
					link := add(key, line, "")
					switch {
					case !read:
						link.Reason = "not-read"
					case quoted:
						link.Reason = "computed-path"
					case s.reason != "":
						link.Reason = s.reason
					default:
						workflowTarget(link, file.Path, stepDir, s.target, composite, root, &job, byPath)
					}
				}
				// A script may make any file for the commands after it.
				job.fetched = job.fetched || len(sites) > 0
				quoted = quoted != openQuote(text)
			})
		}
	}
	if composite {
		runs := yamlValue(root, "runs")
		if yamlScalar(runs, "using") == "composite" {
			steps("", "", "", false, yamlValue(runs, "steps"))
		}
		return out
	}
	defaults := func(node *yaml.Node, dir, shell string) (string, string) {
		run := yamlValue(yamlValue(node, "defaults"), "run")
		if d := yamlScalar(run, "working-directory"); d != "" {
			dir = d
		}
		if s := yamlScalar(run, "shell"); s != "" {
			shell = s
		}
		return dir, shell
	}
	dir, shell := defaults(root, "", "")
	jobs := yamlValue(root, "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return out
	}
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		name, job := jobs.Content[i].Value, jobs.Content[i+1]
		jobDir, jobShell := defaults(job, dir, shell)
		key := ""
		for _, s := range file.Result.Symbols {
			if s.Kind == "GHAJob" && s.Name == name {
				key = s.Key
			}
		}
		steps(key, jobDir, jobShell, windowsRunner(job), yamlValue(job, "steps"))
	}
	return out
}

// workflowTarget resolves one literal script of a step that runs in dir.
func workflowTarget(link *Link, name, dir, target string, composite bool, root *yaml.Node, job *workflowJob, byPath map[string][]FileResult) {
	s := runSite{edge: "runs", target: target}
	inAction := false
	if rest, ok := strings.CutPrefix(target, actionRoot+"/"); ok {
		if !composite {
			link.Reason = "needs-render"
			return
		}
		inAction = true
		link.Strategy, s.target = "action-metadata", path.Join(path.Dir(name), rest)
	} else if rest, ok := strings.CutPrefix(target, workflowRoot+"/"); ok {
		s.target = rest
	} else {
		dir = workspaceVar.ReplaceAllLiteralString(dir, ".")
		if actionVar.MatchString(dir) && composite {
			inAction = true
			dir = actionVar.ReplaceAllLiteralString(dir, path.Dir(name))
		}
		if r := wordReason(dir, false); r != "" {
			link.Reason = r
			return
		}
		s.dir = dir
	}
	// An action outside .github runs in the tree of its caller.
	own := !composite && !nestedWorkflowTree(name) || composite && strings.HasPrefix(name, ".github/")
	switch {
	case !inAction && job.moved:
		link.Reason = "working-directory-not-known"
		return
	case !inAction && !own:
		link.Reason = "working-directory-not-known"
		return
	}
	found, reason := runTarget("github-actions", s, ".", byPath)
	if job.written[path.Base(s.target)] {
		link.Reason = "runtime-path"
		return
	}
	if reason == "" {
		link.Status, link.Reason, link.To = "linked", "", &LinkEnd{Path: found}
		return
	}
	link.Reason = reason
	// A rename is stated only where nothing may have made or moved the file.
	present := inAction || !composite && job.checkedOut && !reusable(root)
	mentioned := slices.ContainsFunc(job.mentioned, func(text string) bool { return strings.Contains(text, path.Base(s.target)) })
	if present && !mentioned && !job.fetched && scriptSuffix(found) {
		link.missingIfAbsent(byPath, found)
	}
}

// uses records what an action step did to the tree of its job.
func (j *workflowJob) uses(uses string, with *yaml.Node) {
	if with != nil && with.Kind == yaml.MappingNode {
		for i := 1; i < len(with.Content); i += 2 {
			j.mentioned = append(j.mentioned, with.Content[i].Value)
		}
	}
	name, _, _ := strings.Cut(uses, "@")
	switch {
	case name == "actions/checkout":
		if p := yamlScalar(with, "path"); p != "" && path.Clean(p) != "." {
			j.moved = true
		} else if yamlScalar(with, "repository") != "" || yamlScalar(with, "ref") != "" {
			j.fetched = true
		} else {
			j.checkedOut = true
		}
	case !strings.HasPrefix(name, "actions/setup-"):
		j.fetched = true
	}
}

// ran records what one command line may have made.
func (j *workflowJob) ran(text string, sites []runSite) {
	words := shellWords(text)
	command := ""
	for i, w := range words {
		switch {
		case w.sep:
			command = ""
			continue
		case w.redirect:
			if i+1 < len(words) {
				j.written[path.Base(words[i+1].text)] = true
			}
		case command == "":
			command = w.text
		case slices.Contains([]string{"-o", "-O", "--output"}, words[i-1].text), command == "tee",
			// The last argument of a copy is the file it makes.
			(command == "cp" || command == "mv" || command == "ln") && (i+1 == len(words) || words[i+1].sep):
			j.written[path.Base(w.text)] = true
		}
	}
	// A command not known to write nothing may make any file.
	j.fetched = j.fetched || !quietLine(text, sites)
	// A script call names its file without making it.
	if len(sites) == 0 {
		j.mentioned = append(j.mentioned, text)
	}
}

// quietLine reports that the only files a line can write are the ones it
// names in a redirect. The script it calls itself is not counted.
func quietLine(text string, sites []runSite) bool {
	plain := strings.ReplaceAll(text, "$((", "")
	docs, unread := hereDocuments(text)
	if len(sites) > 1 || len(docs) > 0 || unread || strings.Contains(plain, "`") ||
		strings.Contains(plain, "$(") || strings.Contains(plain, "<(") || strings.Contains(plain, ">(") {
		return false
	}
	var command []string
	redirect := false
	quiet := func() bool {
		for len(command) > 0 && (slices.Contains(shellKeywords, command[0]) || strings.Index(command[0], "=") > 0) {
			command = command[1:]
		}
		if len(command) == 0 || slices.Contains(quietCommands, command[0]) {
			return true
		}
		_, called, _ := classifyCommand(slices.Clone(command), false)
		return called
	}
	for _, w := range shellWords(text) {
		switch {
		case w.sep:
			if !quiet() {
				return false
			}
			command, redirect = command[:0], false
		case w.redirect:
			redirect = true
		case redirect:
			redirect = false
			name := strings.TrimPrefix(strings.TrimPrefix(w.text, "$"), "{")
			if wordReason(w.text, false) != "" && !strings.HasPrefix(name, "GITHUB_") {
				return false
			}
		default:
			command = append(command, w.text)
		}
	}
	return quiet()
}

type hereDocument struct {
	end  string
	tabs bool
}

// hereDocuments lists the here-documents a line opens, outside quotes and
// arithmetic. unread reports one whose end word is not literal.
func hereDocuments(line string) (docs []hereDocument, unread bool) {
	quote := byte(0)
	// open holds the quote around each parenthesis.
	var open []byte
	for i := 0; i < len(line); i++ {
		rest := line[i:]
		switch c := line[i]; {
		case c == '\\' && quote != '\'':
			i++
		case quote == '\'':
			if c == quote {
				quote = 0
			}
		case strings.HasPrefix(rest, "$((") || quote == 0 && strings.HasPrefix(rest, "(("):
			end := strings.Index(rest, "))")
			if end < 0 {
				return docs, unread
			}
			i += end + 1
		case strings.HasPrefix(rest, "$("):
			open, quote = append(open, quote), 0
			i++
		case quote == '"':
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			open = append(open, 0)
		case c == ')' && len(open) > 0:
			quote, open = open[len(open)-1], open[:len(open)-1]
		case c == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t'):
			return docs, unread
		case strings.HasPrefix(rest, "<<<"):
			i += 2
		case strings.HasPrefix(rest, "<<"):
			if m := hereWord.FindStringSubmatch(rest); m != nil {
				docs = append(docs, hereDocument{end: m[2], tabs: m[1] == "-"})
			} else {
				unread = true
			}
			i++
		}
	}
	return docs, unread
}

// openQuote reports that a line opens or closes a quote that another line
// pairs with.
func openQuote(line string) bool {
	quote := byte(0)
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case c == '\\' && quote != '\'':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t'):
			return false
		}
	}
	return quote != 0
}

// windowsRunner reports that the default shell of a job may not be a POSIX
// one.
func windowsRunner(job *yaml.Node) bool {
	runs, err := yaml.Marshal(yamlValue(job, "runs-on"))
	if err != nil {
		return true
	}
	text := strings.ToLower(string(runs))
	if !strings.Contains(text, "${{") {
		return strings.Contains(text, "windows")
	}
	strategy := yamlValue(job, "strategy")
	matrix, err := yaml.Marshal(yamlValue(strategy, "matrix"))
	return err != nil || !strings.Contains(text, "matrix.") || strings.Contains(string(matrix), "${{") ||
		strings.Contains(strings.ToLower(string(matrix)), "windows")
}

// reusable reports a workflow that other workflows may run.
func reusable(root *yaml.Node) bool {
	on := yamlValue(root, "on")
	if on == nil {
		return false
	}
	if on.Kind == yaml.ScalarNode {
		return on.Value == "workflow_call"
	}
	// A reusable workflow checks out the repository of its caller, whatever
	// else also starts it.
	if on.Kind == yaml.MappingNode {
		return yamlValue(on, "workflow_call") != nil
	}
	return slices.ContainsFunc(on.Content, func(n *yaml.Node) bool { return n.Value == "workflow_call" })
}

func yamlScalar(node *yaml.Node, key string) string {
	if v := yamlValue(node, key); v != nil && v.Kind == yaml.ScalarNode {
		return v.Value
	}
	return ""
}

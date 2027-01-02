package main

import (
	_ "crypto/sha256"
	_ "crypto/sha512"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/distribution/reference"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"github.com/moby/buildkit/frontend/dockerfile/shell"
)

type exactRow struct {
	Kind, Stage, Key, Value string
	PublicTo, Raw, Strategy string
	Line                    int
}

type exactProjection struct {
	Parsed       bool
	RejectReason string
	Rows         []exactRow
}

type exactScope struct {
	args map[string]string
	env  map[string]*string
}

func newScope() exactScope {
	return exactScope{args: map[string]string{}, env: map[string]*string{}}
}

func (p *exactProjection) add(kind, stage, key, value string, line int) {
	p.Rows = append(p.Rows, exactRow{Kind: kind, Stage: stage, Key: key, Value: value, Line: line})
}

func (p *exactProjection) link(stage, key, target, to string, line int) {
	p.Rows = append(p.Rows, exactRow{
		Kind: "reference", Stage: stage, Key: key, Value: target, PublicTo: to, Line: line,
	})
}

func exactDockerfile(src []byte) exactProjection {
	out := exactProjection{Rows: []exactRow{}}
	ast, err := parser.Parse(strings.NewReader(string(src)))
	if err != nil {
		out.RejectReason = "parser"
		return out
	}
	stages, globalArgs, err := instructions.Parse(ast.AST, nil)
	if err != nil || len(stages) == 0 {
		out.RejectReason = "instruction"
		return out
	}
	out.Parsed = true
	spellings := stageSpellings(ast.AST)
	globals := newScope()
	lex := shell.NewLex(ast.EscapeToken)
	for _, command := range globalArgs {
		for _, arg := range command.Args {
			out.arg(lex, "", globals, exactScope{}, arg, command.Location()[0].Start.Line)
		}
	}

	lines := strings.Split(string(src), "\n")
	fetches := 0
	aliases := map[string]int{}
	scopes := make([]exactScope, 0, len(stages))
	for i, stage := range stages {
		identity := strconv.Itoa(i)
		line := stage.Location[0].Start.Line
		scope := newScope()
		out.add("fact", identity, "docker.stage.index", identity, line)
		if stage.Name != "" {
			out.add("fact", identity, "docker.stage.alias", stage.Name, line)
		}
		base, valueClass := exactWord(lex, globals, stage.BaseName)
		if valueClass == "expression" {
			out.image(identity, "", "unknown", valueClass, line)
			out.add("unknown", identity, "docker.from", "build-arg-value", line)
		} else if parent, ok := aliases[strings.ToLower(base)]; ok {
			if parent < 0 {
				out.image(identity, "", "unknown", "unknown", line)
				out.add("unknown", identity, "docker.from", "ambiguous-stage", line)
			} else {
				out.image(identity, "", "none", valueClass, line)
				out.link(identity, "docker.from_stage", strconv.Itoa(parent), spellings[parent], line)
				for k, v := range scopes[parent].args {
					scope.args[k] = v
				}
				for k, v := range scopes[parent].env {
					scope.env[k] = v
				}
			}
		} else if base == "scratch" {
			out.image(identity, "", "none", valueClass, line)
		} else {
			out.image(identity, base, "", valueClass, line)
			if _, err := reference.Parse(base); err == nil {
				out.link(identity, "docker.base_image", stage.BaseName, stage.BaseName, line)
			}
		}
		scopes = append(scopes, scope)
		customShell := false
		for _, command := range stage.Commands {
			line := command.Location()[0].Start.Line
			switch cmd := command.(type) {
			case *instructions.CopyCommand:
				if cmd.From != "" {
					out.source(i, aliases, spellings, line, "docker.copy_from", cmd.From)
				}
			case *instructions.ShellCommand:
				customShell = true
			case *instructions.RunCommand:
				fetches = out.run(identity, cmd, lines, customShell, fetches)
				for _, mount := range instructions.GetMounts(cmd) {
					if mount.From != "" {
						out.source(i, aliases, spellings, line, "docker.mount_from", mount.From)
					}
				}
			case *instructions.ArgCommand:
				for _, arg := range cmd.Args {
					out.arg(lex, identity, scope, globals, arg, line)
				}
			case *instructions.EnvCommand:
				pending := map[string]*string{}
				for _, env := range cmd.Env {
					value, class := exactWord(lex, scope, env.Value)
					key := "docker.env." + env.Key
					out.add("fact", identity, key+".value_class", class, line)
					if class == "expression" {
						out.add("unknown", identity, key, "value-unavailable", line)
						pending[env.Key] = nil
					} else {
						pending[env.Key] = &value
					}
				}
				for key, value := range pending {
					scope.env[key] = value
				}
			case *instructions.OnbuildCommand:
				out.add("unknown", identity, "docker.onbuild", "deferred-instruction", line)
			}
		}
		if stage.Name != "" {
			if _, exists := aliases[stage.Name]; exists {
				aliases[stage.Name] = -1
				out.add("unknown", identity, "docker.from", "ambiguous-stage", stage.Location[0].Start.Line)
			} else {
				aliases[stage.Name] = i
			}
		}
	}
	out.heredocs(ast.AST)
	var directives parser.DirectiveParser
	parsed, err := directives.ParseAll([]byte(strings.TrimPrefix(string(src), "\ufeff")))
	if err == nil {
		for _, directive := range parsed {
			if directive.Name == "syntax" {
				out.add("unknown", "", "docker.frontend", "explicit-frontend", directive.Location[0].Start.Line)
			}
		}
	}
	sort.Slice(out.Rows, func(i, j int) bool {
		a, b := out.Rows[i], out.Rows[j]
		switch {
		case a.Line != b.Line:
			return a.Line < b.Line
		case a.Stage != b.Stage:
			return a.Stage < b.Stage
		case a.Kind != b.Kind:
			return a.Kind < b.Kind
		case a.Key != b.Key:
			return a.Key < b.Key
		default:
			return a.Value < b.Value
		}
	})
	return out
}

// stageSpellings reads the written aliases from the native parser AST.
// Repeated display names have ordinal identities in the door contract.
func stageSpellings(root *parser.Node) []string {
	var names []string
	counts := map[string]int{}
	for _, node := range root.Children {
		if !strings.EqualFold(node.Value, "from") || node.Next == nil {
			continue
		}
		token := node.Next
		name := token.Value
		if token.Next != nil && token.Next.Next != nil {
			name = token.Next.Next.Value
		}
		names = append(names, name)
		counts[name]++
	}
	for i, name := range names {
		if counts[name] > 1 {
			names[i] = "stage[" + strconv.Itoa(i) + "]"
		}
	}
	return names
}

func (p *exactProjection) image(stage, raw, specialPin, class string, line int) {
	registry, repo, tag, digest, pin := "", "", "", "", specialPin
	if pin == "" {
		ref, err := reference.Parse(raw)
		if err != nil {
			pin, class = "unknown", "unknown"
			p.add("unknown", stage, "docker.from", "invalid-image-reference", line)
		} else if named, ok := ref.(reference.Named); ok {
			repo = named.Name()
			if first, path, slash := strings.Cut(repo, "/"); slash && (first == "localhost" ||
				strings.ContainsAny(first, ".:") || first != strings.ToLower(first)) {
				registry, repo = first, path
			}
			pin = "untagged"
			if tagged, ok := ref.(reference.Tagged); ok {
				tag, pin = tagged.Tag(), "tag"
			}
			if canonical, ok := ref.(reference.Digested); ok {
				digest, pin = canonical.Digest().String(), "digest"
			}
		}
	}
	for key, value := range map[string]string{
		"registry": registry, "repository": repo, "tag": tag, "digest": digest,
		"pin_class": pin, "value_class": class,
	} {
		p.add("fact", stage, "image."+key, value, line)
	}
}

func (p *exactProjection) source(i int, aliases map[string]int, spellings []string, line int, edge, raw string) {
	stage := strconv.Itoa(i)
	if strings.Contains(raw, "$") {
		p.add("unknown", stage, edge, "expression", line)
		return
	}
	parent, ok := aliases[strings.ToLower(raw)]
	if n, err := strconv.Atoi(raw); err == nil {
		parent, ok = n, true
	}
	if ok && parent < 0 {
		p.add("unknown", stage, edge, "ambiguous-stage", line)
	} else if ok && parent < i {
		p.link(stage, edge, strconv.Itoa(parent), spellings[parent], line)
	} else {
		p.add("unknown", stage, edge, "stage-image-or-context", line)
	}
}

func (p *exactProjection) arg(lex *shell.Lex, stage string, scope, globals exactScope, arg instructions.KeyValuePairOptional, line int) {
	value, ok := scope.args[arg.Key]
	class := "defaulted"
	switch {
	case arg.Value != nil:
		value, class = exactWord(lex, scope, *arg.Value)
		if class == "literal" {
			class = "defaulted"
		}
	case !ok:
		if value, ok = globals.args[arg.Key]; !ok {
			class = "unknown"
		}
	}
	key := "docker.arg." + arg.Key
	p.add("fact", stage, key+".value_class", class, line)
	if class == "unknown" || class == "expression" {
		p.add("unknown", stage, key, "value-unavailable", line)
		delete(scope.args, arg.Key)
	} else {
		scope.args[arg.Key] = value
	}
}

// exactWord uses the native lexer and the contract's withholding rule for
// credential-shaped inputs. A matched binding provides source-default truth.
func exactWord(lex *shell.Lex, scope exactScope, word string) (string, string) {
	var data []string
	for k, v := range scope.env {
		if v != nil && !withheldName(k) {
			data = append(data, k+"="+*v)
		}
	}
	for k, v := range scope.args {
		if _, ok := scope.env[k]; !ok && !withheldName(k) {
			data = append(data, k+"="+v)
		}
	}
	res, err := lex.ProcessWordWithMatches(word, shell.EnvsFromSlice(data))
	if err != nil || len(res.Unmatched) != 0 {
		return "", "expression"
	}
	if len(res.Matched) != 0 {
		return res.Result, "defaulted"
	}
	return res.Result, "literal"
}

func withheldName(key string) bool {
	key = strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.ToLower(key))
	for _, suffix := range []string{"password", "passwd", "secret", "token", "apikey", "privatekey", "credential"} {
		if strings.Contains(key, suffix) {
			return true
		}
	}
	return false
}

func (p *exactProjection) heredocs(root *parser.Node) {
	stage := -1
	for _, node := range root.Children {
		switch strings.ToLower(node.Value) {
		case "from":
			stage++
		case "onbuild":
			continue
		}
		if len(node.Heredocs) == 0 {
			continue
		}
		start := node.EndLine + 1
		for _, doc := range node.Heredocs {
			start -= strings.Count(doc.Content, "\n") + 1
		}
		for i, doc := range node.Heredocs {
			end := start + strings.Count(doc.Content, "\n") - 1
			key := "docker.heredoc." + strconv.Itoa(i) + "."
			owner := ""
			if stage >= 0 {
				owner = strconv.Itoa(stage)
			}
			p.add("fact", owner, key+"name", doc.Name, node.StartLine)
			p.add("fact", owner, key+"instruction", strings.ToLower(node.Value), node.StartLine)
			p.add("fact", owner, key+"start_line", strconv.Itoa(start), node.StartLine)
			p.add("fact", owner, key+"end_line", strconv.Itoa(end), node.StartLine)
			p.add("fact", owner, key+"strip_tabs", strconv.FormatBool(doc.Chomp), node.StartLine)
			p.add("fact", owner, key+"expand", strconv.FormatBool(doc.Expand), node.StartLine)
			start = end + 2
		}
	}
}

func writeExact(name string) error {
	src, err := os.ReadFile(name)
	if err != nil {
		return fmt.Errorf("read input: %w", err)
	}
	return json.NewEncoder(os.Stdout).Encode(exactDockerfile(src))
}

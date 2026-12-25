package deps

import (
	"bufio"
	"errors"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

const (
	maxDockerIgnorePatterns = 4096
	maxDockerContextVisits  = 65536
)

type dockerPattern struct {
	expression *regexp.Regexp
	include    bool
}

const dockerClassChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_.-"

var errDockerPattern = errors.New("unsupported Docker path pattern")

func compileDockerPattern(raw string) (dockerPattern, error) {
	raw = strings.TrimSpace(raw)
	pattern := dockerPattern{include: strings.HasPrefix(raw, "!")}
	if pattern.include {
		raw = strings.TrimSpace(raw[1:])
	}
	// Escaped characters may change directory traversal. Disclose them
	// instead of applying a partial ignore list.
	if raw == "" || strings.ContainsAny(raw, "\\\x00") {
		return pattern, errDockerPattern
	}
	raw = strings.TrimPrefix(path.Clean(raw), "/")
	if raw == "." || raw == "" {
		return pattern, nil
	}
	var expr strings.Builder
	expr.WriteByte('^')
	for raw != "" {
		switch {
		case strings.HasPrefix(raw, "**/"):
			expr.WriteString("(?:.*/)?")
			raw = raw[3:]
		case strings.HasPrefix(raw, "**"):
			expr.WriteString(".*")
			raw = raw[2:]
		case raw[0] == '*':
			expr.WriteString("[^/]*")
			raw = raw[1:]
		case raw[0] == '?':
			expr.WriteString("[^/]")
			raw = raw[1:]
		case raw[0] == '[':
			// Only a class of plain characters reads the same here and in
			// Docker. A reversed range fails at Compile.
			end := strings.IndexByte(raw, ']')
			if end < 2 || strings.Trim(raw[1:end], dockerClassChars) != "" {
				return pattern, errDockerPattern
			}
			expr.WriteString(raw[:end+1])
			raw = raw[end+1:]
		default:
			n := strings.IndexAny(raw, "*?[")
			if n < 0 {
				n = len(raw)
			}
			expr.WriteString(regexp.QuoteMeta(raw[:n]))
			raw = raw[n:]
		}
	}
	expr.WriteByte('$')
	re, err := regexp.Compile(expr.String())
	pattern.expression = re
	return pattern, err
}

func dockerIgnored(patterns []dockerPattern, name string) (ignored bool) {
	for _, pattern := range patterns {
		if pattern.expression == nil {
			continue
		}
		for candidate := name; candidate != "."; candidate = path.Dir(candidate) {
			if pattern.expression.MatchString(candidate) {
				ignored = !pattern.include
				break
			}
		}
	}
	return ignored
}

func (d *dockerRead) readIgnore() {
	specific := d.out.Path + ".dockerignore"
	if d.ignoreFile(specific) {
		return
	}
	if d.base != "" {
		d.ignoreFile(path.Join(d.base, ".dockerignore"))
	} else if path.Dir(d.out.Path) == "." {
		d.ignoreFile(".dockerignore")
	}
}

// A Dockerfile-specific ignore file takes precedence, including when it is
// empty. An uninspectable specific file also prevents using the default.
func (d *dockerRead) ignoreFile(name string) bool {
	info, err := d.repo.Stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err == nil && info.Mode().IsRegular() {
		d.edge(KindConfigRef, name, name, ResolvedFile, "", 0)
	}
	src, code := readSource(d.repo, name)
	if code != "" {
		d.unknown(code, name, 0, DecideConfigFile)
		d.blocked = true
		return true
	}
	scan := bufio.NewScanner(strings.NewReader(strings.TrimPrefix(string(src), "\ufeff")))
	for scan.Scan() {
		line := scan.Text()
		if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" {
			continue
		}
		pattern, err := compileDockerPattern(line)
		if err != nil || len(d.ignore) >= maxDockerIgnorePatterns {
			code := UnknownUnsupportedConstruct
			if err == nil {
				code = UnknownReadLimit
			}
			d.unknown(code, name, 0, DecideConfigFile)
			d.blocked = true
			return true
		}
		d.ignore = append(d.ignore, pattern)
	}
	if scan.Err() != nil {
		d.unknown(UnknownReadLimit, name, 0, DecideConfigFile)
		d.blocked = true
	}
	if !d.blocked {
		d.ignoreName = name
	}
	return true
}

func (d *dockerRead) local(raw string, excludes []dockerPattern, line int) {
	if d.base == "" && path.Dir(d.out.Path) != "." {
		d.unknown(UnknownMissingConfig, raw, line, DecideConfigFile, DecideDeclaration)
		return
	}
	if d.blocked {
		d.unknown(UnknownMissingConfig, raw, line, DecideConfigFile)
		return
	}
	if strings.ContainsAny(raw, "\\:\x00\n\r\t") {
		d.unknown(UnknownUnsupportedConstruct, "", line, DecideToolchain)
		return
	}
	if d.resolver != nil {
		d.out.resolveExtension(d.ctx, d.resolver, ResolveRequest{
			Repo: d.repo, From: d.out.Path, Raw: raw, Kind: KindBuildInput, Line: line,
		})
		return
	}
	// BuildKit normalizes sources against the context root, even when they
	// begin with a slash or parent traversal.
	name := strings.TrimPrefix(path.Clean("/"+raw), "/")
	if name == "" {
		name = "."
	}
	start := len(d.out.Edges)
	visits := d.visits
	glob := strings.ContainsAny(name, "*?[")
	if glob {
		if _, err := path.Match(name, ""); err != nil {
			d.unknown(UnknownUnboundedGlob, raw, line, DecideToolchain)
			return
		}
		d.glob(".", strings.Split(name, "/"), true, raw, excludes, line)
	} else {
		d.includeSource(name, name == "." || validPath(name), raw, excludes, line)
	}
	if d.visits > maxDockerContextVisits {
		d.out.Edges = d.out.Edges[:start]
		// Under a declared context every source past the cap says so.
		if visits <= maxDockerContextVisits || d.base != "" {
			d.unknown(UnknownReadLimit, raw, line, DecideObservation)
		}
	} else if len(d.out.Edges) == start {
		code := UnknownMissingConfig
		if glob {
			code = UnknownUnboundedGlob
		}
		d.unknown(code, raw, line, DecideToolchain, DecideConfigFile)
	}
}

// input adds one source member, named from the tree root.
func (d *dockerRead) input(raw, name string, res Resolution, line int) {
	d.edge(KindBuildInput, raw, path.Join(d.base, name), res, "", line)
}

func (d *dockerRead) visit() bool {
	if d.ctx.Err() != nil || d.visits > maxDockerContextVisits {
		return false
	}
	d.visits++
	return d.visits <= maxDockerContextVisits
}

// glob matches a written pattern against the tree. Literal parts are written
// operands and keep the operand grammar (written reports that every literal
// part so far does); matched entries are tree data (LX-63).
func (d *dockerRead) glob(dir string, parts []string, written bool, raw string, excludes []dockerPattern, line int) {
	if !d.visit() {
		return
	}
	part := parts[0]
	if !strings.ContainsAny(part, "*?[") {
		name := path.Join(dir, part)
		written = written && validPath(part)
		if len(parts) == 1 {
			d.includeSource(name, written, raw, excludes, line)
		} else {
			d.glob(name, parts[1:], written, raw, excludes, line)
		}
		return
	}
	// A wildcard part is written too: apart from the glob syntax, its
	// characters keep the operand grammar.
	written = written && operandChars(strings.Map(func(r rune) rune {
		if strings.ContainsRune("*?[]!^", r) {
			return -1
		}
		return r
	}, part))
	entries, err := fs.ReadDir(d.src, dir)
	if err != nil || !written {
		d.unknown(UnknownUnsupportedConstruct, raw, line, DecideToolchain)
		return
	}
	for _, entry := range entries {
		if !d.visit() {
			return
		}
		matched, _ := path.Match(part, entry.Name())
		if !matched {
			continue
		}
		name := path.Join(dir, entry.Name())
		if len(parts) == 1 {
			d.includeSource(name, written, raw, excludes, line)
		} else if entry.IsDir() {
			d.glob(name, parts[1:], written, raw, excludes, line)
		} else if entry.Type()&fs.ModeSymlink != 0 && !dockerIgnored(d.ignore, name) {
			d.unknown(UnknownUnsupportedConstruct, raw, line, DecideToolchain)
		}
	}
}

// includeSource reads one tree path; written reports whether the operand
// spelled in the Dockerfile keeps the operand grammar.
func (d *dockerRead) includeSource(name string, written bool, raw string, excludes []dockerPattern, line int) {
	if !d.visit() {
		return
	}
	// A written operand outside the operand grammar is refused before the
	// tree is probed with it, as the operand-grammar Stat refusal did.
	if !written {
		if !dockerIgnored(d.ignore, name) {
			d.unknown(UnknownUnsupportedConstruct, raw, line, DecideToolchain)
		}
		return
	}
	info, err := d.src.Stat(name)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) && !dockerIgnored(d.ignore, name) {
			d.unknown(UnknownUnsupportedConstruct, raw, line, DecideToolchain)
		}
		return
	}
	if info.IsDir() {
		d.walkSource(name, name, raw, excludes, line)
	} else if !dockerIgnored(d.ignore, name) && !dockerIgnored(excludes, path.Base(name)) {
		d.input(raw, name, ResolvedFile, line)
	}
}

// Local directories contribute surviving members. Excludes are relative to
// the copied source root, whereas dockerignore patterns use the context root.
func (d *dockerRead) walkSource(root, name, raw string, excludes []dockerPattern, line int) {
	if !d.visit() {
		return
	}
	entries, err := fs.ReadDir(d.src, name)
	if err != nil {
		d.unknown(UnknownUnsupportedConstruct, raw, line, DecideToolchain)
		return
	}
	if len(entries) == 0 && !dockerIgnored(d.ignore, name) {
		rel := dockerSourceRelative(root, name)
		if rel == "" || !dockerIgnored(excludes, rel) {
			d.input(raw, name, ResolvedDirectory, line)
		}
	}
	for _, entry := range entries {
		if !d.visit() {
			return
		}
		member := path.Join(name, entry.Name())
		rel := dockerSourceRelative(root, member)
		if entry.IsDir() && validTreePath(member) {
			d.walkSource(root, member, raw, excludes, line)
			continue
		}
		if dockerIgnored(d.ignore, member) || dockerIgnored(excludes, rel) {
			continue
		}
		if entry.Type().IsRegular() {
			d.input(raw, member, ResolvedFile, line)
		} else {
			d.unknown(UnknownUnsupportedConstruct, raw, line, DecideToolchain)
		}
	}
}

func dockerSourceRelative(root, name string) string {
	if root == name {
		return "."
	}
	if root == "." {
		return name
	}
	return strings.TrimPrefix(name, root+"/")
}

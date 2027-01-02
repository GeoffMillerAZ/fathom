package view

import (
	"bytes"
	"cmp"
	"encoding/json"
	"encoding/xml"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/pelletier/go-toml/v2/unstable"
	"github.com/zclconf/go-cty/cty"
	"golang.org/x/mod/modfile"
	"gopkg.in/yaml.v3"
)

// VersionFile is one file of a tree. Dialect is the reader's answer, "" when
// it has none. Err names why Src could not be read.
type VersionFile struct {
	Path    string
	Dialect string
	Src     []byte
	Err     string
}

// DeclaredVersion is one written version declaration, or a gap. A gap has a
// Reason and no Constraint. Line, StartByte and EndByte locate the written
// value and are zero when the gap has no position. Support is set with a
// Constraint and says whether the reader is proven on that language version:
// proven, version-unmeasured, no-table or unknown.
type DeclaredVersion struct {
	Dialects   []string `json:"dialects"`
	Path       string   `json:"path,omitempty"`
	Key        string   `json:"key,omitempty"`
	Constraint string   `json:"constraint,omitempty"`
	Line       int      `json:"line,omitempty"`
	StartByte  int      `json:"start_byte,omitempty"`
	EndByte    int      `json:"end_byte,omitempty"`
	Reason     string   `json:"reason,omitempty"`
	Support    string   `json:"support,omitempty"`
}

const (
	maxVersionSource  = 1 << 20
	maxVersionNesting = 256
	lockProviderKey   = "lock.provider"
)

var (
	goDialects        = []string{"go"}
	pythonDialects    = []string{"python"}
	scriptDialects    = []string{"typescript", "javascript"}
	javaDialects      = []string{"java"}
	terraformDialects = []string{"terraform"}
	helmDialects      = []string{"helm"}
	kustomizeDialects = []string{"kustomize"}
	composeDialects   = []string{"docker-compose"}
	dockerDialects    = []string{"dockerfile"}
	kubeDialects      = []string{"kubernetes"}
	actionsDialects   = []string{"github-actions"}
	csharpDialects    = []string{"csharp"}
	phpDialects       = []string{"php"}
	rubyDialects      = []string{"ruby"}
	cDialects         = []string{"c"}
	cppDialects       = []string{"cpp"}
	cmakeDialects     = []string{"c", "cpp"}
)

const versionPart = `[\^~<>=!]*\s*v?[0-9xX*]+(\.([0-9]+[A-Za-z0-9]*|[xX*]))*([-+][0-9A-Za-z.-]+)?`

var (
	versionLiteral   = regexp.MustCompile(`^` + versionPart + `(\s*(\|\||,|-|\s)\s*` + versionPart + `)*$`)
	targetLiteral    = regexp.MustCompile(`(?i)^es(next|[0-9]+)$`)
	toolchainLiteral = regexp.MustCompile(`^go[0-9]+(\.[0-9]+)*((rc|beta)[0-9]+)?$`)
	apiLiteral       = regexp.MustCompile(`^([a-z0-9.-]+/)?v[0-9]+((alpha|beta)[0-9]+)?$`)
	gradleName       = regexp.MustCompile(`\b(languageVersion|sourceCompatibility|jvmToolchain)\b`)
	gradleValue      = regexp.MustCompile(`^(?:\s*=\s*|\.set\(\s*|\s*\(\s*|\s+)(?:JavaLanguageVersion\.of\(\s*([0-9]+)\s*\)|JavaVersion\.VERSION_(?:1_)?([0-9]+)|["']?([0-9]+(?:\.[0-9]+)?)["']?)\s*\)?\s*(?:[;}\n]|$)`)
)

// versionDialects names the dialects whose version the file at name can
// declare, nil when it declares none.
func versionDialects(name, dialect string) []string {
	switch base := path.Base(name); {
	case base == "go.mod" || base == "go.work":
		return goDialects
	case base == "pyproject.toml" || base == ".python-version" || base == "setup.py" || base == "setup.cfg":
		return pythonDialects
	case base == "package.json" || base == "tsconfig.json" || base == ".nvmrc" || base == ".node-version":
		return scriptDialects
	case base == "pom.xml" || base == "build.gradle" || base == "build.gradle.kts":
		return javaDialects
	case strings.HasSuffix(base, ".csproj") || base == "Directory.Build.props" || base == "global.json":
		return csharpDialects
	case base == "composer.json":
		return phpDialects
	case base == ".ruby-version" || base == "Gemfile" || strings.HasSuffix(base, ".gemspec"):
		return rubyDialects
	case base == "CMakeLists.txt" || strings.HasSuffix(base, ".cmake"):
		return cmakeDialects
	case base == ".terraform.lock.hcl" || dialect == "terraform":
		return terraformDialects
	case base == "Chart.yaml":
		return helmDialects
	case base == "kustomization.yaml" || base == "kustomization.yml" || base == "Kustomization":
		return kustomizeDialects
	case dialect == "docker-compose":
		return composeDialects
	case dialect == "dockerfile":
		return dockerDialects
	case dialect == "kubernetes":
		return kubeDialects
	}
	return nil
}

// DeclaresVersions reports whether ReadDeclaredVersions reads the bytes of
// this file. A caller need not load the others.
func DeclaresVersions(name, dialect string) bool { return versionDialects(name, dialect) != nil }

type versionRead struct {
	file     VersionFile
	dialects []string
	out      []DeclaredVersion
}

func (r *versionRead) gap(key, reason string, start, end int) {
	row := DeclaredVersion{Dialects: r.dialects, Path: r.file.Path, Key: key, Reason: reason}
	if end > start {
		row.Line, row.StartByte, row.EndByte = bytes.Count(r.file.Src[:start], []byte("\n"))+1, start, end
	}
	r.out = append(r.out, row)
}

// add records the value written at [start,end). Only a text that matches the
// shape of a version leaves this package.
func (r *versionRead) add(key, value string, shape *regexp.Regexp, start, end int) {
	if len(value) > 128 || !shape.MatchString(value) {
		r.gap(key, "not-a-version-literal", start, end)
		return
	}
	r.gap(key, "", start, end)
	r.out[len(r.out)-1].Constraint = value
}

// ReadDeclaredVersions returns every version the files declare, for the
// language and tool dialects of bands A and B, and for C#, PHP, Ruby, C and
// C++. Declarations that disagree are
// all returned. A dialect present in the tree with no declaration and no other
// gap reads as one gap. When a file of unknown dialect was not read, every
// dialect with no row reads incomplete-tree, present or not. Nothing is inferred from the syntax a file uses.
func ReadDeclaredVersions(files []VersionFile) []DeclaredVersion {
	tables, err := lang.LoadCohorts()
	if err != nil {
		tables = nil // Support reads unknown.
	}
	return readDeclaredVersions(files, tables)
}

func readDeclaredVersions(files []VersionFile, tables map[string][]lang.Cohort) []DeclaredVersion {
	out := []DeclaredVersion{}
	present := map[string]bool{}
	incomplete := false
	for _, file := range files {
		present[file.Dialect] = true
		r := versionRead{file: file, dialects: versionDialects(file.Path, file.Dialect)}
		switch {
		case r.dialects == nil:
			incomplete = incomplete || file.Err != "" && file.Dialect == ""
			continue
		case file.Err != "":
			r.gap("", file.Err, 0, 0)
		case len(file.Src) > maxVersionSource:
			r.gap("", "byte-limit", 0, 0)
		case tooNested(file.Src):
			r.gap("", "nesting-limit", 0, 0)
		default:
			r.read()
		}
		out = append(out, r.out...)
	}
	answered := map[string]bool{}
	for _, row := range out {
		if row.Key != lockProviderKey {
			for _, d := range row.Dialects {
				answered[d] = true
			}
		}
	}
	for _, dialects := range [][]string{goDialects, pythonDialects, scriptDialects, javaDialects, terraformDialects,
		helmDialects, kustomizeDialects, composeDialects, dockerDialects, kubeDialects, actionsDialects,
		csharpDialects, phpDialects, rubyDialects, cDialects, cppDialects} {
		if answered[dialects[0]] {
			continue
		}
		reason := "undeclared"
		switch {
		case incomplete:
			reason = "incomplete-tree"
		case !slices.ContainsFunc(dialects, func(d string) bool { return present[d] }):
			continue
		case dialects[0] == actionsDialects[0]:
			reason = "service-unversioned"
		}
		out = append(out, DeclaredVersion{Dialects: dialects, Reason: reason})
	}
	for i := range out {
		if out[i].Constraint != "" {
			out[i].Support = cohortSupport(tables, out[i])
		}
	}
	slices.SortFunc(out, func(a, b DeclaredVersion) int {
		return cmp.Or(cmp.Compare(a.Dialects[0], b.Dialects[0]), cmp.Compare(a.Path, b.Path),
			cmp.Compare(a.StartByte, b.StartByte), cmp.Compare(a.Key, b.Key), cmp.Compare(a.Reason, b.Reason))
	})
	return out
}

// plainVersion is a written version that can be compared with a cohort range.
var plainVersion = regexp.MustCompile(`^(>=|\^|~>)?\s*([0-9]+(?:\.[0-9]+){0,2})$`)

// languageKeys are the keys whose value is a release of the row's first
// dialect. Other keys version a runtime, an SDK, a framework or a provider.
var languageKeys = []string{"go", "requires-python", "classifier", "python-version", "tool.poetry.dependencies.python",
	"typescript", "maven.compiler.release", "languageVersion", "sourceCompatibility", "jvmToolchain",
	"required_version", "syntax", "version", "LangVersion"}

// cohortSupport says whether the cohort table of the row's first dialect
// proves the written version. A lower bound can establish a miss, never
// support past the last measured release. A value with fewer parts than the
// table names every enrolled release under it. Nil tables were not read.
func cohortSupport(tables map[string][]lang.Cohort, row DeclaredVersion) string {
	const unknown, unmeasured = "unknown", "version-unmeasured"
	if tables == nil {
		return unknown
	}
	dialect := row.Dialects[0]
	cohorts := tables[dialect]
	if len(cohorts) == 0 {
		return "no-table"
	}
	m := plainVersion.FindStringSubmatch(row.Constraint)
	if m == nil || !slices.Contains(languageKeys, row.Key) {
		return unknown
	}
	written := m[2]
	if old, ok := strings.CutPrefix(written, "1."); ok && dialect == "java" {
		written = old // Java 1.8 is Java 8.
	}
	want, parts, ok := releaseNumbers(written)
	if !ok {
		return unknown
	}
	found := false
	for _, c := range cohorts {
		from, _, okFrom := releaseNumbers(c.From)
		to, n, okTo := releaseNumbers(c.To)
		if !okFrom || !okTo {
			return unknown
		}
		k := min(parts, n)
		if m[1] != "" {
			if slices.Compare(want[:n], to[:n]) > 0 {
				continue
			}
		} else if slices.Compare(from[:k], want[:k]) > 0 || slices.Compare(want[:k], to[:k]) > 0 {
			continue
		}
		// The first range met must hold the lowest release that is named.
		if c.State != lang.CohortProven || !found && slices.Compare(from[:n], want[:n]) > 0 {
			return unmeasured
		}
		found = true
		if m[1] != "" {
			break // Only the lower bound is known.
		}
	}
	if !found || m[1] == ">=" {
		// Even an entirely green finite table cannot prove an open upper tail.
		return unmeasured
	}
	if m[1] != "" {
		// The upper bound of ^ and ~> depends on the packaging language.
		// This reader does not solve those constraints.
		return unknown
	}
	return "proven"
}

// releaseNumbers splits a release of up to three dotted numbers, pads it with
// zeros and counts the parts written.
func releaseNumbers(s string) ([3]int, int, bool) {
	var out [3]int
	parts := strings.Split(s, ".")
	if len(parts) > len(out) {
		return out, 0, false
	}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil {
			return out, 0, false
		}
		out[i] = n
	}
	return out, len(parts), true
}

// tooNested bounds bracket depth before a recursive parser sees the bytes.
func tooNested(src []byte) bool {
	depth := 0
	for _, c := range src {
		switch c {
		case '[', '{', '(':
			if depth++; depth > maxVersionNesting {
				return true
			}
		case ']', '}', ')':
			depth--
		}
	}
	return false
}

func (r *versionRead) read() {
	base := path.Base(r.file.Path)
	// A UTF-8 byte order mark is not text. The Go tool rejects one in its own
	// files, so those keep it. Spans stay offsets into the file as written.
	if bom := []byte("\ufeff"); base != "go.mod" && base != "go.work" && bytes.HasPrefix(r.file.Src, bom) {
		r.file.Src = r.file.Src[len(bom):]
		defer func() {
			for i := range r.out {
				if r.out[i].EndByte > 0 {
					r.out[i].StartByte += len(bom)
					r.out[i].EndByte += len(bom)
				}
			}
		}()
	}
	switch base {
	case "go.mod", "go.work":
		r.goMod()
	case "pyproject.toml":
		r.pyproject()
	case ".python-version", ".nvmrc", ".node-version":
		r.versionLines(strings.TrimPrefix(base, "."), versionLiteral)
	case ".ruby-version":
		r.versionLines("ruby-version", rubyFileLiteral)
	case "setup.py", "setup.cfg":
		r.setup()
	case "package.json", "tsconfig.json", "global.json", "composer.json":
		r.json()
	case "pom.xml":
		r.pom()
	case "build.gradle", "build.gradle.kts":
		r.gradle()
	default:
		switch r.dialects[0] {
		case "csharp":
			r.msbuild()
		case "ruby":
			r.ruby()
		case "c":
			r.cmake()
		case "terraform":
			r.terraform()
		case "dockerfile":
			r.dockerfile()
		default:
			r.yaml()
		}
	}
}

// goMod reads the go and toolchain lines of go.mod and go.work.
func (r *versionRead) goMod() {
	var goLine *modfile.Go
	var toolchain *modfile.Toolchain
	keep := func(_, v string) (string, error) { return v, nil }
	if path.Base(r.file.Path) == "go.work" {
		parsed, err := modfile.ParseWork("go.work", r.file.Src, keep)
		if err != nil {
			r.gap("", "parse-error", 0, 0)
			return
		}
		goLine, toolchain = parsed.Go, parsed.Toolchain
	} else {
		parsed, err := modfile.Parse("go.mod", r.file.Src, keep)
		if err != nil {
			r.gap("", "parse-error", 0, 0)
			return
		}
		goLine, toolchain = parsed.Go, parsed.Toolchain
	}
	add := func(key, value string, line *modfile.Line, shape *regexp.Regexp) {
		from := line.Start.Byte
		start := from + max(0, bytes.Index(r.file.Src[from+len(key):line.End.Byte], []byte(value))) + len(key)
		r.add(key, value, shape, start, start+len(value))
	}
	if goLine != nil {
		add("go", goLine.Version, goLine.Syntax, versionLiteral)
	}
	if toolchain != nil {
		add("toolchain", toolchain.Name, toolchain.Syntax, toolchainLiteral)
	}
}

func (r *versionRead) pyproject() {
	const classifier = "Programming Language :: Python :: "
	var p unstable.Parser
	p.Reset(r.file.Src)
	const poetry = "tool.poetry.dependencies"
	table := ""
	// A header can reopen a child of an earlier array element. Only
	// ancestors of a supported path matter, so this set stays bounded.
	arrayTables := map[string]bool{}
	keyOf := func(n *unstable.Node) string {
		parts := []string{}
		for it := n.Key(); it.Next(); {
			// None of the recognized paths has a literal dot within a
			// component. A quoted "project.requires-python" is one key.
			if bytes.ContainsRune(it.Node().Data, '.') {
				return ""
			}
			parts = append(parts, string(it.Node().Data))
		}
		return strings.Join(parts, ".")
	}
	span := func(n *unstable.Node) (int, int) {
		return int(n.Raw.Offset), int(n.Raw.Offset + n.Raw.Length)
	}
	for p.NextExpression() {
		e := p.Expression()
		if e.Kind == unstable.Table || e.Kind == unstable.ArrayTable {
			table = keyOf(e) + "."
			if table == poetry+".python." {
				r.gap(poetry+".python", "unread-form", 0, 0)
			}
			if e.Kind == unstable.ArrayTable {
				switch table {
				case "project.", "tool.", "tool.poetry.", poetry + ".":
					arrayTables[table] = true
				}
				table = "."
			}
			for prefix := range arrayTables {
				if strings.HasPrefix(table, prefix) {
					table = "." // Outside the supported singleton tables.
					break
				}
			}
			continue
		}
		if e.Kind != unstable.KeyValue {
			continue
		}
		value := e.Value()
		switch table + keyOf(e) {
		case "project.requires-python":
			if value.Kind != unstable.String {
				r.gap("requires-python", "unread-form", 0, 0)
				continue
			}
			start, end := span(value)
			r.add("requires-python", string(value.Data), versionLiteral, start, end)
		case poetry + ".python":
			if value.Kind != unstable.String {
				r.gap(poetry+".python", "unread-form", 0, 0)
				continue
			}
			start, end := span(value)
			r.add(poetry+".python", string(value.Data), versionLiteral, start, end)
		case poetry:
			for it := value.Children(); it.Next(); {
				if keyOf(it.Node()) == "python" {
					r.gap(poetry+".python", "unread-form", 0, 0)
				}
			}
		case "project.classifiers":
			for it := value.Children(); it.Next(); {
				n := it.Node()
				// A bare "Python :: 3" names a major line, so it stays a declaration.
				if v, ok := strings.CutPrefix(string(n.Data), classifier); ok && v != "" && v[0] >= '0' && v[0] <= '9' && !strings.Contains(v, "::") {
					start, end := span(n)
					r.add("classifier", v, versionLiteral, start, end)
				}
			}
		}
	}
	if p.Error() != nil {
		r.out = nil
		r.gap("", "parse-error", 0, 0)
	}
}

// setup names a python_requires that setup.py or setup.cfg writes. Its value
// is not read.
func (r *versionRead) setup() {
	const key = "python_requires"
	at := 0
	python := path.Base(r.file.Path) == "setup.py"
	for _, line := range strings.SplitAfter(string(r.file.Src), "\n") {
		code := line
		if python {
			code = beforeHash(line)
		} else if t := strings.TrimSpace(line); strings.HasPrefix(t, "#") || strings.HasPrefix(t, ";") {
			code = ""
		}
		if i := strings.Index(code, key); i >= 0 {
			r.gap(key, "unread-form", at+i, at+i+len(key))
		}
		at += len(line)
	}
}

// beforeHash is line up to its Python comment. A # inside quotes opens none.
func beforeHash(line string) string {
	var quote byte
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case quote != 0 && c == '\\':
			i++
		case c == quote:
			quote = 0
		case quote == 0 && (c == '"' || c == '\''):
			quote = c
		case quote == 0 && c == '#':
			return line[:i]
		}
	}
	return line
}

// versionLines reads a file that holds a version alone on a line.
func (r *versionRead) versionLines(key string, shape *regexp.Regexp) {
	at := 0
	for _, line := range strings.SplitAfter(string(r.file.Src), "\n") {
		if v := strings.TrimSpace(line); v != "" && !strings.HasPrefix(v, "#") {
			start := at + strings.Index(line, v)
			r.add(key, v, shape, start, start+len(v))
		}
		at += len(line)
	}
}

// blankJSONC replaces comments and trailing commas with spaces, so offsets hold.
// singleQuoted also skips '...' strings, which JSONC does not have.
func blankComments(src []byte, singleQuoted bool) []byte {
	out := bytes.Clone(src)
	comma := -1
	for i := 0; i < len(out); i++ {
		switch c := out[i]; {
		case c == '"' || singleQuoted && c == '\'':
			comma = -1
			for i++; i < len(out) && out[i] != c && out[i] != '\n'; i++ {
				if out[i] == '\\' {
					i++
				}
			}
		case c == '/' && i+1 < len(out) && (out[i+1] == '/' || out[i+1] == '*'):
			end := []byte("\n")
			if out[i+1] == '*' {
				end = []byte("*/")
			}
			n := bytes.Index(out[i+2:], end)
			stop := len(out)
			if n >= 0 {
				stop = i + 2 + n
				if out[i+1] == '*' {
					stop += 2
				}
			}
			for ; i < stop; i++ {
				if out[i] != '\n' {
					out[i] = ' '
				}
			}
			i--
		case c == ',':
			comma = i
		case c == '}' || c == ']':
			if comma >= 0 {
				out[comma] = ' '
			}
			comma = -1
		case c != ' ' && c != '\t' && c != '\n' && c != '\r':
			comma = -1
		}
	}
	return out
}

func (r *versionRead) json() {
	src := r.file.Src
	base := path.Base(r.file.Path)
	if base == "tsconfig.json" || base == "global.json" {
		src = blankComments(src, false)
	}
	if !json.Valid(src) {
		r.gap("", "parse-error", 0, 0)
		return
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(src, &top) != nil {
		r.gap("", "parse-error", 0, 0)
		return
	}
	// walk visits the members of the object at [base, base+len(raw)).
	walk := func(raw []byte, base int, visit func(key string, value []byte, at int)) {
		dec := json.NewDecoder(bytes.NewReader(raw))
		if open, err := dec.Token(); err != nil || open != json.Delim('{') {
			return
		}
		for dec.More() {
			key, err := dec.Token()
			var value json.RawMessage
			if err != nil || dec.Decode(&value) != nil {
				return
			}
			name, _ := key.(string)
			visit(name, value, base+int(dec.InputOffset())-len(value))
		}
	}
	add := func(key string, value []byte, at int, shape *regexp.Regexp) {
		var text string
		_ = json.Unmarshal(value, &text) // A non-string leaves text empty, which no shape admits.
		r.add(key, text, shape, at, at+len(value))
	}
	walk(src, 0, func(section string, value []byte, at int) {
		walk(value, at, func(key string, value []byte, at int) {
			switch {
			case base == "composer.json":
				switch {
				case section == "require" && key == "php":
					add("require.php", value, at, composerLiteral)
				case section == "config" && key == "platform":
					walk(value, at, func(key string, value []byte, at int) {
						if key == "php" {
							add("config.platform.php", value, at, composerLiteral)
						}
					})
				}
			case base == "global.json":
				if section == "sdk" && key == "version" {
					add("sdk.version", value, at, versionLiteral)
				}
			case base == "package.json" && section == "engines" && key == "node":
				add("engines.node", value, at, versionLiteral)
			case base == "package.json" && (section == "dependencies" || section == "devDependencies") && key == "typescript":
				add("typescript", value, at, versionLiteral)
			case base == "tsconfig.json" && section == "compilerOptions" && key == "target":
				add("target", value, at, targetLiteral)
			}
		})
	})
	if _, extends := top["extends"]; extends && base == "tsconfig.json" && len(r.out) == 0 {
		r.gap("", "inherited-config", 0, 0)
	}
}

func (r *versionRead) pom() {
	dec := xml.NewDecoder(bytes.NewReader(r.file.Src))
	stack := []string{}
	parent := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			r.out = nil
			r.gap("", "parse-error", 0, 0)
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
			parent = parent || len(stack) == 2 && t.Name.Local == "parent"
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			value := strings.TrimSpace(string(t))
			if value == "" || len(stack) == 0 {
				continue
			}
			end := int(dec.InputOffset())
			start := end - len(t)
			if i := bytes.Index(r.file.Src[max(0, start):end], []byte(value)); start >= 0 && i >= 0 {
				start, end = start+i, start+i+len(value)
			}
			switch name := stack[len(stack)-1]; {
			case name == "maven.compiler.release" && slices.Contains(stack, "properties"):
				r.add(name, value, versionLiteral, start, end)
			case name == "maven.compiler.source" || name == "maven.compiler.target",
				(name == "release" || name == "source" || name == "target") && slices.Contains(stack, "plugin"):
				r.gap(name, "unread-form", start, end)
			}
		}
	}
	if parent && len(r.out) == 0 {
		r.gap("", "inherited-config", 0, 0)
	}
}

func (r *versionRead) gradle() {
	// Gradle has JSONC's two comment forms, and also single-quoted strings.
	src := blankComments(r.file.Src, true)
	for _, m := range gradleName.FindAllIndex(src, -1) {
		key := string(src[m[0]:m[1]])
		v := gradleValue.FindSubmatchIndex(src[m[1]:])
		if v == nil {
			r.gap(key, "unread-form", m[0], m[1])
			continue
		}
		for g := 2; g < len(v); g += 2 {
			if v[g] >= 0 {
				start, end := m[1]+v[g], m[1]+v[g+1]
				r.add(key, string(src[start:end]), versionLiteral, start, end)
			}
		}
	}
}

func (r *versionRead) terraform() {
	if strings.HasSuffix(r.file.Path, ".json") {
		if bytes.Contains(r.file.Src, []byte(`"required_version"`)) {
			r.gap("required_version", "unread-form", 0, 0)
		}
		return
	}
	file, diags := hclsyntax.ParseConfig(r.file.Src, r.file.Path, hcl.InitialPos)
	if diags.HasErrors() {
		r.gap("", "parse-error", 0, 0)
		return
	}
	body, ok := file.Body.(*hclsyntax.Body)
	if !ok {
		r.gap("", "parse-error", 0, 0)
		return
	}
	lock := path.Base(r.file.Path) == ".terraform.lock.hcl"
	for _, block := range body.Blocks {
		key, name := "required_version", "required_version"
		if lock {
			key, name = lockProviderKey, "version"
		}
		if lock && block.Type != "provider" || !lock && block.Type != "terraform" {
			continue
		}
		attr := block.Body.Attributes[name]
		if attr == nil {
			continue
		}
		rng := attr.Expr.Range()
		text := ""
		if value, diags := attr.Expr.Value(nil); !diags.HasErrors() && value.Type() == cty.String && !value.IsNull() {
			text = value.AsString()
		}
		r.add(key, text, versionLiteral, rng.Start.Byte, rng.End.Byte)
	}
}

// dockerfile reads the syntax parser directive, which counts only in the
// directive block that opens the file.
func (r *versionRead) dockerfile() {
	at := 0
	for _, line := range strings.SplitAfter(string(r.file.Src), "\n") {
		comment, ok := strings.CutPrefix(strings.TrimSpace(line), "#")
		key, value, assigned := strings.Cut(comment, "=")
		if !ok || !assigned || strings.ContainsAny(strings.TrimSpace(key), " \t") {
			return
		}
		if strings.EqualFold(strings.TrimSpace(key), "syntax") {
			ref := strings.TrimSpace(value)
			start := at + strings.Index(line, ref)
			tag := ""
			if i := strings.LastIndexByte(ref, ':'); i > strings.LastIndexByte(ref, '/') && !strings.Contains(ref, "@") {
				tag = ref[i+1:]
			}
			r.add("syntax", tag, versionLiteral, start, start+len(ref))
			return
		}
		at += len(line)
	}
}

// yaml reads apiVersion, kubeVersion and the Compose version key, per document.
func (r *versionRead) yaml() {
	starts := []int{0}
	for i, c := range r.file.Src {
		if c == '\n' {
			starts = append(starts, i+1)
		}
	}
	dec := yaml.NewDecoder(bytes.NewReader(r.file.Src))
	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); err == io.EOF {
			return
		} else if err != nil {
			r.out = nil
			r.gap("", "parse-error", 0, 0)
			return
		}
		if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
			continue
		}
		pairs := doc.Content[0].Content
		for i := 0; i+1 < len(pairs); i += 2 {
			key, node := pairs[i].Value, pairs[i+1]
			var shape *regexp.Regexp
			switch d := r.dialects[0]; {
			case key == "apiVersion" && d != "docker-compose":
				shape = apiLiteral
			case key == "kubeVersion" && d == "helm", key == "version" && d == "docker-compose":
				shape = versionLiteral
			default:
				continue
			}
			if node.Line < 1 || node.Line > len(starts) {
				r.gap(key, "unread-form", 0, 0)
				continue
			}
			start := starts[node.Line-1]
			for column := 1; column < node.Column && start < len(r.file.Src); column++ {
				_, n := utf8.DecodeRune(r.file.Src[start:])
				start += n
			}
			written := start
			if node.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 {
				written++
			}
			if node.Kind != yaml.ScalarNode || written > len(r.file.Src) || !bytes.HasPrefix(r.file.Src[written:], []byte(node.Value)) {
				r.gap(key, "unread-form", 0, 0)
				continue
			}
			r.add(key, node.Value, shape, start, written+len(node.Value)+written-start)
		}
	}
}

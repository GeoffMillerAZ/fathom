package view

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The classes of a call site. Only a literal site carries its key.
const (
	CallKeyLiteral    = "literal"
	CallKeyComputed   = "computed"
	CallKeyWhole      = "whole"
	CallKeyWithheld   = "withheld"
	CallKeyUnresolved = "unresolved"
)

// callRow is one row of a call table. A "key" form names its key in the argument KeyArg.
// A "whole" form reads every key. A "template" form names keys inside the literal in KeyArg.
type callRow struct {
	ID      string `json:"id"`
	Family  string `json:"family"`
	Dialect string `json:"dialect"`
	Module  string `json:"module"`
	Member  string `json:"member"`
	Form    string `json:"form"`
	KeyArg  int    `json:"key_arg"`
	// KeyName is the Python keyword that may carry the key.
	KeyName string `json:"key_name,omitempty"`
	// KeyForm is what a key of the family looks like. Empty reads as identifier.
	KeyForm string `json:"key_form,omitempty"`
	// Algorithm is what a crypto callee fixes. CalledOnly drops a use that is no call, such as a type name.
	Algorithm  string `json:"algorithm,omitempty"`
	CalledOnly bool   `json:"called_only,omitempty"`
	// caller marks a row of a caller's table. No file can set it.
	caller bool
	// algorithms is the closed list of a crypto row's table.
	algorithms []string
}

//go:embed calltables/env.json
var envCallTable []byte

//go:embed calltables/routes.json
var routesCallTable []byte

//go:embed calltables/crypto.json
var cryptoCallTable []byte

// callUse is what a language adapter reports: one use of a member. Module is the module the file's
// imports prove. It is empty when the written Receiver is bound by nothing in the file.
type callUse struct {
	module, receiver, member string
	start, end               int
	called                   bool
	// unproven marks a use whose receiver the file does not prove to be of the member's type.
	unproven bool
	args     []callArg
}

type callArg struct {
	literal bool
	value   string
	// number is an integer literal as written. constant marks any other literal.
	number   string
	constant bool
	// name is a Python keyword. spread marks an argument that may fill any later position.
	name   string
	spread bool
}

// CallKeyCallee is one callee the read looked for.
type CallKeyCallee struct {
	Row     string `json:"row"`
	Dialect string `json:"dialect"`
	Callee  string `json:"callee"`
	Family  string `json:"family,omitempty"`
}

// CallKeySite is one use of a table callee.
type CallKeySite struct {
	Path  string `json:"path"`
	Row   string `json:"row"`
	Class string `json:"class"`
	Key   string `json:"key,omitempty"`
	// Method is the HTTP method a literal route pattern writes. The key holds the whole pattern.
	Method string `json:"method,omitempty"`
	// Algorithm is a name from the crypto table's closed list. KeySize is a written key size.
	Algorithm string           `json:"algorithm,omitempty"`
	KeySize   int              `json:"key_size,omitempty"`
	Range     lang.SourceRange `json:"range"`
}

// CallKeyResult names what was looked for, every site found and every file not read. A key absent
// from Sites is not proven unused: see the computed, whole and unresolved sites and Skipped.
type CallKeyResult struct {
	Table     string          `json:"table"`
	LookedFor []CallKeyCallee `json:"looked_for"`
	// Packages are the modules the crypto table covers. An algorithm used through another is not seen.
	Packages  []string      `json:"packages,omitempty"`
	Sites     []CallKeySite `json:"sites"`
	FilesRead int           `json:"files_read"`
	Skipped   []TreeSkip    `json:"skipped"`
	// Measured is false for a caller's table: no oracle graded its callees. It is nil for a built-in one.
	Measured    *bool  `json:"measured,omitempty"`
	TableDigest string `json:"table_digest,omitempty"`
}

// ReadCallKeys reads the call sites of one built-in table in a bounded tree. The env table reads Go,
// Python, TypeScript and JavaScript environment reads. The routes table reads the patterns that Go
// registers on the net/http mux. The crypto table reads calls of the Go crypto packages and of Python
// hashlib, hmac and ssl. Files of dialects the table has no row for are reported as skips.
// It fails only on an unknown table.
// Provisional.
func ReadCallKeys(ctx context.Context, fsys fs.FS, table string, opts TreeOptions) (CallKeyResult, error) {
	data := envCallTable
	switch table {
	case "env":
	case "routes":
		data = routesCallTable
	case "crypto":
		var file struct {
			Algorithms []string  `json:"algorithms"`
			Rows       []callRow `json:"rows"`
		}
		if err := json.Unmarshal(cryptoCallTable, &file); err != nil {
			return CallKeyResult{}, err
		}
		for i := range file.Rows {
			file.Rows[i].algorithms = file.Algorithms
		}
		return readCallRows(ctx, fsys, table, file.Rows, opts), nil
	default:
		return CallKeyResult{}, fmt.Errorf("unknown call table %q: want env, routes or crypto", table)
	}
	var rows []callRow
	if err := json.Unmarshal(data, &rows); err != nil {
		return CallKeyResult{}, err
	}
	return readCallRows(ctx, fsys, table, rows, opts), nil
}

func readCallRows(ctx context.Context, fsys fs.FS, table string, rows []callRow, opts TreeOptions) CallKeyResult {
	skipFile := func(name string) string {
		dialect := ""
		switch ext := path.Ext(name); {
		case ext == ".go":
			dialect = "go"
		case ext == ".py":
			dialect = "python"
		case scriptGrammar(ext) != "":
			dialect = "script"
		}
		if !slices.ContainsFunc(rows, func(row callRow) bool { return row.Dialect == dialect }) {
			return SkipUnmeasuredDialect
		}
		return ""
	}
	scanned := scanTree(ctx, fsys, opts, skipFile, func() (treeReader[[]CallKeySite], func(), error) {
		return func(ctx context.Context, file lang.File) (*[]CallKeySite, string) {
			if path.Ext(file.Path) == ".py" {
				sites, reason := readPythonCallSites(ctx, rows, file.Src)
				if sites == nil {
					return nil, reason
				}
				return &sites, reason
			}
			if scriptGrammar(path.Ext(file.Path)) != "" {
				sites, reason := readScriptCallSites(ctx, rows, file.Path, file.Src)
				if sites == nil {
					return nil, reason
				}
				return &sites, reason
			}
			uses, err := readGoCallUses(file.Src)
			if err != nil {
				return nil, "unreadable"
			}
			sites := matchCallRows(rows, "go", file.Src, uses)
			return &sites, ""
		}, func() {}, nil
	})
	out := CallKeyResult{
		Table: table, LookedFor: []CallKeyCallee{}, Sites: []CallKeySite{},
		FilesRead: scanned.filesRead, Skipped: scanned.skipped,
	}
	for _, row := range rows {
		callee := CallKeyCallee{Row: row.ID, Dialect: row.Dialect, Callee: row.Module + "." + row.Member}
		if row.caller {
			callee.Family = row.Family
		}
		out.LookedFor = append(out.LookedFor, callee)
		if row.Family == cryptoFamily {
			out.Packages = append(out.Packages, row.Module)
		}
	}
	slices.Sort(out.Packages)
	out.Packages = slices.Compact(out.Packages)
	for _, file := range scanned.files {
		if file.result == nil {
			continue
		}
		for _, site := range *file.result {
			site.Path = file.path
			out.Sites = append(out.Sites, site)
		}
	}
	return out
}

// unboundName is the name a file writes for a module it never imported.
func unboundName(row callRow) string {
	switch row.Dialect {
	case "go":
		return goImportName(row.Module)
	case "python":
		return row.Module
	}
	return path.Base(row.Module)
}

// templateNames are the variables os.ExpandEnv looks up in template, each once,
// in the order it first writes them.
func templateNames(template string) (names []string) {
	os.Expand(template, func(name string) string {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
		return ""
	})
	return names
}

// matchCallRows is the language-neutral engine. Sites come out in source order.
func matchCallRows(rows []callRow, dialect string, source []byte, uses []callUse) []CallKeySite {
	slices.SortFunc(uses, func(a, b callUse) int { return a.start - b.start })
	index := lang.NewSourceIndex(source)
	sites := []CallKeySite{}
	for _, use := range uses {
		for _, row := range rows {
			unbound := use.module == "" && use.receiver == unboundName(row)
			if row.Dialect != dialect || row.Member != use.member || (use.module != row.Module && !unbound) {
				continue
			}
			if row.CalledOnly && !use.called {
				continue
			}
			span, _ := index.Range(use.start, use.end)
			site := CallKeySite{Row: row.ID, Range: span}
			arg, found := keyArgument(use.args, row)
			switch {
			case unbound || use.unproven:
				site.Class = CallKeyUnresolved
			case row.Family == cryptoFamily:
				switch {
				case row.Form == "fixed":
					site.Class, site.Algorithm = CallKeyLiteral, row.Algorithm
				case !use.called:
					site.Class, site.Algorithm = CallKeyComputed, row.Algorithm
				default:
					site.Class, site.Algorithm, site.KeySize = classifyCryptoArgument(arg, found, row, row.algorithms)
				}
			case row.Form == "whole":
				site.Class = CallKeyWhole
			case row.caller && use.called && !found:
				site.Class = CallKeyUnresolved
			case !use.called || !arg.literal:
				site.Class = CallKeyComputed
			case row.Form == "template":
				// The literal writes the names it reads: one site for each.
				for _, name := range templateNames(arg.value) {
					named := site
					if named.Class = CallKeyWithheld; printableFormKey(row.KeyForm, name) {
						named.Class, named.Key = CallKeyLiteral, name
					}
					sites = append(sites, named)
				}
				continue
			case !printableFormKey(row.KeyForm, arg.value):
				site.Class = CallKeyWithheld
			default:
				site.Class, site.Key = CallKeyLiteral, arg.value
				if row.KeyForm == keyRoute {
					site.Method, _ = splitRoute(arg.value)
				}
			}
			sites = append(sites, site)
		}
	}
	return sites
}

// keyArgument gives the key argument of a call: the one at the position, else the one with the
// keyword. found is false when the call passes neither. A spread that may hold it is not literal.
func keyArgument(args []callArg, row callRow) (arg callArg, found bool) {
	position := 0
	for _, a := range args {
		if a.name != "" {
			continue
		}
		if a.spread {
			return callArg{}, true
		}
		if position == row.KeyArg {
			return a, true
		}
		position++
	}
	for _, a := range args {
		if row.KeyName != "" && a.name == row.KeyName {
			return a, true
		}
	}
	return callArg{}, slices.ContainsFunc(args, func(a callArg) bool { return a.spread })
}

// The key forms a family may state.
const (
	keyIdentifier = "identifier"
	keyDotted     = "dotted"
	keyPath       = "path"
	// keyRoute is a net/http pattern. Only a built-in table states it.
	keyRoute = "route"
)

var (
	variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	dottedName   = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*$`)
	pathName     = regexp.MustCompile(`^[A-Za-z0-9_.@~+/-]+$`)
	// An optional method, one space, an optional host and a path. An @, a ? or a = may bring a
	// credential, so a pattern with one is not printed. Braces hold a Go name or a dollar sign.
	routePattern = regexp.MustCompile(`^(?:[A-Z]+ )?[A-Za-z0-9_.:-]*/` +
		`(?:[A-Za-z0-9_.~/$%:+*,!-]|\{(?:[A-Za-z_][A-Za-z0-9_]*(?:\.\.\.)?|\$)\})*$`)
	// The path parts that are a word, a version or a wildcard with no digit. They say nothing about
	// a secret. A wildcard with a digit is read with the rest, since separators can cut a secret.
	plainRoutePart = regexp.MustCompile(`^(?:[a-z]+|v[0-9]+|\{[^{}0-9]*\})$`)
	// The issued-token prefixes that are also valid variable names.
	// A prefix needs its token's length, so npm_config_registry stays a name.
	tokenName = regexp.MustCompile(`(?:AKIA|ASIA)[0-9A-Z]{16}|gh[pousr]_[A-Za-z0-9]{36}|github_pat_[A-Za-z0-9]{22}_` +
		`|hf_[A-Za-z0-9]{30}|npm_[A-Za-z0-9]{36}|sk_live_[A-Za-z0-9]{16}`)
	// The issued prefixes with a dash or a dot, which only a dotted or path key can carry.
	dashedTokenName = regexp.MustCompile(`sk-[A-Za-z0-9_-]{20}|xox[abprs]-[A-Za-z0-9-]{10}|glpat-[A-Za-z0-9_-]{20}` +
		`|eyJ[A-Za-z0-9_-]{10,}\.eyJ`)
)

// printableKey reports whether a literal is a printable variable name.
func printableKey(key string) bool { return printableFormKey(keyIdentifier, key) }

// printableFormKey reports whether a literal has the key form and no credential shape: no issued
// token prefix and no generated run. A dotted, path or route key is also read with the separators that
// base64 and base64url use taken out, because they cut a generated secret into short parts.
func printableFormKey(form, key string) bool {
	shape := variableName
	switch form {
	case keyDotted:
		shape = dottedName
	case keyPath:
		shape = pathName
	case keyRoute:
		shape = routePattern
	}
	if !shape.MatchString(key) || tokenName.MatchString(key) || dashedTokenName.MatchString(key) {
		return false
	}
	if slices.ContainsFunc(splitKey(key, "_.-/@~+{}$%:*,! "), generatedRun) {
		return false
	}
	switch form {
	case keyDotted, keyPath:
	case keyRoute:
		_, target := splitRoute(key)
		key = strings.Join(slices.DeleteFunc(strings.Split(target, "/"), plainRoutePart.MatchString), "/")
	default:
		return true
	}
	return !slices.ContainsFunc(splitKey(key, ".@~"), func(run string) bool {
		return generatedRun(strings.Join(splitKey(run, "_-/+{}$%:*,!"), ""))
	})
}

// splitRoute cuts a pattern at its first space into the method and the host with the path.
func splitRoute(pattern string) (method, target string) {
	if method, target, found := strings.Cut(pattern, " "); found {
		return method, target
	}
	return "", pattern
}

func splitKey(key, separators string) []string {
	return strings.FieldsFunc(key, func(c rune) bool { return strings.ContainsRune(separators, c) })
}

// generatedRun reports whether a run is long and mixes letters with several digits, or with a
// digit and both cases.
func generatedRun(run string) bool {
	var digits, lower, upper int
	for _, c := range run {
		switch {
		case c >= '0' && c <= '9':
			digits++
		case c >= 'a' && c <= 'z':
			lower++
		default:
			upper++
		}
	}
	return len(run) >= 16 && lower+upper > 0 && (digits >= 3 || digits > 0 && lower > 0 && upper > 0)
}

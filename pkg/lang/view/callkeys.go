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
}

//go:embed calltables/env.json
var envCallTable []byte

// callUse is what a language adapter reports: one use of a member. Module is the module the file's
// imports prove. It is empty when the written Receiver is bound by nothing in the file.
type callUse struct {
	module, receiver, member string
	start, end               int
	called                   bool
	args                     []callArg
}

type callArg struct {
	literal bool
	value   string
}

// CallKeyCallee is one callee the read looked for.
type CallKeyCallee struct {
	Row     string `json:"row"`
	Dialect string `json:"dialect"`
	Callee  string `json:"callee"`
}

// CallKeySite is one use of a table callee.
type CallKeySite struct {
	Path  string           `json:"path"`
	Row   string           `json:"row"`
	Class string           `json:"class"`
	Key   string           `json:"key,omitempty"`
	Range lang.SourceRange `json:"range"`
}

// CallKeyResult names what was looked for, every site found and every file not read. A key absent
// from Sites is not proven unused: see the computed, whole and unresolved sites and Skipped.
type CallKeyResult struct {
	Table     string          `json:"table"`
	LookedFor []CallKeyCallee `json:"looked_for"`
	Sites     []CallKeySite   `json:"sites"`
	FilesRead int             `json:"files_read"`
	Skipped   []TreeSkip      `json:"skipped"`
}

// ReadCallKeys reads the call sites of one built-in table in a bounded tree. The env table reads Go,
// Python, TypeScript and JavaScript environment reads. Files of other dialects are reported as skips. It fails only on an unknown table.
// Provisional.
func ReadCallKeys(ctx context.Context, fsys fs.FS, table string, opts TreeOptions) (CallKeyResult, error) {
	if table != "env" {
		return CallKeyResult{}, fmt.Errorf("unknown call table %q: want env", table)
	}
	var rows []callRow
	if err := json.Unmarshal(envCallTable, &rows); err != nil {
		return CallKeyResult{}, err
	}
	skipFile := func(name string) string {
		if ext := path.Ext(name); ext != ".go" && ext != ".py" && scriptGrammar(ext) == "" {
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
		out.LookedFor = append(out.LookedFor, CallKeyCallee{Row: row.ID, Dialect: row.Dialect, Callee: row.Module + "." + row.Member})
	}
	for _, file := range scanned.files {
		if file.result == nil {
			continue
		}
		for _, site := range *file.result {
			site.Path = file.path
			out.Sites = append(out.Sites, site)
		}
	}
	return out, nil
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
			unbound := use.module == "" && use.receiver == path.Base(row.Module)
			if row.Dialect != dialect || row.Member != use.member || (use.module != row.Module && !unbound) {
				continue
			}
			span, _ := index.Range(use.start, use.end)
			site := CallKeySite{Row: row.ID, Range: span}
			switch {
			case unbound:
				site.Class = CallKeyUnresolved
			case row.Form == "whole":
				site.Class = CallKeyWhole
			case !use.called || row.KeyArg >= len(use.args) || !use.args[row.KeyArg].literal:
				site.Class = CallKeyComputed
			case row.Form == "template":
				// The literal writes the names it reads: one site for each.
				for _, name := range templateNames(use.args[row.KeyArg].value) {
					named := site
					if named.Class = CallKeyWithheld; printableKey(name) {
						named.Class, named.Key = CallKeyLiteral, name
					}
					sites = append(sites, named)
				}
				continue
			case !printableKey(use.args[row.KeyArg].value):
				site.Class = CallKeyWithheld
			default:
				site.Class, site.Key = CallKeyLiteral, use.args[row.KeyArg].value
			}
			sites = append(sites, site)
		}
	}
	return sites
}

var (
	variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// The issued-token prefixes that are also valid variable names.
	// A prefix needs its token's length, so npm_config_registry stays a name.
	tokenName = regexp.MustCompile(`(?:AKIA|ASIA)[0-9A-Z]{16}|gh[pousr]_[A-Za-z0-9]{36}|github_pat_[A-Za-z0-9]{22}_` +
		`|hf_[A-Za-z0-9]{30}|npm_[A-Za-z0-9]{36}|sk_live_[A-Za-z0-9]{16}`)
)

// printableKey reports whether a literal is a variable name with no credential shape: no issued
// token prefix and no generated run. A generated run is long, has no
// underscore and mixes letters with several digits, or with a digit and both cases.
func printableKey(key string) bool {
	if !variableName.MatchString(key) || tokenName.MatchString(key) {
		return false
	}
	for part := range strings.SplitSeq(key, "_") {
		var digits, lower, upper int
		for _, c := range part {
			switch {
			case c >= '0' && c <= '9':
				digits++
			case c >= 'a' && c <= 'z':
				lower++
			default:
				upper++
			}
		}
		if len(part) >= 16 && lower+upper > 0 && (digits >= 3 || digits > 0 && lower > 0 && upper > 0) {
			return false
		}
	}
	return true
}

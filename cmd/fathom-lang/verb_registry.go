package main

import (
	"context"
	"io"
	"io/fs"
	"maps"
	"slices"
	"strings"
)

// verbRecord is one verb declared in its own file. Usage starts with the verb's synopsis line,
// "  fathom-lang NAME". Each schema name has its file under schemas/.
type verbRecord struct {
	Name, Usage string
	Run         func(ctx context.Context, args []string, in io.Reader, out, errw io.Writer) error
	Schemas     []string
	Provisional bool
}

var verbs = map[string]verbRecord{}

// fixedSchemas are the schema names of the verbs that main.go dispatches itself.
var fixedSchemas = []string{
	"boundaries",
	"capabilities",
	"catalog-import",
	"contract-catalog",
	"contract",
	"delta",
	"gitlab",
	"pathfilters",
	"resources",
	"resources-policies",
	"rollup",
	"treedelta",
	"package-record",

	"extract",
	"rows",
	"at",
	"window",
	"outline",
	"links",
	"links-brief",
	"inventory",
	"check",
	"find",
	"facts",
	"closure",
	"closure-brief",
	"closure-go-packages",
	"closure-rows",
	"cycles",
	"paths",
	"deps",
	"deps-rows",
	"deps-tree",
	"review",
	"review-brief",
	"needs",
	"needs-target",
	"occurrences",
	"pack",
	"annotate",
	"dialects",
	"keys",
	"delta-graphql",
	"delta-cue",
	"archive",
	"catalog-diff",
	"segment",
	"align",
	"roles",
	"compat",
	"pathfilters-changed",
}

// schemaFiles is where cmdSchema reads from.
var schemaFiles fs.ReadFileFS = schemaFS

// registerVerb adds a record. A verb file calls it in a var initializer. A bad record is a programming error, so
// it panics and every test fails.
func registerVerb(v verbRecord) bool {
	if _, ok := verbs[v.Name]; ok {
		panic("verb registered twice: " + v.Name)
	}
	if v.Name == "" || v.Run == nil || len(v.Schemas) == 0 || !strings.HasPrefix(v.Usage, "  fathom-lang "+v.Name) {
		panic("incomplete verb record: " + v.Name)
	}
	taken := schemaNameList()
	for _, s := range v.Schemas {
		if slices.Contains(taken, s) {
			panic("schema name taken: " + s)
		}
		taken = append(taken, s)
	}
	verbs[v.Name] = v
	return true
}

// registeredVerbs returns the records in name order.
func registeredVerbs() []verbRecord {
	var out []verbRecord
	for _, name := range slices.Sorted(maps.Keys(verbs)) {
		out = append(out, verbs[name])
	}
	return out
}

// usageText is the fixed usage followed by each record's.
func usageText() string {
	text := usage
	for _, v := range registeredVerbs() {
		text += "\n" + v.Usage
		if v.Provisional {
			text += "\nfathom-lang " + v.Name + " (provisional: its output may change in a minor release)"
		}
	}
	return text + "\n" + treeBoundsUsage + "\nschema names:\n  " + strings.Join(schemaNameList(), "\n  ")
}

// schemaNameList is the fixed schema names followed by each record's.
func schemaNameList() []string {
	names := slices.Clone(fixedSchemas)
	for _, v := range registeredVerbs() {
		names = append(names, v.Schemas...)
	}
	return names
}

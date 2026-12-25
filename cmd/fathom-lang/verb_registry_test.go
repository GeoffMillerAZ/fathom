package main

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// verbTest is what a verb's test file adds to the test-side lists. Schemas maps each schema name of the verb to the
// row shapes TestSchemasCoverEveryJSONTag holds it to (nil when it has none). Goldens are the runs whose stdout
// TestSchemasAcceptGoldens validates.
type verbTest struct {
	Name    string
	Recipe  string // the cookbook recipe that runs the verb
	Cases   map[string]recipeCase
	Schemas map[string][]verbShape
	Goldens []verbGolden
}

type verbShape struct {
	def  string
	tags []string
}

type verbGolden struct {
	Schema string
	Args   []string
}

var verbTests = map[string]verbTest{}

// registerVerbTest adds one verb's entries. A verb's test file calls it in a var initializer.
func registerVerbTest(v verbTest) bool {
	verbTests[v.Name] = v
	cookbookVerbRecipes[v.Name] = v.Recipe
	for _, name := range slices.Sorted(maps.Keys(v.Schemas)) {
		schemaNames = append(schemaNames, name)
		schemaVerb[name] = v.Name
	}
	return true
}

// publishedVerbs returns the verbs of the usage text and of dispatch, fixed and registered.
func publishedVerbs(src string) (inUsage, dispatched []string) {
	dispatched = dispatchVerbs(src)
	for _, v := range registeredVerbs() {
		dispatched = append(dispatched, v.Name)
	}
	return submatches(usageVerb, usageText()), dispatched
}

type overlayFS struct {
	over fstest.MapFS
	base fs.ReadFileFS
}

func (o overlayFS) Open(name string) (fs.File, error) { return o.base.Open(name) }

func (o overlayFS) ReadFile(name string) ([]byte, error) {
	if f, ok := o.over[name]; ok {
		return f.Data, nil
	}
	return o.base.ReadFile(name)
}

func TestRegisteredVerb(t *testing.T) {
	help, _, _ := runCmd(t, "help", "-all")
	if len(verbs) == 0 && help != usage+"\n" {
		t.Error("help differs from the fixed usage with nothing registered")
	}
	src := readMain(t)
	for _, v := range registeredVerbs() {
		if slices.Contains(dispatchVerbs(src), v.Name) {
			t.Errorf("registered verb %q is also a fixed verb, so it is never dispatched", v.Name)
		}
	}

	oldVerbs, oldFiles := maps.Clone(verbs), schemaFiles
	t.Cleanup(func() { verbs, schemaFiles = oldVerbs, oldFiles })
	const schema = `{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object","required":["n"],"additionalProperties":false,"properties":{"n":{"type":"integer"}}}`
	schemaFiles = overlayFS{fstest.MapFS{"schemas/zz-test.schema.json": {Data: []byte(schema)}}, oldFiles}
	record := verbRecord{
		Name: "zz-test", Usage: "  fathom-lang zz-test N", Schemas: []string{"zz-test"}, Provisional: true,
		Run: func(_ context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
			_, err := fmt.Fprintf(out, "{\"n\":%d}\n", len(args))
			return err
		},
	}
	registerVerb(record)

	out, errw, code := runCmd(t, "zz-test", "a")
	if code != 0 || out != "{\"n\":1}\n" {
		t.Fatalf("dispatch: exit %d, %q %s", code, out, errw)
	}
	help, _, _ = runCmd(t, "help", "-all")
	for _, want := range []string{"\n  fathom-lang zz-test N\n", "fathom-lang zz-test (provisional"} {
		if !strings.Contains(help, want) {
			t.Errorf("usage lacks %q", want)
		}
	}
	printed, errw, code := runCmd(t, "schema", "zz-test")
	if code != 0 {
		t.Fatalf("schema: exit %d: %s", code, errw)
	}
	if err := schemaChecker(t, "zz-test", []byte(printed))([]byte(out)); err != nil {
		t.Errorf("output does not validate: %v", err)
	}
	if _, errw, _ := runCmd(t, "schema"); !strings.Contains(errw, ", or zz-test") {
		t.Errorf("schema list lacks the record: %s", errw)
	}

	inUsage, dispatched := publishedVerbs(src)
	in := verbGuardInput{Usage: inUsage, Dispatch: dispatched, VerbRecipes: maps.Clone(cookbookVerbRecipes), Recipes: parseCookbook(t)}
	if got := strings.Join(verbGuardProblems(in), "\n"); !strings.Contains(got, `"zz-test" is published and has no cookbook recipe`) {
		t.Errorf("the cookbook reader does not see the record: %s", got)
	}

	noSchema, fixedSchema, sameName := record, record, record
	sameName.Schemas = []string{"zz-fresh"}
	noSchema.Name, noSchema.Usage, noSchema.Schemas = "zz-other", "  fathom-lang zz-other", nil
	fixedSchema.Name, fixedSchema.Usage, fixedSchema.Schemas = "zz-other", "  fathom-lang zz-other", []string{"rows"}
	for name, bad := range map[string]verbRecord{"duplicate name": sameName, "no schema": noSchema, "taken schema": fixedSchema} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: registerVerb accepted it", name)
				}
			}()
			registerVerb(bad)
		}()
	}
}

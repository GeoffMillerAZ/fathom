package deps_test

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestJSONDataHasNoImportOrEmbedArcs(t *testing.T) {
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		`{"$ref":"./schema.json","import":"./main.js","embed":["asset"],"extends":"../base.json"}`,
		`{"name":"fixture","dependencies":{"package":"1.0.0"}}`,
		`[1,true,null]`,
		`false`,
	} {
		got, err := reader.ReadFile(t.Context(), fstest.MapFS{}, deps.Input{Path: "data.json"}, []byte(text))
		if err != nil || got.Dialect != "json" || !got.Measured || got.Complete || len(got.Edges) != 0 || len(got.Unknowns) != 0 {
			t.Errorf("JSON data did not give measured empty evidence: %+v, %v", got, err)
		}
		for _, kind := range []deps.Kind{deps.KindImport, deps.KindEmbed} {
			t.Run(string(kind), func(t *testing.T) {
				if !slices.Contains(got.CompleteKinds, kind) {
					t.Errorf("no proof for requested kind %q: %+v", kind, got)
				}
			})
		}
		if !slices.Equal(got.CompleteKinds, []deps.Kind{deps.KindEmbed, deps.KindImport}) {
			t.Errorf("JSON scope differs from the sorted import and embed pair: %+v", got)
		}
	}
	found := slices.ContainsFunc(reader.Dialects(), func(info deps.DialectInfo) bool {
		return info.ID == "json" && info.Measured && slices.Equal(info.Kinds, []deps.Kind{deps.KindEmbed, deps.KindImport})
	})
	if !found {
		t.Fatal("JSON data does not advertise the import and embed scope")
	}
}

func TestMalformedJSONDataReportsSyntaxUnknown(t *testing.T) {
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range [][]byte{[]byte(`{"unfinished":`), []byte(`{} []`), {'"', 0xff, '"'}} {
		got, err := reader.ReadFile(t.Context(), fstest.MapFS{}, deps.Input{Path: "broken.json"}, input)
		if err != nil || got.Complete || len(got.CompleteKinds) != 0 || len(got.Edges) != 0 ||
			!slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Code == deps.UnknownParseError }) {
			t.Errorf("missing parse refusal for invalid JSON: %+v, %v", got, err)
		}
	}
}

func TestJSONDependencyRecord(t *testing.T) {
	var reader deps.Reader
	result, err := reader.ReadFile(t.Context(), fstest.MapFS{}, deps.Input{Path: "data.json"}, []byte(`{"$ref":"./schema.json"}`))
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/tsjs/json-data.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(append(body, '\n'), want) {
		t.Fatalf("JSON evidence differs from the golden:\n%s", body)
	}
}

func TestJavaScriptImportReachesJSONData(t *testing.T) {
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	repo := fstest.MapFS{
		"main.cjs":      {Data: []byte("require('./schema.json');\nrequire('./package.json');\n")},
		"package.json":  {Data: []byte(`{"name":"fixture","dependencies":{"external-example":"1.0.0"}}`)},
		"schema.json":   {Data: []byte(`{"$ref":"./other.json","embed":"./asset.bin"}`)},
		"tsconfig.json": {Data: []byte(`{"compilerOptions":{"module":"node16","resolveJsonModule":true}}`)},
	}
	files, err := reader.ReadFiles(t.Context(), repo, []deps.Input{
		{Path: "main.cjs"}, {Path: "package.json"}, {Path: "schema.json"},
	})
	if err != nil || len(files) != 3 {
		t.Fatalf("read closure fixture: %+v, %v", files, err)
	}
	if got := tsjsTargets(files[0], deps.KindImport); !files[0].Complete ||
		!slices.Equal(got, []string{"schema.json", "package.json"}) {
		t.Fatalf("JavaScript import evidence: %+v", files[0])
	}
	for _, leaf := range files[1:] {
		if leaf.Dialect != "json" || !leaf.Measured || leaf.Complete ||
			!slices.Equal(leaf.CompleteKinds, []deps.Kind{deps.KindEmbed, deps.KindImport}) ||
			len(leaf.Edges) != 0 || len(leaf.Unknowns) != 0 {
			t.Errorf("invalid JSON leaf evidence: %+v", leaf)
		}
	}
}

func TestJSONScopeKeepsExistingDependencyRecordEncoding(t *testing.T) {
	var reader deps.Reader
	got, err := reader.ReadFile(t.Context(), fstest.MapFS{}, deps.Input{Path: "app.js"}, []byte("export {};\n"))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(got)
	const want = `{"path":"app.js","dialect":"javascript","measured":true,"trusted":false,"complete":true,"edges":[],"unknowns":[]}`
	if err != nil || string(encoded) != want {
		t.Fatalf("historical JavaScript record differs: %s, %v", encoded, err)
	}
}

func TestJSONNestingLimit(t *testing.T) {
	const limit = 10_000
	array := func(depth int) string {
		return strings.Repeat("[", depth) + "0" + strings.Repeat("]", depth)
	}
	escaped, err := json.Marshal(`escaped\" quote ` + strings.Repeat("[{", limit+1))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		data string
		code deps.UnknownCode
	}{
		{"at limit", array(limit), ""},
		{"past limit", array(limit + 1), deps.UnknownReadLimit},
		{"quoted delimiters", string(escaped), ""},
		{"trailing value", "{} " + array(limit+1), deps.UnknownParseError},
		{"syntax before prospective depth limit", "{" + strings.Repeat("[", limit+1), deps.UnknownParseError},
		{"syntax at prospective depth limit", strings.Repeat("[", limit-1) + "{[[", deps.UnknownParseError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reader deps.Reader
			got, err := reader.ReadFile(t.Context(), fstest.MapFS{}, deps.Input{Path: "data.json"}, []byte(tc.data))
			if err != nil || got.Complete || len(got.Edges) != 0 {
				t.Fatalf("invalid JSON dependency result: %+v, %v", got, err)
			}
			if tc.code == "" {
				if len(got.Unknowns) != 0 || !slices.Equal(got.CompleteKinds, []deps.Kind{deps.KindEmbed, deps.KindImport}) {
					t.Fatalf("valid bounded JSON lost scope: %+v", got)
				}
				return
			}
			if len(got.CompleteKinds) != 0 || len(got.Unknowns) != 1 || got.Unknowns[0].Code != tc.code {
				t.Fatalf("want %s with no scope, got %+v", tc.code, got)
			}
		})
	}
}

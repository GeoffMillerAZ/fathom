package view_test

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func envPrograms(t *testing.T, fsys fs.FS, tree view.TreeResult) view.EnvPrograms {
	t.Helper()
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	return compose.EnvPrograms(t.Context(), fsys, tree.Files, reader)
}

// A joined key and a key that no code reads have no other reason to be unknown.
const joined = "unknown status-withdrawn"

func envFiles(files map[string]string) fstest.MapFS {
	out := fstest.MapFS{}
	for name, body := range files {
		out[name] = &fstest.MapFile{Data: []byte(body)}
	}
	return out
}

// envPairs lists writer path, reader path and program of each pair of a key.
func envPairs(got view.EnvJoinResult, key string) []string {
	var out []string
	for _, row := range got.Keys {
		if row.Key != key {
			continue
		}
		for _, c := range row.Candidates {
			out = append(out, row.Writers[c.Writer].Owner+" "+row.Readers[c.Reader].Path+" "+c.Program)
		}
	}
	return out
}

const envTwoServices = "services:\n" +
	"  a:\n    build: ./a\n    environment:\n      - PORT=1\n      - ONLY_B=1\n" +
	"  b:\n    build: ./b\n    environment:\n      - PORT=2\n" +
	"  c:\n    image: example.test/c\n    environment:\n      - OTHER=1\n"

const envPy = "FROM python\nCOPY . .\n"

func TestJoinEnvKeysPerProgram(t *testing.T) {
	got := envJoin(t, envFiles(map[string]string{
		"compose.yaml":     envTwoServices,
		"a/Dockerfile":     envPy,
		"a/app.py":         "import os\nos.environ['PORT']\n",
		"a/test_app.py":    "import os\nos.environ['IN_TEST']\n",
		"a/Dockerfile.env": "",
		"b/Dockerfile":     envPy + "ENV IN_TEST=1 ONLY_B=1\n",
		"b/app.py":         "import os\nos.environ['PORT']\nos.environ['ONLY_B']\nos.environ[os.name]\n",
	}))
	for key, want := range map[string][]string{
		"PORT": {
			"compose.a a/app.py same", "compose.a b/app.py other",
			"compose.b a/app.py other", "compose.b b/app.py same",
		},
		"ONLY_B": {"compose.a b/app.py other", "Dockerfile.python b/app.py same"},
	} {
		pairs := envPairs(got, key)
		slices.Sort(pairs)
		slices.Sort(want)
		if !slices.Equal(pairs, want) {
			t.Errorf("%s: %q, want %q", key, pairs, want)
		}
	}
	answers := envAnswers(got)
	// The gap in program b does not count against a writer of program a, and
	// an image the tree does not build stays unknown.
	for key, want := range map[string]string{"PORT": joined, "ONLY_B": joined, "IN_TEST": "unknown program-not-linked"} {
		if answers[key] != want {
			t.Errorf("%s: %q, want %q", key, answers[key], want)
		}
	}
	if !strings.Contains(answers["OTHER"], "image-not-built") {
		t.Errorf("OTHER: %q", answers["OTHER"])
	}
}

func TestJoinEnvKeysGapInAnotherProgram(t *testing.T) {
	got := envAnswers(envJoin(t, envFiles(map[string]string{
		"compose.yaml": "services:\n  a:\n    build: ./a\n    environment:\n      - UNREAD=1\n  b:\n    build: ./b\n    environment:\n      - UNREAD_B=1\n",
		"a/Dockerfile": envPy,
		"a/app.py":     "import os\nos.environ['X']\n",
		"b/Dockerfile": envPy,
		"b/app.py":     "import os\nos.environ[os.name]\n",
	})))
	if got["UNREAD"] != joined || got["UNREAD_B"] != "unknown computed-read" {
		t.Errorf("%q", got)
	}
	// A manifest gap of another program does not hide a writer from a reader.
	got = envAnswers(envJoin(t, envFiles(map[string]string{
		"compose.yaml": "services:\n  a:\n    build: ./a\n  b:\n    build: ./b\n    env_file: x.env\n",
		"a/Dockerfile": envPy,
		"a/app.py":     "import os\nos.environ['X']\n",
		"b/Dockerfile": envPy,
		"b/app.py":     "import os\nos.environ['Y']\n",
	})))
	if got["X"] != "read-unmatched" || got["Y"] != "unknown set-unread" {
		t.Errorf("%q", got)
	}
}

func TestJoinEnvKeysGoNarrowedToImports(t *testing.T) {
	main := func(extra string) string {
		return "package main\n\nimport (\n\t\"os\"\n\t\"example.test/m/used\"\n)\n\nfunc main() { os.Getenv(\"" + extra + "\"); used.F() }\n"
	}
	pkg := func(name, key string) string {
		return "package " + name + "\n\nimport \"os\"\n\nfunc F() { os.Getenv(\"" + key + "\") }\n"
	}
	got := envJoin(t, envFiles(map[string]string{
		"compose.yaml":    "services:\n  a:\n    build: .\n    environment:\n      - MAIN=1\n      - USED=1\n      - UNUSED=1\n      - TESTED=1\n",
		"Dockerfile":      "FROM golang AS build\nWORKDIR /src\nCOPY . .\nRUN CGO_ENABLED=0 go build -o /app ./cmd/a\nFROM alpine\nCOPY --from=build /app /app\n",
		"go.mod":          "module example.test/m\n\ngo 1.22\n",
		"cmd/a/main.go":   main("MAIN"),
		"used/used.go":    pkg("used", "USED"),
		"unused/u.go":     pkg("unused", "UNUSED"),
		"used/u_test.go":  "package used\n\nimport \"os\"\n\nfunc g() { os.Getenv(\"TESTED\") }\n",
		"cmd/b/main.go":   "package main\n\nfunc main() {}\n",
		"unused/extra.go": "package unused\n",
	}))
	answers := envAnswers(got)
	for key, want := range map[string]string{"MAIN": joined, "USED": joined, "UNUSED": "unknown program-not-linked", "TESTED": "unknown program-not-linked"} {
		if answers[key] != want {
			t.Errorf("%s: %q, want %q", key, answers[key], want)
		}
	}
}

// A script copied in the build stage may reach the last stage, so it stays in a
// narrowed program and its gap counts.
func TestJoinEnvKeysGoNarrowedKeepsStagedScript(t *testing.T) {
	got := envAnswers(envJoin(t, envFiles(map[string]string{
		"compose.yaml":  "services:\n  a:\n    build: .\n    environment:\n      - FROM_SCRIPT=1\n",
		"Dockerfile":    "FROM golang AS build\nWORKDIR /src\nCOPY . .\nRUN go build -o /app ./cmd/a\nFROM alpine\nCOPY --from=build /src/run.sh /src/run.sh\nCOPY --from=build /app /app\n",
		"run.sh":        "echo \"$FROM_SCRIPT\"\n",
		"cmd/a/main.go": "package main\n\nfunc main() {}\n",
	})))
	if got["FROM_SCRIPT"] != "unknown source-no-reader" {
		t.Errorf("FROM_SCRIPT: %q", got["FROM_SCRIPT"])
	}
}

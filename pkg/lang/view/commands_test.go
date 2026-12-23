package view_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func commandTree(files map[string]string) fstest.MapFS {
	out := fstest.MapFS{}
	for name, src := range files {
		out[name] = &fstest.MapFile{Data: []byte(src)}
	}
	return out
}

func commandLines(report view.CommandsReport) []string {
	var out []string
	for _, c := range report.Commands {
		name := c.Name
		if name == "" {
			name = "?" + c.NameUnknown
		}
		dir := c.Dir
		if dir == "" {
			dir = "?" + c.DirUnknown
		}
		out = append(out, fmt.Sprintf("%s %s %s:%d %s %s %v", c.Entry, name, c.File, c.Line, dir, c.Kind, c.Callable))
	}
	return out
}

func commandGaps(report view.CommandsReport) []string {
	var out []string
	for _, f := range report.Files {
		for _, g := range f.Gaps {
			out = append(out, fmt.Sprintf("%s %s %s:%d %s", f.Path, f.Status, g.File, g.Line, g.Reason))
		}
	}
	return out
}

func checkCommands(t *testing.T, files map[string]string, commands, gaps []string) view.CommandsReport {
	t.Helper()
	report := view.ReadCommands(context.Background(), commandTree(files), view.TreeOptions{})
	if got := commandLines(report); !slices.Equal(got, commands) {
		t.Errorf("commands:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(commands, "\n"))
	}
	if got := commandGaps(report); !slices.Equal(got, gaps) {
		t.Errorf("gaps:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(gaps, "\n"))
	}
	return report
}

func TestReadCommandsNPM(t *testing.T) {
	report := checkCommands(t, map[string]string{
		"web/package.json":              "{\n \"name\": \"w\",\n \"scripts\": {\n  \"build\": \"SECRET\",\n  \"prebuild\": \"x\",\n  \"n\": 1\n }\n}\n",
		"bad/package.json":              "{",
		"node_modules/dep/package.json": `{"scripts":{"no":"x"}}`,
		"justfile":                      "a:\n",
		"web/node_modules/a/Makefile":   "no:\n",
		"tools/common.mk":               "x:\n",
	}, []string{
		"web/package.json build web/package.json:4 web  true",
		"web/package.json prebuild web/package.json:5 web  true",
	}, []string{
		"bad/package.json unknown bad/package.json:0 invalid-json",
		"web/package.json partial web/package.json:6 script-not-string",
	})
	data, err := json.Marshal(report)
	if err != nil || strings.Contains(string(data), "SECRET") {
		t.Fatalf("command text left the reader: %s %v", data, err)
	}
	if want := []view.UnreadCommandFile{{Kind: "just", Path: "justfile"}, {Kind: "make-fragment", Path: "tools/common.mk"}}; !slices.Equal(report.NotRead, want) {
		t.Errorf("not read: %v", report.NotRead)
	}
}

func TestReadCommandsTaskIncludes(t *testing.T) {
	checkCommands(t, map[string]string{
		"Taskfile.yml": `version: "3"
includes:
  plain: ./a
  dirred:
    taskfile: ./a
    dir: ./a
    internal: true
  flat:
    taskfile: ./parts/flat.yml
    flatten: true
    excludes: [gone, "in:*"]
tasks:
  one: echo
  two: [echo]
  hidden:
    internal: true
    dir: sub
  "{{.X}}": echo
  var:
    dir: "{{.ROOT_DIR}}/x"
`,
		"a/Taskfile.yml": "version: \"3\"\ntasks:\n  t: echo\n  d:\n    dir: deep\n",
		"parts/flat.yml": "version: \"3\"\nincludes:\n  in: ./in.yml\ntasks:\n  f: echo\n  gone: echo\n",
		"parts/in.yml":   "version: \"3\"\ntasks:\n  deep: echo\n",
	}, []string{
		"Taskfile.yml ?variable Taskfile.yml:18 .  true",
		"Taskfile.yml dirred:d a/Taskfile.yml:4 a/deep  false",
		"Taskfile.yml dirred:t a/Taskfile.yml:3 a  false",
		"Taskfile.yml f parts/flat.yml:5 .  true",
		"Taskfile.yml hidden Taskfile.yml:15 sub  false",
		"Taskfile.yml one Taskfile.yml:13 .  true",
		"Taskfile.yml plain:d a/Taskfile.yml:4 deep  true",
		"Taskfile.yml plain:t a/Taskfile.yml:3 .  true",
		"Taskfile.yml two Taskfile.yml:14 .  true",
		"Taskfile.yml var Taskfile.yml:19 ?variable  true",
		"a/Taskfile.yml d a/Taskfile.yml:4 a/deep  true",
		"a/Taskfile.yml t a/Taskfile.yml:3 a  true",
	}, []string{
		"Taskfile.yml partial Taskfile.yml:18 variable-name",
	})
}

func TestReadCommandsTaskIncludeNotRead(t *testing.T) {
	checkCommands(t, map[string]string{
		"Taskfile.yml": `version: "3"
includes:
  a: "{{.DIR}}/a.yml"
  b: https://example.com/t.yml
  c: ./missing
  d: ../up
  e: ./env.yml
  f: ./Taskfile.yml
`,
		"env.yml": "version: \"3\"\ndotenv: [x]\n",
	}, nil, []string{
		"Taskfile.yml partial Taskfile.yml:3 include-variable",
		"Taskfile.yml partial Taskfile.yml:4 include-remote",
		"Taskfile.yml partial Taskfile.yml:5 include-not-in-tree",
		"Taskfile.yml partial Taskfile.yml:6 include-outside-root",
		"Taskfile.yml partial Taskfile.yml:7 include-dotenv",
		"Taskfile.yml partial Taskfile.yml:8 include-limit",
	})
}

func TestReadCommandsMake(t *testing.T) {
	checkCommands(t, map[string]string{
		"c/Makefile": `X := a:b
export Y = 1
.PHONY: all clean
all: out.txt ; @echo
out.txt::
	echo a: b
out.txt::
%.o: %.c
include rules.mk
t: CFLAGS := -g
define body
no: x
endef
`,
		"c/rules.mk": "extra other &: ; @echo\n",
	}, []string{
		"c/Makefile %.o c/Makefile:8 c pattern false",
		"c/Makefile all c/Makefile:3 c phony true",
		"c/Makefile clean c/Makefile:3 c phony true",
		"c/Makefile extra c/rules.mk:1 c file true",
		"c/Makefile other c/rules.mk:1 c file true",
		"c/Makefile out.txt c/Makefile:5 c file true",
	}, nil)
}

func TestReadCommandsMakeGaps(t *testing.T) {
	checkCommands(t, map[string]string{
		"p/Makefile": ".PHONY: *\n",
		"q/Makefile": "%:\n\t@x\n",
		"Makefile":   "$(BIN): x\nifdef A\nb:\nendif\n$(eval $(call r))\n-include .env\ninclude $(D)/x.mk\n",
	}, []string{
		"Makefile ?variable Makefile:1 .  true",
		"Makefile b Makefile:3 . file true",
		"q/Makefile % q/Makefile:1 q pattern false",
	}, []string{
		"Makefile partial Makefile:1 variable-name",
		"Makefile partial Makefile:3 conditional-rule",
		"Makefile partial Makefile:5 generated-rules",
		"Makefile partial Makefile:6 include-not-in-tree",
		"Makefile partial Makefile:7 include-variable",
		"p/Makefile partial p/Makefile:1 variable-phony",
		"q/Makefile partial q/Makefile:1 match-anything-rule",
	})
}

func TestReadCommandsRepeats(t *testing.T) {
	files := map[string]string{"Makefile": "a b c:\n", "Taskfile.yml": "tasks: {z: x, a: y}\n", "package.json": `{"scripts":{"b":"","a":""}}`}
	first, _ := json.Marshal(view.ReadCommands(context.Background(), commandTree(files), view.TreeOptions{}))
	for range 5 {
		next, _ := json.Marshal(view.ReadCommands(context.Background(), commandTree(files), view.TreeOptions{}))
		if string(next) != string(first) {
			t.Fatalf("output changed: %s %s", first, next)
		}
	}
}

// commandsRegressionFloor is the share of the fixtures' native commands that
// lie in files read whole, as measured. It is not the bar of LP2-74a.
const commandsRegressionFloor = 1.0

// The fixtures' listings and printed directories come from npm, task and make,
// recorded by calibration/oracles/lang-library/lp2-74a/oracle.py record.
func TestCommandsAgreeWithNativeListings(t *testing.T) {
	src, err := os.ReadFile("testdata/commands.native.json")
	if err != nil {
		t.Fatal(err)
	}
	var native []struct {
		Tool, Entry     string
		Names, Callable []string
		Phony, File     []string
		Dirs            map[string]string
	}
	if err := json.Unmarshal(src, &native); err != nil {
		t.Fatal(err)
	}
	report := view.ReadCommands(context.Background(), os.DirFS("testdata/commands"), view.TreeOptions{})
	if len(native) != len(report.Files) {
		t.Fatalf("%d native listings, %d files", len(native), len(report.Files))
	}
	read := map[string]bool{}
	for _, file := range report.Files {
		read[file.Tool+" "+file.Path] = file.Status == view.CommandFileRead
	}
	total, whole := 0, 0
	for _, want := range native {
		total += len(want.Names)
		if read[want.Tool+" "+want.Entry] {
			whole += len(want.Names)
		}
		var names, callable, phony, files []string
		for _, c := range report.Commands {
			if c.Entry != want.Entry || c.Tool != want.Tool {
				continue
			}
			names = append(names, c.Name)
			switch c.Kind {
			case view.MakePhony:
				phony = append(phony, c.Name)
			case view.MakeFile:
				files = append(files, c.Name)
			}
			// The native tools run a pattern's matches, not its name.
			if c.Callable || c.Kind == view.MakePattern {
				callable = append(callable, c.Name)
			}
			if dir, ok := want.Dirs[c.Name]; ok && dir != c.Dir {
				t.Errorf("%s %s runs in %q, the tool printed %q", want.Entry, c.Name, c.Dir, dir)
			}
		}
		if !slices.Equal(names, want.Names) {
			t.Errorf("%s names:\n%v\nwant:\n%v", want.Entry, names, want.Names)
		}
		if !slices.Equal(phony, want.Phony) {
			t.Errorf("%s phony:\n%v\nwant:\n%v", want.Entry, phony, want.Phony)
		}
		if !slices.Equal(files, want.File) {
			t.Errorf("%s file:\n%v\nwant:\n%v", want.Entry, files, want.File)
		}
		if !slices.Equal(callable, want.Callable) {
			t.Errorf("%s callable:\n%v\nwant:\n%v", want.Entry, callable, want.Callable)
		}
	}
	if total == 0 || float64(whole)/float64(total) < commandsRegressionFloor {
		t.Errorf("%d of %d native commands lie in files read whole, under the floor %v", whole, total, commandsRegressionFloor)
	}
}

// A command file the scan failed on is reported with its reason. It is not
// shadowed, and it still shadows the files after it.
func TestReadCommandsMaxFileBytes(t *testing.T) {
	long := strings.Repeat("#", 100) + "\n"
	report := view.ReadCommands(context.Background(), commandTree(map[string]string{
		"GNUmakefile":  "a:\n" + long,
		"Makefile":     "b:\n",
		"Taskfile.yml": long,
		"package.json": long,
	}), view.TreeOptions{MaxFileBytes: 64})
	want := []string{
		"GNUmakefile unknown GNUmakefile:0 file-byte-limit",
		"Taskfile.yml unknown Taskfile.yml:0 file-byte-limit",
		"package.json unknown package.json:0 file-byte-limit",
	}
	if got := commandGaps(report); !slices.Equal(got, want) {
		t.Errorf("gaps: %v", got)
	}
	if got := commandLines(report); len(got) != 0 {
		t.Errorf("commands: %v", got)
	}
	if want := []view.UnreadCommandFile{{Kind: "shadowed-make", Path: "Makefile"}}; !slices.Equal(report.NotRead, want) {
		t.Errorf("not read: %v", report.NotRead)
	}
}

func TestReadCommandsMakeConditionalPhony(t *testing.T) {
	report := checkCommands(t, map[string]string{
		"Makefile": "ifdef A\n.PHONY: build only\nendif\nbuild:\n",
	}, []string{
		"Makefile build Makefile:2 .  true",
		"Makefile only Makefile:2 .  true",
	}, []string{"Makefile partial Makefile:2 conditional-rule"})
	for _, c := range report.Commands {
		if c.KindUnknown != "condition" {
			t.Errorf("%s: kind unknown %q", c.Name, c.KindUnknown)
		}
	}
}

func TestReadCommandsMakeSuffixes(t *testing.T) {
	checkCommands(t, map[string]string{
		"Makefile":   ".env.local:\n.c.o:\n.in.out:\n.SUFFIXES: .in\n",
		"b/Makefile": ".SUFFIXES:\n.c.o:\n",
	}, []string{
		"Makefile .c.o Makefile:2 . pattern false",
		"Makefile .env.local Makefile:1 . file true",
		"Makefile .in.out Makefile:3 . pattern false",
		"b/Makefile .c.o b/Makefile:2 b file true",
	}, nil)
}

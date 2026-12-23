package extractor

import (
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func bazelFetched(file, src string) []string {
	facts, unresolved := readBazelFetches(file, []byte(src))
	var out []string
	for _, f := range facts {
		out = append(out, strings.TrimPrefix(f.Key, "bazel.fetch.")+"="+f.Value+"@"+strconv.Itoa(f.Line))
	}
	for _, u := range unresolved {
		out = append(out, u.Reason+"@"+strconv.Itoa(u.Line))
	}
	return out
}

func TestReadBazelFetches(t *testing.T) {
	for _, tc := range []struct {
		name, file, src string
		want            []string
	}{
		{"shadowed", "a.bzl", "load(\":x.bzl\", http_archive = \"other\")\nhttp_archive(name = \"a\")\n", nil},
		{"own def", "a.bzl", "def http_file(name):\n    pass\n\nhttp_file(name = \"a\")\n", nil},
		{"native past own def", "a.bzl", "def http_jar(name):\n    native.http_jar(name = name)\n", []string{"0.rule=http_jar@2", "0.integrity=none@2"}},
		{"override outside a module", "a.bzl", "git_override(module_name = \"g\")\n", nil},
		{"mention", "a.bzl", "print(http_archive)\nx.http_file(name = \"a\")\n", nil},
		{"new git repository", "a.bzl", "new_git_repository(name = \"a\", branch = \"main\")\n", []string{"0.rule=new_git_repository@1", "0.name=a@1", "0.integrity=none@1"}},
		{"rule bound by assignment", "a.bzl", "_ha = http_archive\n_ha(name = \"c\")\n", []string{"0.rule=http_archive@2", "0.name=c@2", "0.integrity=none@2"}},
		{"new git repository at a commit", "a.bzl", "new_git_repository(name = \"a\", commit = \"0123456789012345678901234567890123456789\")\n", []string{"0.rule=new_git_repository@1", "0.name=a@1", "0.integrity=commit@1"}},
		{"rule chosen by a branch", "a.bzl", "def f(g):\n    if g:\n        r = git_repository\n    else:\n        r = http_archive\n    r(name = \"a\")\n", []string{"expression@6"}},
		{"rule bound in a function", "a.bzl", "def deps():\n    _ha = http_archive\n    _ha(name = \"x\")\n", []string{"expression@3"}},
		{"rule bound twice", "a.bzl", "r = http_archive\nr = other\nr(name = \"x\")\n", []string{"expression@3"}},
		{"rule bound through a name", "a.bzl", "def f():\n    a = http_jar\n    b = a if x else y\n    b(name = \"x\")\n", []string{"expression@4"}},
		{"maybe given a nested name", "a.bzl", "def f():\n    r = http_archive\n    maybe(r, name = \"x\")\n", []string{"expression@3"}},
		{"commit that is no hash", "a.bzl", "git_repository(name = \"a\", commit = \"main\")\n", []string{"0.rule=git_repository@1", "0.name=a@1", "0.integrity=unknown@1"}},
		{"computed name", "a.bzl", "http_jar(name = N)\n", []string{"0.rule=http_jar@1", "0.integrity=none@1"}},
		{"syntax error", "a.bzl", "http_jar(name = \"a\", sha256 = \"ab\")\ndef (:\n", []string{"0.rule=http_jar@1", "0.name=a@1", "0.integrity=unknown@1", "parse-error@2"}},
	} {
		if got := bazelFetched(tc.file, tc.src); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// native.json is what buildtools reads in the same files. The program in
// calibration/oracles/lang-library/lp2-55d records it.
func TestBazelFetchesAgreeWithBuildtools(t *testing.T) {
	type call struct {
		Line      int    `json:"line"`
		Rule      string `json:"rule"`
		Name      string `json:"name"`
		Integrity string `json:"integrity"`
	}
	raw, err := os.ReadFile("testdata/bazelfetch/native.json")
	if err != nil {
		t.Fatal(err)
	}
	var native map[string][]call
	if err := json.Unmarshal(raw, &native); err != nil {
		t.Fatal(err)
	}
	if len(native) == 0 {
		t.Fatal("no native files")
	}
	for file, want := range native {
		src, err := os.ReadFile("testdata/bazelfetch/" + file)
		if err != nil {
			t.Fatal(err)
		}
		facts, unresolved := readBazelFetches(file, src)
		var got []call
		for _, f := range facts {
			field := f.Key[strings.LastIndexByte(f.Key, '.')+1:]
			switch field {
			case "rule":
				got = append(got, call{Line: f.Line, Rule: f.Value})
			case "name":
				got[len(got)-1].Name = f.Value
			case "integrity":
				got[len(got)-1].Integrity = f.Value
			}
		}
		if len(unresolved) != 0 || !slices.Equal(got, want) {
			t.Errorf("%s: got %+v %+v, want %+v", file, got, unresolved, want)
		}
	}
}

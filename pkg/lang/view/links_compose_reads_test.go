package view

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The native answer is what `docker compose config --format json
// --no-env-resolution` (v5.8.1) gives for the fixture, as service or
// declaration name and tree-relative path, each once.
func TestComposeFileReadLinksAgreeWithConfig(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	tree := os.DirFS("testdata/compose-reads")
	var files []FileResult
	err = fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		src, err := fs.ReadFile(tree, name)
		if err != nil {
			return err
		}
		result, err := reader.Extract(context.Background(), lang.File{Path: name, Src: src})
		files = append(files, FileResult{Path: name, Src: src, Result: result})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/compose-reads-native.json")
	if err != nil {
		t.Fatal(err)
	}
	var native []struct{ From, Path string }
	if err := json.Unmarshal(raw, &native); err != nil {
		t.Fatal(err)
	}
	var want, got []string
	for _, ref := range native {
		want = append(want, ref.From+" "+ref.Path)
	}
	for _, l := range Links(files) {
		if l.Edge != "reads" {
			continue
		}
		end := l.To
		if end == nil {
			end = l.Target
		}
		if end == nil {
			// The optional env file that is absent is the one unknown.
			if l.Reason != "target-not-in-tree" || l.Line != 24 {
				t.Errorf("unknown: %+v", l)
			}
			got = append(got, l.From.Key[strings.LastIndex(l.From.Key, ".")+1:]+" absent.env")
			continue
		}
		if l.Status != "linked" {
			t.Errorf("not linked: %+v", l)
		}
		got = append(got, l.From.Key[strings.LastIndex(l.From.Key, ".")+1:]+" "+end.Path)
	}
	slices.Sort(want)
	slices.Sort(got)
	// web reads conf/nginx.conf as a bind and cfg as a config: both are written.
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestComposeReadLinksUnknownAndMissing(t *testing.T) {
	plain := func(name string) FileResult {
		return FileResult{Path: name, Src: []byte{}, Result: lang.Result{Skipped: lang.SkipUnclassified}}
	}
	compose := func(name, src string) FileResult { return namesFile(name, "docker-compose", src) }
	const base = `services:
  a:
    env_file:
      - ${ENV}.env
      - /etc/a.env
      - ../../up.env
      - .env
      - gone.env
      - {path: opt.env, required: false}
      - conf
    label_file: gone.labels
    volumes:
      - ~/x:/x
      - /abs:/abs
      - ./made-by-compose:/m
      - ${DIR:-./d}:/d
      - ${DIR}/sub:/e
      - named:/n
      - data_${N}:/n2
      - {type: volume, source: named, target: /v}
      - {type: bind, source: conf, target: /c}
      - ./conf:/k
configs:
  c: {file: gone.conf}
secrets:
  s: {environment: TOKEN}
`
	for _, tc := range []struct {
		name  string
		files []FileResult
		want  []string
	}{
		{"reasons", []FileResult{
			compose("p/compose.yaml", base), plain("p/conf/f"),
			{Path: ".gitignore", Src: []byte(".env\n"), Result: lang.Result{Skipped: lang.SkipUnclassified}},
		}, []string{
			"4 unknown needs-render", "5 unknown outside-tree", "6 unknown outside-tree",
			"7 unknown target-not-in-tree", "8 missing p/gone.env", "9 unknown target-not-in-tree",
			"10 unknown directory-target", "11 missing p/gone.labels",
			"13 unknown outside-tree", "14 unknown outside-tree", "15 unknown target-not-in-tree",
			"16 unknown needs-render", "17 unknown needs-render",
			"21 linked p/conf", "22 linked p/conf", "24 missing p/gone.conf",
		}},
		{"override beside the base", []FileResult{
			compose("compose.yaml", `services:
  a:
    env_file: a.env
    volumes: ["./a:/a", "./b:/b"]
configs:
  c: {file: a.env}
`),
			compose("compose.override.yaml", `services:
  a:
    volumes: ["./b:/a"]
configs:
  c: {file: b}
`),
			plain("a.env"), plain("a"), plain("b"),
		}, []string{
			"3 linked b", "5 linked b",
			"3 linked a.env", "4 unknown merged-configuration", "4 linked b", "6 unknown merged-configuration",
		}},
		{"included under another project directory", []FileResult{
			compose("compose.yaml", "include:\n  - {path: sub/c.yaml, project_directory: .}\n"),
			compose("sub/c.yaml", "services:\n  a:\n    env_file: a.env\n"),
		}, []string{"3 unknown merged-configuration"}},
		{"parse error", []FileResult{compose("compose.yaml", "a: [")}, []string{"1 unknown parse-error"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, l := range Links(tc.files) {
				if l.Edge != "reads" {
					continue
				}
				end := l.Reason
				if l.To != nil {
					end = l.To.Path
				} else if l.Target != nil {
					end = l.Target.Path
				}
				got = append(got, fmt.Sprintf("%d %s %s", l.Line, l.Status, end))
			}
			slices.Sort(got)
			slices.Sort(tc.want)
			if !slices.Equal(got, tc.want) {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

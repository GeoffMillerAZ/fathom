package change

import (
	"context"
	"fmt"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const flipSHA = "0123456789012345678901234567890123456789"

func flipTree(refs ...string) fstest.MapFS {
	body := "on: push\njobs:\n  a:\n    runs-on: x\n    steps:\n"
	for _, ref := range refs {
		body += "      - uses: " + ref + "\n"
	}
	return fstest.MapFS{".github/workflows/ci.yml": {Data: []byte(body)}}
}

// flipLines is one line per site: name#occurrence, flips as from>to(after,at], unknown spans as first-last:reason.
func flipLines(f Flips) []string {
	var out []string
	for _, s := range f.Sites {
		line := fmt.Sprintf("%s#%d", s.Name, s.Occurrence)
		for _, p := range s.Flips {
			line += fmt.Sprintf(" %s>%s(%d,%d]", p.From, p.To, p.After, p.At)
		}
		for _, u := range s.Unknown {
			line += fmt.Sprintf(" %d-%d:%s", u.First, u.Last, u.Reason)
		}
		out = append(out, line)
	}
	return out
}

func findPins(trees ...fs.FS) Flips {
	steps := make([]Step, len(trees))
	for i, tree := range trees {
		steps[i] = Step{Label: fmt.Sprint(i), Tree: tree}
	}
	return FindFlips(context.Background(), steps, Pinned())
}

func TestFindFlips(t *testing.T) {
	pin, tag := "o/a@"+flipSHA, "o/a@v4"
	broken := fstest.MapFS{".github/workflows/ci.yml": {Data: []byte("jobs: [\n")}}
	for _, c := range []struct {
		name  string
		trees []fs.FS
		want  []string
	}{
		{"one tree", []fs.FS{flipTree(tag)}, []string{"o/a#1"}},
		{"flips twice", []fs.FS{flipTree(tag), flipTree(pin), flipTree(tag)}, []string{"o/a#1 no>yes(0,1] yes>no(1,2]"}},
		{"unreadable step", []fs.FS{flipTree(tag), broken, flipTree(pin)}, []string{"o/a#1 no>yes(0,2] 1-1:incomplete"}},
		{"unread tree", []fs.FS{flipTree(tag), nil, flipTree(pin)}, []string{"o/a#1 no>yes(0,2] 1-1:tree-unreadable"}},
		{"unknown hides no flip", []fs.FS{flipTree(pin), broken, flipTree(pin)}, []string{"o/a#1 1-1:incomplete"}},
		{"two flips around an unknown", []fs.FS{flipTree(tag), flipTree(pin), broken, flipTree(tag)},
			[]string{"o/a#1 no>yes(0,1] yes>no(1,3] 2-2:incomplete"}},
		{"vanishes and returns", []fs.FS{flipTree(tag), flipTree("o/b@v1"), flipTree(pin)},
			[]string{"o/a#1 no>yes(0,2] 1-1:site-absent", "o/b#1 0-0:site-absent 2-2:site-absent"}},
		{"occurrence among equals", []fs.FS{flipTree(tag, tag), flipTree(tag, pin)}, []string{"o/a#1", "o/a#2 no>yes(0,1]"}},
		{"expression", []fs.FS{flipTree("o/a@${{ env.V }}")}, []string{"#1 0-0:expression"}},
	} {
		if got := flipLines(findPins(c.trees...)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestFindFlipsReadsOnceAndSaysWhatItSkipped(t *testing.T) {
	image := func(ref string) fstest.MapFS {
		tree := flipTree("o/a@v1")
		tree["Dockerfile"] = &fstest.MapFile{Data: []byte("FROM " + ref + "\n")}
		tree["link/Dockerfile"] = &fstest.MapFile{Data: []byte("x"), Mode: fs.ModeSymlink}
		return tree
	}
	got := findPins(image("golang:1"), image("golang:1@sha256:"+strings.Repeat("a", 64)))
	if got.FilesRead != 3 || got.FilesReused != 1 {
		t.Errorf("read %d reused %d, want 3 and 1", got.FilesRead, got.FilesReused)
	}
	want := []string{"o/a#1", "golang#1 no>yes(0,1]"}
	if lines := flipLines(got); !reflect.DeepEqual(lines, want) {
		t.Errorf("got %q, want %q: %+v", lines, want, got.Sites)
	}
	if len(got.Gaps) != 2 || got.Gaps[0].Path != "link/Dockerfile" {
		t.Errorf("gaps %+v", got.Gaps)
	}
}

// A stage whose image was not read at a step is not an absent site there.
func TestFindFlipsGivesAnUnreadStageItsReason(t *testing.T) {
	file := func(body string) fstest.MapFS { return fstest.MapFS{"Dockerfile": {Data: []byte(body)}} }
	got := flipLines(findPins(file("FROM golang@sha256:"+strings.Repeat("a", 64)+"\n"),
		file("ARG B\nFROM ${B}\n"), file("FROM golang:3\n")))
	if want := "golang#1 yes>no(0,2] 1-1:build-arg-value"; !slices.Contains(got, want) {
		t.Errorf("got %q, want %q among them", got, want)
	}
}

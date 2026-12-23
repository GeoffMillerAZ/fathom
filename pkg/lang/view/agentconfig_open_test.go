package view_test

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func openRows(files []view.OpenFile) []string {
	out := []string{}
	for _, f := range files {
		out = append(out, fmt.Sprintf("%s %s %s inherited=%s disabled=%t", f.Path, f.Status, f.Reason, f.InheritedUnknown, f.HooksDisabled))
		for _, c := range f.Commands {
			out = append(out, fmt.Sprintf("%s:%d %s %d %s other=%d %s", f.Path, c.Line, c.Event, c.Commands, c.Where, c.OtherHandlers, c.CommandsUnknown))
		}
	}
	return out
}

func TestReadOpenCommands(t *testing.T) {
	want := []string{
		".claude/settings.json read  inherited= disabled=true",
		".claude/settings.json:5 SessionStart 2 host other=0 ",
		".claude/settings.json:8 PreToolUse 0 host other=1 ",
		".devcontainer.json read  inherited=feature disabled=false",
		".devcontainer.json:1 postStartCommand 1 container other=0 ",
		".devcontainer/devcontainer.json read  inherited=image disabled=false",
		".devcontainer/devcontainer.json:4 initializeCommand 1 host other=0 ",
		".devcontainer/devcontainer.json:5 onCreateCommand 1 container other=0 ",
		".devcontainer/devcontainer.json:6 updateContentCommand 2 container other=0 ",
		".devcontainer/devcontainer.json:11 postCreateCommand 0 container other=0 ",
		".devcontainer/devcontainer.json:13 postAttachCommand 0 container other=0 bad-shape",
		".devcontainer/go/devcontainer.json read  inherited= disabled=false",
		".vscode/tasks.json read  inherited= disabled=false",
		".vscode/tasks.json:9 folderOpen 1 host other=0 ",
		".vscode/tasks.json:11 folderOpen 0 host other=0 depends-on",
		".vscode/tasks.json:12 folderOpen 1 host other=0 ",
		".vscode/tasks.json:15 folderOpen 1 host other=0 ",
	}
	if got := openRows(view.ReadOpenCommands(os.DirFS("testdata/opencommands"))); !slices.Equal(got, want) {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

func TestReadOpenCommandsGaps(t *testing.T) {
	for _, tc := range []struct{ path, body, reason string }{
		{".devcontainer.json", `{`, "syntax-error"},
		{".devcontainer.json", `[]`, "bad-shape"},
		{".devcontainer.json", `{"a":1,"a":2}`, "duplicate-key"},
		{".vscode/tasks.json", `{"tasks":{}}`, "bad-shape"},
		{".vscode/tasks.json", `{"tasks":[1]}`, "bad-shape"},
		{".claude/settings.json", `{"hooks":[]}`, "bad-shape"},
		{".claude/settings.json", `{"hooks":{"Stop":{}}}`, "bad-shape"},
		{".claude/settings.json", `{"hooks":{"Stop":[{}]}}`, "bad-shape"},
		{".devcontainer/x/devcontainer.json", `{} {}`, "syntax-error"},
	} {
		got := view.ReadOpenCommands(fstest.MapFS{tc.path: {Data: []byte(tc.body)}})
		if len(got) != 1 || got[0].Status != "unknown" || got[0].Reason != tc.reason || got[0].Commands != nil {
			t.Errorf("%s %s: %+v", tc.path, tc.body, got)
		}
	}
}

// The record holds what the native readers answer on the hand-written tree
// (calibration/oracles/lang-library/lp2-75b/oracle.py --record). The reader must agree both ways.
func TestOpenCommandsAgreeWithNativeReaders(t *testing.T) {
	src, err := os.ReadFile("testdata/opencommands-native.json")
	if err != nil {
		t.Fatal(err)
	}
	var record struct{ Entries []string }
	if err := json.Unmarshal(src, &record); err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, f := range view.ReadOpenCommands(os.DirFS("testdata/opencommands")) {
		got = append(got, f.Path+" "+f.Status)
		for _, c := range f.Commands {
			got = append(got, fmt.Sprintf("%s:%d %s %d %s", f.Path, c.Line, c.Event, c.Commands, c.Where))
		}
	}
	slices.Sort(got)
	slices.Sort(record.Entries)
	if !slices.Equal(got, record.Entries) {
		t.Errorf("got\n%q\nnative\n%q", got, record.Entries)
	}
}

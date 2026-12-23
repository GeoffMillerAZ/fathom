package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestTreeDeltaLocks(t *testing.T) {
	lock := func(version string) string {
		return `file:{"lockfileVersion":3,"packages":{"node_modules/a":{"version":"` + version + `"}}}`
	}
	// Past the delta's 2 MiB file limit, which the lockfile reader does not share.
	big := func(version string) string { return lock(version) + strings.Repeat(" ", 3<<20) }
	oldRoot := deltaTree(t, map[string]string{
		"package-lock.json":      lock("1.0.0"),
		"gone/Cargo.lock":        "file:version = 4\n[[package]]\nname = \"b\"\nversion = \"1.0.0\"\n",
		"big/package-lock.json":  big("1.0.0"),
		"same/package-lock.json": big("1.0.0"),
		"link/package-lock.json": "link:../package-lock.json",
		"notes.txt":              "file:a",
	})
	newRoot := deltaTree(t, map[string]string{
		"package-lock.json":      lock("2.0.0"),
		"big/package-lock.json":  big("2.0.0"),
		"same/package-lock.json": big("1.0.0"),
		"link/package-lock.json": lock("1.0.0"),
		"notes.txt":              "file:b",
	})
	report, _ := runTreeDelta(t, oldRoot, newRoot, "-locks")
	if report.Locks == nil {
		t.Fatal("no locks section")
	}
	got, err := json.Marshal(report.Locks)
	if err != nil {
		t.Fatal(err)
	}
	const none = `"source_changed":[],"integrity_removed":[],"moved":0}`
	bumped := `"added":[],"removed":[],"changed":[{"name":"a","from":"1.0.0","to":"2.0.0"}],` + none
	want := `{"files":[` +
		`{"path":"big/package-lock.json","format":"npm",` + bumped + `,` +
		`{"path":"gone/Cargo.lock","format":"cargo","file":"gone","added":[],"removed":[{"name":"b","version":"1.0.0"}],"changed":[],` + none + `,` +
		`{"path":"link/package-lock.json","format":"npm","unknown":"not-regular","unknown_side":"old"},` +
		`{"path":"package-lock.json","format":"npm",` + bumped + `],"unread":[]}`
	if string(got) != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}

	var plain, flagged, errw bytes.Buffer
	run(context.Background(), []string{"treedelta", oldRoot, newRoot}, strings.NewReader(""), &plain, &errw)
	run(context.Background(), []string{"treedelta", "-locks", oldRoot, newRoot}, strings.NewReader(""), &flagged, &errw)
	if !strings.HasPrefix(flagged.String(), strings.TrimRight(plain.String(), "}\n ")) || strings.Contains(plain.String(), `"locks"`) {
		t.Error("the flag changed the output before its section")
	}

	refused, _ := runTreeDelta(t, oldRoot, newRoot+"-absent", "-locks")
	if refused.Locks == nil || len(refused.Locks.Files) != 0 || len(refused.Locks.Unread) != 1 || refused.Locks.Unread[0].Path != "." {
		t.Errorf("refused root: %+v", refused.Locks)
	}
}

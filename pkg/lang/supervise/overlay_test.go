package supervise_test

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// An overlay digests as the tree it stands for, stacks on an overlay and leaves its base as it was.
func TestApplyOverlayDigest(t *testing.T) {
	file := func(data string, mode fs.FileMode) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte(data), Mode: mode}
	}
	base := fstest.MapFS{"run.sh": file("a\nb", 0o755), "d/old": file("", 0o644), "bin": file("\x00\r\n\x01", 0o644)}
	first, err := supervise.ApplyOverlay(base, supervise.OverlayChanges{
		Files:  map[string][]byte{"run.sh": []byte("c\n"), "bin": []byte("\x00"), "empty": {}, "a b/\"q\"\n": []byte("x")},
		Delete: []string{"d/old"},
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := supervise.ApplyOverlay(first, supervise.OverlayChanges{Files: map[string][]byte{"bin": nil, "empty": []byte("y\n")}})
	if err != nil {
		t.Fatal(err)
	}
	want := fstest.MapFS{"run.sh": file("c\n", 0o755), "bin": file("", 0o644), "empty": file("y\n", 0o644), "a b/\"q\"\n": file("x", 0o644)}
	got, err := lang.DigestTree(second)
	if err != nil {
		t.Fatal(err)
	}
	if digest, err := lang.DigestTree(want); err != nil || digest != got {
		t.Errorf("overlay digest %s, want %s %v", got, digest, err)
	}
	if string(base["run.sh"].Data) != "a\nb" || len(base) != 3 {
		t.Error("the base changed")
	}
}

func TestApplyOverlayRefusesSymlinkWrite(t *testing.T) {
	base := fstest.MapFS{"l": {Data: []byte("f"), Mode: fs.ModeSymlink}, "f": {Data: []byte("x")}}
	_, err := supervise.ApplyOverlay(base, supervise.OverlayChanges{Files: map[string][]byte{"l": []byte("y")}})
	var refusal *view.PatchRefusal
	if !errors.As(err, &refusal) || refusal.Reason != view.PatchUnsupported {
		t.Errorf("got %v", err)
	}
}

func TestApplyOverlayRefusesOverlappingChanges(t *testing.T) {
	for _, data := range []string{"old", "new", ""} {
		base := fstest.MapFS{"file": {Data: []byte("old")}}
		tree, err := supervise.ApplyOverlay(base, supervise.OverlayChanges{
			Files:  map[string][]byte{"file": []byte(data)},
			Delete: []string{"file"},
		})
		var refusal *view.PatchRefusal
		if tree != nil || !errors.As(err, &refusal) || refusal.Reason != view.PatchNamedTwice {
			t.Errorf("write %q and delete: got tree=%t err=%v", data, tree != nil, err)
		}
	}
}

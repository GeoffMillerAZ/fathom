package lang

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"syscall"
	"testing"
)

func TestPublicReadError(t *testing.T) {
	root := t.TempDir()
	at := func(name string, cause error) error {
		return &fs.PathError{Op: "open", Path: filepath.Join(root, name), Err: cause}
	}
	for _, c := range []struct {
		err  error
		want string
	}{
		{at("a/b.go", syscall.ENOENT), "open a/b.go: no such file"},
		{at("b.go", syscall.EACCES), "open b.go: permission denied"},
		{at("b.go/c", syscall.ENOTDIR), "open b.go/c: not a directory"},
		{at("d", syscall.EISDIR), "open d: is a directory"},
		{at("d", errors.New("text of the system")), "open d: read failed"},
		{at("l", errors.New("path escapes from parent")), "open l: path escapes from parent"},
		{at("../other/x", syscall.ENOENT), "open x: no such file"},
		{at(".", syscall.ENOENT), "open .: no such file"},
		{&fs.PathError{Op: "open", Path: "../x", Err: syscall.ENOENT}, "open ../x: no such file"},
		{fmt.Errorf("opening root: %w", at("d", syscall.ENOENT)), "opening root: open d: no such file"},
		{&fs.PathError{Op: "open", Path: "r.go", Err: syscall.ENOENT}, "open r.go: no such file"},
		{errors.New("not a regular file"), "not a regular file"},
	} {
		got := PublicReadError(root, c.err)
		if got.Error() != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
		if !errors.Is(got, c.err) {
			t.Errorf("%q lost its cause", got)
		}
	}
	if PublicReadError(root, nil) != nil {
		t.Error("nil became an error")
	}
}

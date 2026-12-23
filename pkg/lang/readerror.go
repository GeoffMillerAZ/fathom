package lang

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"syscall"
)

const escapes = "path escapes from parent"

// PublicReadError turns an open or read error into one that holds no local path the caller did not type. The
// fs.PathError in err is printed as its path under root and the class of the error, never the operating system's
// text. A relative path stays as it is and an absolute one outside root is named by its last element, because the
// way there would spell local directories. Text that wraps it is kept. An error that holds no fs.PathError is returned as it is, and
// errors.Is and errors.As still reach the cause.
func PublicReadError(root string, err error) error {
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) {
		return err
	}
	name := pathErr.Path
	if filepath.IsAbs(name) {
		if rel, relErr := filepath.Rel(root, name); relErr == nil && filepath.IsLocal(rel) {
			name = rel
		} else {
			name = filepath.Base(name)
		}
	}
	class := "read failed"
	switch {
	case pathErr.Err.Error() == escapes: // os.Root does not export this error. The text holds no path.
		class = escapes
	case errors.Is(err, fs.ErrNotExist):
		class = "no such file"
	case errors.Is(err, fs.ErrPermission):
		class = "permission denied"
	case errors.Is(err, syscall.ENOTDIR):
		class = "not a directory"
	case errors.Is(err, syscall.EISDIR):
		class = "is a directory"
	}
	public := pathErr.Op + " " + filepath.ToSlash(name) + ": " + class
	return &publicError{strings.ReplaceAll(err.Error(), pathErr.Error(), public), err}
}

type publicError struct {
	text  string
	cause error
}

func (e *publicError) Error() string { return e.text }

func (e *publicError) Unwrap() error { return e.cause }

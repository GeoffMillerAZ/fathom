package main

// serve_overlay.go -- how a verb reads an overlay of serve. The overlay is held in this process and never written,
// so at, outline and window send each file's bytes to the supervised child in place of its path.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"syscall"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// sentFlag is the hidden flag of a child that is sent sentSource lines.
const sentFlag = "sent-source"

// sentSource is one read as the parent already made it: the PATH argument, then its bytes or why it has none.
type sentSource struct {
	Path  string `json:"path"`
	Src   []byte `json:"src,omitempty"`
	Error string `json:"error,omitempty"`
}

func (s sentSource) load(string) ([]byte, error) {
	if s.Error != "" {
		return nil, errors.New(s.Error)
	}
	return s.Src, nil
}

// overlaySource reads the PATH argument p from tree, at most limit bytes (0 for no limit). Its errors read as those
// of the same read of a directory on disk. irregular is the error text for a directory.
func overlaySource(tree fs.FS, rootAbs, p string, limit int, irregular func(readPath string) error) sentSource {
	readPath, shown, _ := resolvePath(rootAbs, p)
	fail := func(err error) sentSource {
		return sentSource{Path: p, Error: lang.PublicReadError(rootAbs, err).Error()}
	}
	info, err := fs.Stat(tree, shown)
	switch {
	case err != nil:
		reason := syscall.ENOENT
		for dir := path.Dir(shown); dir != "."; dir = path.Dir(dir) {
			if parent, err := fs.Stat(tree, dir); err == nil && !parent.IsDir() {
				reason = syscall.ENOTDIR
			}
		}
		return fail(&fs.PathError{Op: "open", Path: readPath, Err: reason})
	case info.IsDir():
		return fail(irregular(readPath))
	case limit > 0 && info.Size() > int64(limit):
		return fail(fmt.Errorf("file is larger than the %d-byte read limit", limit))
	}
	src, err := fs.ReadFile(tree, shown)
	if err != nil {
		return fail(&fs.PathError{Op: "read", Path: readPath, Err: errors.Unwrap(err)})
	}
	return sentSource{Path: p, Src: src}
}

// parseSent reads one request line of a sent-source child.
func parseSent(line string) (sentSource, error) {
	var s sentSource
	if err := json.Unmarshal([]byte(line), &s); err != nil {
		return s, errors.New("invalid read request")
	}
	return s, nil
}

// sentTask is t for a child that is sent its sources.
func sentTask[T any](t task[T]) task[T] {
	childArgs, shown := t.childArgs, t.shown
	t.childArgs = func(root string, memory uint64) []string {
		args := childArgs(root, memory)
		return append(args[:1:1], append([]string{"-" + sentFlag}, args[1:]...)...)
	}
	t.shown = func(root, line string) string {
		if strings.HasPrefix(line, "{") {
			if s, err := parseSent(line); err == nil {
				line = s.Path
			}
		}
		return shown(root, line)
	}
	return t
}

// sentLines is the request lines for paths, read from tree.
func sentLines(tree fs.FS, rootAbs string, paths []string, limit int, irregular func(string) error) ([]string, error) {
	lines := make([]string, len(paths))
	for i, p := range paths {
		line, err := json.Marshal(overlaySource(tree, rootAbs, p, limit, irregular))
		if err != nil {
			return nil, err
		}
		lines[i] = string(line)
	}
	return lines, nil
}

// readsAsDirectory is os.ReadFile's error for a directory.
func readsAsDirectory(readPath string) error {
	return &fs.PathError{Op: "read", Path: readPath, Err: syscall.EISDIR}
}

// extractOverlay is at's and outline's read of paths from an overlay.
func extractOverlay(ctx context.Context, cfg readConfig, tree fs.FS, rootAbs string, memory uint64, inProcess bool, paths []string) ([]fileResult, bool, error) {
	lines, err := sentLines(tree, rootAbs, paths, 0, readsAsDirectory)
	if err != nil {
		return nil, false, err
	}
	if !inProcess {
		ctx, stop := supervisedInterrupt(ctx)
		defer stop()
		return superviseAll(ctx, &supervisor[*lang.Result]{deadline: cfg.deadline, root: rootAbs, memory: memory, task: sentTask(extractTask(cfg, ""))}, lines)
	}
	r, err := lang.New(cfg.options()...)
	if err != nil {
		return nil, false, err
	}
	defer r.Close()
	files := []fileResult{}
	unreadable := false
	for _, line := range lines {
		s, err := parseSent(line)
		if err != nil {
			return nil, false, err
		}
		f, err := readSent(ctx, r, rootAbs, nil, s)
		if err != nil {
			return nil, false, err
		}
		unreadable = unreadable || f.Error != ""
		files = append(files, f)
	}
	return files, unreadable, nil
}

// windowOverlay is window's read of paths from an overlay.
func windowOverlay(ctx context.Context, cfg readConfig, tree fs.FS, rootAbs string, memory uint64, inProcess bool, paths []string) ([]windowEntry, bool, error) {
	lines, err := sentLines(tree, rootAbs, paths, lang.DefaultMaxFileBytes, func(string) error { return errors.New("not a regular file") })
	if err != nil {
		return nil, false, err
	}
	if !inProcess {
		return superviseAll(ctx, &supervisor[*windowRead]{deadline: cfg.deadline, root: rootAbs, memory: memory, task: sentTask(windowTask(cfg))}, lines)
	}
	r, err := lang.New(windowOptions(cfg)...)
	if err != nil {
		return nil, false, err
	}
	defer r.Close()
	files := []windowEntry{}
	unreadable := false
	for _, line := range lines {
		s, err := parseSent(line)
		if err != nil {
			return nil, false, err
		}
		f, err := readWindowFrom(ctx, r, rootAbs, cfg.deadline, s.Path, s.load)
		if err != nil {
			return nil, false, err
		}
		unreadable = unreadable || f.Error != ""
		files = append(files, f)
	}
	return files, unreadable, nil
}

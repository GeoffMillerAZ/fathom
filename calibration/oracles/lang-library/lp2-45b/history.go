package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
)

func git(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		return "", fmt.Errorf("git %v: %w", args, err)
	}
	return string(out), nil
}

// commits lists count first-parent commits ending at pin that have a parent.
func commits(dir, pin string, count int) ([]string, error) {
	out, err := git(dir, "rev-list", "--first-parent", "--min-parents=1", "-n", strconv.Itoa(count), pin)
	return strings.Fields(out), err
}

// history reads the trees of one clone, parsing each blob once.
type history struct {
	dir     string
	dialect string
	read    func([]byte) (parsed, error)
	in      io.WriteCloser
	out     *bufio.Reader
	cache   map[string]parsed
}

func openHistory(dir, dialect string, read func([]byte) (parsed, error)) (*history, error) {
	cmd := exec.Command("git", "-C", dir, "cat-file", "--batch")
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	return &history{dir: dir, dialect: dialect, read: read, in: in, out: bufio.NewReader(out), cache: map[string]parsed{}}, cmd.Start()
}

func (h *history) blob(sha string) ([]byte, error) {
	if _, err := io.WriteString(h.in, sha+"\n"); err != nil {
		return nil, err
	}
	head, err := h.out.ReadString('\n')
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(head)
	if len(fields) != 3 {
		return nil, fmt.Errorf("cat-file: %q", head)
	}
	size, err := strconv.Atoi(fields[2])
	if err != nil {
		return nil, err
	}
	data := make([]byte, size+1)
	if _, err := io.ReadFull(h.out, data); err != nil {
		return nil, err
	}
	return data[:size], nil
}

// tree reads the regular source files of the dialect at rev.
func (h *history) tree(rev string) (snapshot, error) {
	listing, err := git(h.dir, "ls-tree", "-r", "-z", rev)
	if err != nil {
		return nil, err
	}
	out := snapshot{}
	for _, row := range bytes.Split([]byte(listing), []byte{0}) {
		meta, name, ok := strings.Cut(string(row), "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || !strings.HasPrefix(fields[0], "100") || dialectOf(name) != h.dialect {
			continue
		}
		file, seen := h.cache[fields[2]]
		if !seen {
			src, err := h.blob(fields[2])
			if err != nil {
				return nil, err
			}
			if file, err = h.read(src); err != nil {
				return nil, err
			}
			h.cache[fields[2]] = file
		}
		out[name] = file
	}
	return out, nil
}

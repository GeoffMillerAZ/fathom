package main

// extract -archive (provisional): the files of one or more tarballs, read by supervised children with nothing
// extracted to disk, as the JSON Lines stream of pkg/lang/supervise.

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
)

const (
	defaultShards       = 4
	maxShards           = 64
	defaultMaxTreeBytes = "1GiB"
)

type archiveFlags struct {
	tars                rootList
	out, maxTree, cache string
	shards              int
	memory              uint64
}

// checkArchiveStream validates an existing JSON Lines export without
// opening the source tarball or starting any reader children.
func checkArchiveStream(path string, in io.Reader, out io.Writer) error {
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		in = f
	}
	sum, err := supervise.ValidateArchive(in)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "files=%d errors=%d incomplete=%d\n", sum.Files, sum.Errors, sum.Incomplete)
	return err
}

// extractArchive writes the stream to out, or to -out, resuming what is there.
func extractArchive(ctx context.Context, cfg readConfig, a archiveFlags, out io.Writer) error {
	if a.shards < 1 || a.shards > maxShards {
		return usageError{fmt.Errorf("-shards %d must be from 1 to %d", a.shards, maxShards)}
	}
	maxTree, err := parseSize(a.maxTree)
	if err != nil {
		return usageError{fmt.Errorf("-max-tree-bytes %q is not a size such as 512MiB or 4GiB", a.maxTree)}
	}
	named, err := a.tars.named()
	if err != nil {
		return usageError{errors.New("-archive: name every tarball as NAME=TAR, each name once, or give one tarball")}
	}
	if named == nil {
		if len(a.tars) != 1 {
			return usageError{errors.New("-archive: name every tarball as NAME=TAR, or give one tarball")}
		}
		named = []namedRoot{{dir: a.tars[0]}}
	}
	settings := fmt.Sprintf("deadline=%v max-memory=%d", cfg.deadline, a.memory)
	if cfg.pack != "" {
		digest, err := lang.DigestTree(os.DirFS(cfg.pack))
		if err != nil {
			return err
		}
		settings += " pack=sha256:" + digest
	}
	roots := make([]supervise.ArchiveRoot, 0, len(named))
	for _, n := range named {
		tree, err := openTarball(n.dir, int64(maxTree))
		if err != nil {
			return err
		}
		roots = append(roots, supervise.ArchiveRoot{Name: n.name, Tree: tree})
	}
	ctx, stop := supervisedInterrupt(ctx)
	defer stop()
	args := []string{"extract", "-supervised-child", "-archive-child", "-deadline", cfg.deadline.String(), "-max-memory", strconv.FormatUint(a.memory, 10)}
	if cfg.pack != "" {
		args = append(args, "-pack", cfg.pack)
	}
	if a.cache != "" {
		args = append(args, "-cache", a.cache)
	}
	o := supervise.ArchiveOptions{Shards: a.shards, Settings: settings, Options: supervise.Options{
		Command:  func(ctx context.Context) (*exec.Cmd, error) { return childCommand(ctx, slices.Clone(args)) },
		Deadline: cfg.deadline, MaxMemory: a.memory,
		KillMargin: killMargin, StartupTimeout: startupTimeout, WaitGrace: waitGrace,
	}}
	var sum supervise.ArchiveSummary
	if a.out == "" {
		sum, err = supervise.WriteArchive(ctx, out, roots, o)
	} else {
		var f *os.File
		if f, err = os.OpenFile(a.out, os.O_RDWR|os.O_CREATE, 0o600); err != nil {
			return err
		}
		sum, err = supervise.ResumeArchive(ctx, f, roots, o)
		err = errors.Join(err, f.Close())
	}
	if err != nil {
		return err
	}
	if sum.Errors > 0 {
		return errUnreadable
	}
	return nil
}

func openTarball(path string, maxBytes int64) (*supervise.Archive, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// The end check reads the bytes again. A pipe cannot, so it is held in memory, up to the headers and
	// padding a tarball of maxBytes can need.
	var src io.ReadSeeker = f
	if info, err := f.Stat(); err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() {
		limit := maxBytes + 1<<28
		held, err := io.ReadAll(io.LimitReader(f, limit+1))
		if err != nil {
			return nil, err
		}
		if int64(len(held)) > limit {
			return nil, &supervise.ArchiveError{Reason: "too-large"}
		}
		src = bytes.NewReader(held)
	}
	tree, err := supervise.OpenArchive(src, supervise.ArchiveLimits{Bytes: maxBytes})
	if err != nil {
		return nil, err
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	if err := checkArchiveEnd(src); err != nil {
		return nil, err
	}
	return tree, nil
}

// checkArchiveEnd refuses a tarball that holds anything but padding after its end marker, such as a second
// archive joined to it. OpenArchive stops at the marker and would drop it.
func checkArchiveEnd(r io.Reader) error {
	br := bufio.NewReader(r)
	var src io.Reader = br
	if magic, _ := br.Peek(2); bytes.Equal(magic, []byte{0x1f, 0x8b}) {
		z, err := gzip.NewReader(br)
		if err != nil {
			return &supervise.ArchiveError{Reason: "malformed"}
		}
		src = z
	}
	tr := tar.NewReader(src)
	for {
		if _, err := tr.Next(); errors.Is(err, io.EOF) {
			break
		} else if err != nil && !errors.Is(err, tar.ErrInsecurePath) {
			return &supervise.ArchiveError{Reason: "malformed"}
		}
	}
	buf := make([]byte, 32<<10)
	for {
		n, err := src.Read(buf)
		if len(bytes.TrimLeft(buf[:n], "\x00")) > 0 {
			return &supervise.ArchiveError{Reason: "data-after-end"}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return &supervise.ArchiveError{Reason: "malformed"}
		}
	}
}

// runArchiveChild reads the files sent to it, each a lang.File whose siblings came once in the header.
func runArchiveChild(ctx context.Context, cfg readConfig, memory uint64, in io.Reader, out io.Writer) error {
	return serveChild(ctx, memory, in, out, func(hdr childHeader) (func(context.Context, string) (fileResult, error), func(), error) {
		r, err := lang.New(cfg.options()...)
		if err != nil {
			return nil, nil, err
		}
		read := func(ctx context.Context, input string) (fileResult, error) {
			var f lang.File
			if err := json.Unmarshal([]byte(input), &f); err != nil {
				return fileResult{}, errors.New("invalid read request")
			}
			if beforeRead != nil {
				beforeRead(f.Path)
			}
			f.Siblings = hdr.Siblings
			f.Src = markless(f.Path, f.Src)
			got, err := r.Extract(ctx, f)
			if err != nil {
				if ctx.Err() != nil {
					return fileResult{}, err
				}
				return fileResult{Path: f.Path, Error: err.Error()}, nil
			}
			discloseJSONManifest(&got, f.Src)
			discloseRegoTypes(&got, f.Src)
			discloseBazelFetches(f.Path, &got, f.Src)
			return redactEntry(fileResult{Path: f.Path, Result: &got})
		}
		return read, func() { r.Close() }, nil
	})
}

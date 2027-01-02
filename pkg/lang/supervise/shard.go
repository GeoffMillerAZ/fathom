package supervise

// The batch over archive trees (provisional). The output is JSON Lines: a header naming each tree by digest,
// one row per file in root then path order, and a footer with the counts and the digest of every byte before it.
// A cut stream has no valid footer. Resume verifies each complete file row before keeping it.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// ArchiveSchemaVersion is the shape of the rows WriteArchive writes.
const ArchiveSchemaVersion = 1

var (
	// ErrTruncated means a stream ends before its footer.
	ErrTruncated = errors.New("supervise: the stream is truncated")
	// ErrCorrupt means a stream's rows do not agree with its header or footer.
	ErrCorrupt = errors.New("supervise: the stream does not match its header and footer")
	// ErrResume means a file is not a partial output of this run, so it is left as it is.
	ErrResume = errors.New("supervise: the file is not a partial output of this run")
)

// ArchiveRoot is one tree of a batch. Name keys its rows and may be "" for a batch of one.
type ArchiveRoot struct {
	Name string
	Tree *Archive
}

// ArchiveOptions say how a batch is read.
type ArchiveOptions struct {
	// Options make each shard's child, as for NewSupervised. Siblings is set to the tree's files. A Command
	// child is sent each file as the JSON of a lang.File without siblings.
	Options Options
	// Shards is how many children read at once, 1 by default. It does not change the output.
	Shards int
	// Settings names what else decides the output. It is printed in the header, so a resume under other
	// settings is refused.
	Settings string
	// Reader names the build that reads. It is printed in the header, so a resume by another build is refused.
	// By default it is Options.Digest, or else the digest of the running executable, which is what a child
	// started from it runs. A Command that runs another program must set it.
	Reader string
}

// ArchiveSummary counts a batch's rows.
type ArchiveSummary struct {
	Files      int `json:"files"`
	Errors     int `json:"errors"`     // rows with an error
	Incomplete int `json:"incomplete"` // rows whose result is incomplete
}

// ArchiveFile is what a resume rewrites the end of. An *os.File is one.
type ArchiveFile interface {
	io.ReadWriteSeeker
	Truncate(size int64) error
}

type headerRow struct {
	Row           string     `json:"row"`
	SchemaVersion int        `json:"schema_version"`
	Reader        string     `json:"reader"`
	Settings      string     `json:"settings"`
	Roots         []rootInfo `json:"roots"`
	Schema        string     `json:"schema,omitempty"`
	Tier          string     `json:"tier,omitempty"`
}

type rootInfo struct {
	Root   string `json:"root"`
	Files  int    `json:"files"`
	Bytes  int64  `json:"bytes"`
	Digest string `json:"digest"`
}

type fileRow struct {
	Row       string          `json:"row"`
	Root      string          `json:"root"`
	Path      string          `json:"path"`
	Error     string          `json:"error"`
	Result    *lang.Result    `json:"result"`
	RowDigest json.RawMessage `json:"row_digest,omitempty"`
}

type footerRow struct {
	Row string `json:"row"`
	ArchiveSummary
	Digest string `json:"digest"`
}

// count adds one file row.
func (s *ArchiveSummary) count(r fileRow) {
	s.Files++
	if r.Error != "" {
		s.Errors++
	}
	if r.Result != nil && r.Result.Incomplete {
		s.Incomplete++
	}
}

// stream is the output of a batch as far as it has got.
type stream struct {
	w   io.Writer
	sum hash.Hash
	ArchiveSummary
}

func (s *stream) line(b []byte) error {
	s.sum.Write(b)
	_, err := s.w.Write(b)
	return err
}

func jsonLine(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	return append(b, '\n'), err
}

func digestString(h hash.Hash) string { return fmt.Sprintf("sha256:%x", h.Sum(nil)) }

// fileLine appends the digest of the exact file object (no newline) as
// its last field. Hash the emitted bytes, including any escaped text.
func fileLine(row fileRow) ([]byte, error) {
	raw, err := json.Marshal(row)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return fmt.Appendf(raw[:len(raw)-1], ",\"row_digest\":\"sha256:%x\"}\n", sum), nil
}

// Complete streams from older writers have only a footer digest. Do not
// mix modes, or let the removal of a digest turn a prefix into a checkpoint.
type fileChecks struct {
	legacy, checked bool
}

func (c *fileChecks) accept(line []byte, row fileRow) bool {
	if len(row.RowDigest) == 0 {
		c.legacy = true
		return !c.checked
	}
	c.checked = true
	if c.legacy || len(row.RowDigest) != len(`"sha256:"`)+2*sha256.Size {
		return false
	}
	// Check the original bytes. Round-tripping through lang.Result could
	// change a field the current reader no longer knows about.
	body, ok := bytes.CutSuffix(line, []byte(",\"row_digest\":"+string(row.RowDigest)+"}\n"))
	if !ok {
		return false
	}
	h := sha256.New()
	h.Write(body)
	h.Write([]byte("}"))
	return string(row.RowDigest) == `"`+digestString(h)+`"`
}

// executableDigest is the content digest of the running program, read once.
var executableDigest = sync.OnceValues(func() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return digestString(h), nil
})

// plan sorts the roots by name and returns them with the header line.
func plan(roots []ArchiveRoot, o ArchiveOptions) ([]ArchiveRoot, []byte, error) {
	roots = slices.Clone(roots)
	slices.SortFunc(roots, func(a, b ArchiveRoot) int { return strings.Compare(a.Name, b.Name) })
	reader := o.Reader
	if reader == "" {
		reader = o.Options.Digest
	}
	if reader == "" {
		var err error
		if reader, err = executableDigest(); err != nil {
			return nil, nil, fmt.Errorf("supervise: reader identity: %w", err)
		}
	}
	h := headerRow{Row: "header", SchemaVersion: ArchiveSchemaVersion, Reader: reader, Settings: o.Settings, Roots: []rootInfo{}, Schema: "archive", Tier: "provisional"}
	for i, r := range roots {
		if i > 0 && r.Name == roots[i-1].Name {
			return nil, nil, fmt.Errorf("supervise: root name %q is declared twice", r.Name)
		}
		digest, err := lang.DigestTree(r.Tree)
		if err != nil {
			return nil, nil, err
		}
		h.Roots = append(h.Roots, rootInfo{Root: r.Name, Files: len(r.Tree.files), Bytes: r.Tree.size, Digest: "sha256:" + digest})
	}
	line, err := jsonLine(h)
	return roots, line, err
}

// WriteArchive reads every file of every root through supervised children and writes the whole stream to w.
// The error is for a batch that cannot go on. What w then holds has no footer.
func WriteArchive(ctx context.Context, w io.Writer, roots []ArchiveRoot, o ArchiveOptions) (ArchiveSummary, error) {
	roots, header, err := plan(roots, o)
	if err != nil {
		return ArchiveSummary{}, err
	}
	s := &stream{w: w, sum: sha256.New()}
	if err := s.line(header); err != nil {
		return ArchiveSummary{}, err
	}
	return s.finish(ctx, roots, o, 0)
}

// ResumeArchive writes the stream into f, keeping the complete rows an earlier run of the same batch left there
// and reading only the files after them. The result is byte-equal to one WriteArchive. A file that holds the
// whole stream is left alone. A legacy prefix without row digests is
// refused because its missing footer is the only check on those results.
func ResumeArchive(ctx context.Context, f ArchiveFile, roots []ArchiveRoot, o ArchiveOptions) (ArchiveSummary, error) {
	roots, header, err := plan(roots, o)
	if err != nil {
		return ArchiveSummary{}, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return ArchiveSummary{}, err
	}
	br := bufio.NewReader(f)
	// The identity is emitted as the final fields. Strip only that exact suffix,
	// never matching data inside a header value.
	prefix, ok := bytes.CutSuffix(header, []byte(",\"schema\":\"archive\",\"tier\":\"provisional\"}\n"))
	if !ok {
		return ArchiveSummary{}, fmt.Errorf("supervise: unexpected archive header encoding")
	}
	legacyHeader := append(bytes.Clone(prefix), '}', '\n')
	s := &stream{w: f, sum: sha256.New()}
	var keep int64
	line, err := br.ReadBytes('\n')
	switch {
	case bytes.Equal(line, header) || bytes.Equal(line, legacyHeader):
		keep = int64(len(line))
		s.sum.Write(line)
	case errors.Is(err, io.EOF) && (bytes.HasPrefix(header, line) || bytes.HasPrefix(legacyHeader, line)):
	case err != nil && !errors.Is(err, io.EOF):
		return ArchiveSummary{}, err
	default:
		return ArchiveSummary{}, ErrResume
	}
	var want []fileRow
	for _, r := range roots {
		for _, p := range r.Tree.files {
			want = append(want, fileRow{Root: r.Name, Path: p})
		}
	}
	var checks fileChecks
	for keep > 0 {
		line, err := br.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			break // a cut line, or the end
		}
		if err != nil {
			return ArchiveSummary{}, err
		}
		var row fileRow
		if json.Unmarshal(line, &row) != nil {
			return ArchiveSummary{}, ErrResume
		}
		if row.Row == "footer" && s.Files == len(want) {
			end, err := jsonLine(footerRow{Row: "footer", ArchiveSummary: s.ArchiveSummary, Digest: digestString(s.sum)})
			if err != nil {
				return ArchiveSummary{}, err
			}
			if _, err := br.ReadByte(); !bytes.Equal(line, end) || !errors.Is(err, io.EOF) {
				return ArchiveSummary{}, ErrResume
			}
			return s.ArchiveSummary, nil
		}
		if row.Row != "file" || s.Files >= len(want) || row.Root != want[s.Files].Root || row.Path != want[s.Files].Path || !checks.accept(line, row) {
			return ArchiveSummary{}, ErrResume
		}
		s.sum.Write(line)
		s.count(row)
		keep += int64(len(line))
	}
	if checks.legacy {
		return ArchiveSummary{}, ErrResume
	}
	if err := f.Truncate(keep); err != nil {
		return ArchiveSummary{}, err
	}
	if _, err := f.Seek(keep, io.SeekStart); err != nil {
		return ArchiveSummary{}, err
	}
	if keep == 0 {
		if err := s.line(header); err != nil {
			return ArchiveSummary{}, err
		}
	}
	return s.finish(ctx, roots, o, s.Files)
}

// finish writes the rows after the first skip files, and the footer.
func (s *stream) finish(ctx context.Context, roots []ArchiveRoot, o ArchiveOptions, skip int) (ArchiveSummary, error) {
	for _, r := range roots {
		paths := r.Tree.files
		if skip >= len(paths) {
			skip -= len(paths)
			continue
		}
		if err := s.shard(ctx, r, paths[skip:], o); err != nil {
			return ArchiveSummary{}, err
		}
		skip = 0
	}
	end, err := jsonLine(footerRow{Row: "footer", ArchiveSummary: s.ArchiveSummary, Digest: digestString(s.sum)})
	if err != nil {
		return ArchiveSummary{}, err
	}
	_, err = s.w.Write(end)
	return s.ArchiveSummary, err
}

type answer struct {
	row fileRow
	err error
}

type job struct {
	path string
	out  chan answer
}

// shard reads paths of one root with o.Shards children and writes their rows in the order of paths.
func (s *stream) shard(ctx context.Context, root ArchiveRoot, paths []string, o ArchiveOptions) error {
	n := min(max(o.Shards, 1), len(paths))
	opts := o.Options
	opts.Siblings = root.Tree.files
	children := make([]*Supervised, 0, n)
	defer func() {
		for _, c := range children {
			c.Close()
		}
	}()
	for range n {
		c, err := NewSupervised(opts)
		if err != nil {
			return err
		}
		children = append(children, c)
	}
	var workers sync.WaitGroup
	defer workers.Wait() // runs after cancel, and before the children close
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	jobs := make(chan job)
	pending := make(chan chan answer, n) // bounds how far the readers run ahead of the writer
	for _, c := range children {
		workers.Go(func() {
			for j := range jobs {
				row, err := readMember(ctx, c, root, j.path)
				j.out <- answer{row, err}
			}
		})
	}
	workers.Go(func() {
		defer close(jobs)
		for _, p := range paths {
			j := job{path: p, out: make(chan answer, 1)}
			select {
			case pending <- j.out:
			case <-ctx.Done():
				return
			}
			select {
			case jobs <- j:
			case <-ctx.Done():
				return
			}
		}
	})
	for range paths {
		var a answer
		select {
		case out := <-pending:
			select {
			case a = <-out:
			case <-ctx.Done():
				return ctx.Err()
			}
		case <-ctx.Done():
			return ctx.Err()
		}
		if a.err != nil {
			return a.err
		}
		line, err := fileLine(a.row)
		if err != nil {
			return err
		}
		if err := s.line(line); err != nil {
			return err
		}
		s.count(a.row)
	}
	return nil
}

// readMember is one file's row. A child that died is asked once more in a new child, so a kill from outside
// leaves no trace. A file that ends two children is an Incomplete result with its Stop.
func readMember(ctx context.Context, c *Supervised, root ArchiveRoot, p string) (fileRow, error) {
	src, err := fs.ReadFile(root.Tree, p)
	if err != nil {
		return fileRow{}, err
	}
	input, err := json.Marshal(lang.File{Path: p, Src: src})
	if err != nil {
		return fileRow{}, err
	}
	task := Task[*lang.Result]{
		// why is left out: it says when the child died, which differs between runs.
		Killed: func(shown, stop, _ string) Entry[*lang.Result] {
			return killedEntry(shown, stop, stop)
		},
		Abandoned: abandoned,
	}
	got, err := Ask(ctx, c, string(input), p, task)
	if err == nil && got.Result != nil && got.Result.Stop == StopDied {
		got, err = Ask(ctx, c, string(input), p, task)
	}
	if err != nil {
		return fileRow{}, err
	}
	return fileRow{Row: "file", Root: root.Name, Path: p, Error: got.Error, Result: got.Result}, nil
}

// ValidateArchive checks file order, row digests when present, counts and
// the stream digest. These checks detect damage, not the origin of a stream.
func ValidateArchive(r io.Reader) (ArchiveSummary, error) {
	br := bufio.NewReader(r)
	sum := sha256.New()
	next := func() ([]byte, error) {
		line, err := br.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			return nil, ErrTruncated
		}
		return line, err
	}
	line, err := next()
	if err != nil {
		return ArchiveSummary{}, err
	}
	var header headerRow
	if json.Unmarshal(line, &header) != nil || header.Row != "header" ||
		header.SchemaVersion != ArchiveSchemaVersion || header.Reader == "" || header.Roots == nil ||
		(header.Schema != "" || header.Tier != "") && (header.Schema != "archive" || header.Tier != "provisional") {
		return ArchiveSummary{}, ErrCorrupt
	}
	sum.Write(line)
	for i, root := range header.Roots {
		if root.Files < 0 || root.Bytes < 0 || i > 0 && root.Root <= header.Roots[i-1].Root {
			return ArchiveSummary{}, ErrCorrupt
		}
	}
	var got ArchiveSummary
	var checks fileChecks
	roots := header.Roots
	var lastPath string
	for {
		line, err := next()
		if err != nil {
			return ArchiveSummary{}, err
		}
		var row fileRow
		if json.Unmarshal(line, &row) != nil {
			return ArchiveSummary{}, ErrCorrupt
		}
		for len(roots) > 0 && roots[0].Files == 0 {
			roots = roots[1:]
			lastPath = ""
		}
		if row.Row != "footer" {
			if row.Row != "file" || len(roots) == 0 || row.Root != roots[0].Root ||
				row.Path <= lastPath || row.Path == "." || !fs.ValidPath(row.Path) || !checks.accept(line, row) {
				return ArchiveSummary{}, ErrCorrupt
			}
			sum.Write(line)
			got.count(row)
			roots[0].Files--
			lastPath = row.Path
			continue
		}
		var end footerRow
		if json.Unmarshal(line, &end) != nil || end.ArchiveSummary != got || len(roots) != 0 || end.Digest != digestString(sum) {
			return ArchiveSummary{}, ErrCorrupt
		}
		if _, err := br.ReadByte(); !errors.Is(err, io.EOF) {
			return ArchiveSummary{}, ErrCorrupt
		}
		return got, nil
	}
}

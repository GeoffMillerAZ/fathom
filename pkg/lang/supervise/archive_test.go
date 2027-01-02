package supervise

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type member struct {
	name, body string
	kind       byte
	mode       int64
}

func tarOf(t *testing.T, members ...member) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, m := range members {
		h := &tar.Header{Name: m.name, Typeflag: m.kind, Mode: m.mode, Size: int64(len(m.body))}
		if h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
		}
		if h.Mode == 0 {
			h.Mode = 0o644
		}
		if h.Typeflag != tar.TypeReg {
			h.Size = 0
		}
		if h.Typeflag == tar.TypeSymlink || h.Typeflag == tar.TypeLink {
			h.Linkname = "a.go"
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			w.Write([]byte(m.body))
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func openTar(t *testing.T, b []byte) *Archive {
	t.Helper()
	a, err := OpenArchive(bytes.NewReader(b), ArchiveLimits{})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestOpenArchiveReadsATreeAsAFileSystem(t *testing.T) {
	plain := tarOf(t, member{name: "./", kind: tar.TypeDir}, member{name: "./d/", kind: tar.TypeDir},
		member{name: "./d/b.go", body: "package d\n"}, member{name: "a.sh", body: "x\n", mode: 0o755})
	var gz bytes.Buffer
	z := gzip.NewWriter(&gz)
	z.Write(plain)
	z.Close()
	want := fstest.MapFS{"d/b.go": {Data: []byte("package d\n"), Mode: 0o644}, "a.sh": {Data: []byte("x\n"), Mode: 0o755}}
	wantDigest, err := lang.DigestTree(want)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range [][]byte{plain, gz.Bytes()} {
		a := openTar(t, b)
		if err := fstest.TestFS(a, "a.sh", "d/b.go"); err != nil {
			t.Fatal(err)
		}
		if got, err := lang.DigestTree(a); err != nil || got != wantDigest {
			t.Errorf("digest %s %v, want %s", got, err, wantDigest)
		}
	}
	if _, err := OpenArchive(bytes.NewReader(gz.Bytes()[:gz.Len()-4]), ArchiveLimits{}); err == nil {
		t.Error("a cut gzip stream opened")
	}
}

func TestOpenArchiveRefusesHostileInput(t *testing.T) {
	for name, c := range map[string]struct {
		members []member
		limits  ArchiveLimits
		reason  string
	}{
		"dotdot":    {members: []member{{name: "a/../../x"}}, reason: "unsafe-name"},
		"absolute":  {members: []member{{name: "/etc/x"}}, reason: "absolute-name"},
		"symlink":   {members: []member{{name: "l", kind: tar.TypeSymlink}}, reason: "link"},
		"hardlink":  {members: []member{{name: "l", kind: tar.TypeLink}}, reason: "link"},
		"device":    {members: []member{{name: "c", kind: tar.TypeChar}}, reason: "special-file"},
		"duplicate": {members: []member{{name: "a"}, {name: "./a"}}, reason: "duplicate-name"},
		"file-dir":  {members: []member{{name: "a"}, {name: "a/b"}}, reason: "duplicate-name"},
		"dir-file":  {members: []member{{name: "a/b"}, {name: "a"}}, reason: "duplicate-name"},
		"bytes":     {members: []member{{name: "a", body: "123"}, {name: "b", body: "456"}}, limits: ArchiveLimits{Bytes: 5}, reason: "too-large"},
		"entries":   {members: []member{{name: "a"}, {name: "b"}}, limits: ArchiveLimits{Entries: 1}, reason: "too-many-entries"},
		"parents":   {members: []member{{name: "a/b/c"}}, limits: ArchiveLimits{Entries: 2}, reason: "too-many-entries"},
		"long name": {members: []member{{name: strings.Repeat("a/", 3000) + "a"}}, reason: "name-too-long"},
	} {
		a, err := OpenArchive(bytes.NewReader(tarOf(t, c.members...)), c.limits)
		var refused *ArchiveError
		if a != nil || !errors.As(err, &refused) || refused.Reason != c.reason {
			t.Errorf("%s: got %v, want reason %s", name, err, c.reason)
		}
	}
}

// A tar stream cut between two members reads as a clean end to archive/tar, so the end marker is required.
func TestOpenArchiveRefusesACutStream(t *testing.T) {
	full := tarOf(t, member{name: "zeros", body: string(make([]byte, 2048))}, member{name: "b", body: "x"})
	const first, second = 512 + 2048, 512 + 512
	for _, n := range []int{0, first, first + second, first + second + 512} {
		var gz bytes.Buffer
		z := gzip.NewWriter(&gz)
		z.Write(full[:n])
		z.Close()
		for _, b := range [][]byte{full[:n], gz.Bytes()} {
			a, err := OpenArchive(bytes.NewReader(b), ArchiveLimits{})
			var refused *ArchiveError
			if a != nil || !errors.As(err, &refused) || refused.Reason != "malformed" {
				t.Errorf("cut at %d: %v, want malformed", n, err)
			}
		}
	}
	openTar(t, full[:first+second+1024])
}

func TestArchiveResumeRefusesAnotherReader(t *testing.T) {
	own := runArchive(t, ArchiveOptions{})
	if !bytes.Contains(own[:bytes.IndexByte(own, '\n')], []byte(`"reader":"sha256:`)) {
		t.Errorf("the header names no reader: %s", own)
	}
	old := runArchive(t, ArchiveOptions{Reader: "old"})
	path := filepath.Join(t.TempDir(), "out.jsonl")
	for _, prior := range [][]byte{old, old[:len(old)/2]} {
		if err := os.WriteFile(path, prior, 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ResumeArchive(context.Background(), f, archiveRoots(t), ArchiveOptions{Reader: "new"})
		f.Close()
		if !errors.Is(err, ErrResume) {
			t.Errorf("resume by another reader: %v", err)
		}
	}
}

func archiveRoots(t *testing.T) []ArchiveRoot {
	t.Helper()
	var one, two []member
	for _, n := range []string{"e.go", "b.go", "d/c.go", "a.go"} {
		one = append(one, member{name: n, body: "package p\n\nfunc F() {}\n"})
	}
	two = append(two, member{name: "z.py", body: "def f():\n    pass\n"})
	return []ArchiveRoot{{Name: "web", Tree: openTar(t, tarOf(t, two...))}, {Name: "api", Tree: openTar(t, tarOf(t, one...))}}
}

func runArchive(t *testing.T, o ArchiveOptions) []byte {
	t.Helper()
	var out bytes.Buffer
	if _, err := WriteArchive(context.Background(), &out, archiveRoots(t), o); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestArchiveShardsWriteStableRows(t *testing.T) {
	one := runArchive(t, ArchiveOptions{Shards: 1})
	if many := runArchive(t, ArchiveOptions{Shards: 3}); !bytes.Equal(one, many) {
		t.Fatalf("shard count changed the output:\n%s\n%s", one, many)
	}
	var order []string
	for _, l := range strings.SplitAfter(string(one), "\n") {
		if strings.HasPrefix(l, `{"row":"file"`) {
			order = append(order, l[:strings.Index(l, `,"error"`)])
		}
	}
	want := []string{"api a.go", "api b.go", "api d/c.go", "api e.go", "web z.py"}
	if len(order) != len(want) {
		t.Fatalf("rows %q", order)
	}
	for i, w := range want {
		root, path, _ := strings.Cut(w, " ")
		if order[i] != `{"row":"file","root":"`+root+`","path":"`+path+`"` {
			t.Errorf("row %d is %s, want %s", i, order[i], w)
		}
	}
	sum, err := ValidateArchive(bytes.NewReader(one))
	if err != nil || sum.Files != 5 || sum.Errors != 0 || sum.Incomplete != 0 {
		t.Errorf("summary %+v, %v", sum, err)
	}
}

func TestArchiveTruncatedStreamFailsFooterValidation(t *testing.T) {
	full := runArchive(t, ArchiveOptions{})
	lines := bytes.SplitAfter(full, []byte("\n"))
	for n := 0; n < len(full); n += 7 {
		if _, err := ValidateArchive(bytes.NewReader(full[:n])); !errors.Is(err, ErrTruncated) {
			t.Fatalf("cut at %d: %v", n, err)
		}
	}
	if _, err := ValidateArchive(bytes.NewReader(full[:len(full)-1])); !errors.Is(err, ErrTruncated) {
		t.Errorf("footer with no newline: %v", err)
	}
	dropped := bytes.Join(append(append([][]byte{}, lines[:2]...), lines[3:]...), nil)
	for name, b := range map[string][]byte{"dropped row": dropped, "trailing": append(bytes.Clone(full), "x\n"...)} {
		if _, err := ValidateArchive(bytes.NewReader(b)); !errors.Is(err, ErrCorrupt) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestArchiveResumeIsByteEqual(t *testing.T) {
	full := runArchive(t, ArchiveOptions{Shards: 2})
	path := filepath.Join(t.TempDir(), "out.jsonl")
	resume := func(prior []byte) ([]byte, error) {
		if err := os.WriteFile(path, prior, 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		sum, err := ResumeArchive(context.Background(), f, archiveRoots(t), ArchiveOptions{Shards: 2})
		if err == nil && sum.Files != 5 {
			t.Errorf("summary %+v", sum)
		}
		got, rerr := os.ReadFile(path)
		if rerr != nil {
			t.Fatal(rerr)
		}
		return got, err
	}
	first := bytes.IndexByte(full, '\n') + 1
	second := first + bytes.IndexByte(full[first:], '\n') + 1
	for _, n := range []int{0, 5, first, first + 9, second, len(full) - 1, len(full)} {
		if got, err := resume(full[:n]); err != nil || !bytes.Equal(got, full) {
			t.Fatalf("resume from %d: %v\n%s", n, err, got)
		}
	}
	for name, prior := range map[string][]byte{
		"foreign":  []byte("notes\n"),
		"no line":  []byte("notes"),
		"other":    append(bytes.Clone(full[:first]), `{"row":"file","root":"api","path":"q.go"}`+"\n"...),
		"trailing": append(bytes.Clone(full), "x\n"...),
	} {
		if got, err := resume(prior); !errors.Is(err, ErrResume) || !bytes.Equal(got, prior) {
			t.Errorf("%s: %v, file changed %t", name, err, !bytes.Equal(got, prior))
		}
	}
}

func TestArchiveKilledShardResumesByteEqual(t *testing.T) {
	want := runArchive(t, ArchiveOptions{Shards: 2})
	t.Setenv(dieEnv, filepath.Join(t.TempDir(), "died"))
	if got := runArchive(t, ArchiveOptions{Shards: 2}); !bytes.Equal(got, want) {
		t.Errorf("a shard killed once changed the output:\n%s", got)
	}
	if _, err := os.Stat(os.Getenv(dieEnv)); err != nil {
		t.Fatal("no shard was killed")
	}
}

func TestArchiveShardThatAlwaysDiesIsAnIncompleteRow(t *testing.T) {
	t.Setenv(dieEnv, "always")
	got := runArchive(t, ArchiveOptions{})
	sum, err := ValidateArchive(bytes.NewReader(got))
	if err != nil || sum.Incomplete != 1 || !bytes.Contains(got, []byte(`"stop":"`+StopDied+`"`)) {
		t.Errorf("%+v %v\n%s", sum, err, got)
	}
}

var _ fs.ReadDirFS = (*Archive)(nil)

// Legacy archives remain valid and resumable without rewriting retained rows.
func TestArchiveLegacyHeaderCompatibility(t *testing.T) {
	full := runArchive(t, ArchiveOptions{Shards: 2})
	first := bytes.IndexByte(full, '\n') + 1
	if !bytes.Contains(full[:first], []byte(`"schema":"archive","tier":"provisional"`)) {
		t.Fatalf("header: %s", full[:first])
	}
	legacyHeader := bytes.Replace(full[:first], []byte(`,"schema":"archive","tier":"provisional"`), nil, 1)
	footer := bytes.LastIndex(full[:len(full)-1], []byte("\n")) + 1
	body := append(bytes.Clone(legacyHeader), full[first:footer]...)
	sum := sha256.Sum256(body)
	var f footerRow
	if err := json.Unmarshal(bytes.TrimSpace(full[footer:]), &f); err != nil {
		t.Fatal(err)
	}
	f.Digest = fmt.Sprintf("sha256:%x", sum)
	end, err := jsonLine(f)
	if err != nil {
		t.Fatal(err)
	}
	legacy := append(body, end...)
	if _, err := ValidateArchive(bytes.NewReader(legacy)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "legacy.jsonl")
	firstFile := len(legacyHeader) + bytes.IndexByte(body[len(legacyHeader):], '\n') + 1
	for _, prior := range [][]byte{legacy, body, body[:firstFile]} {
		if err := os.WriteFile(path, prior, 0600); err != nil {
			t.Fatal(err)
		}
		file, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ResumeArchive(context.Background(), file, archiveRoots(t), ArchiveOptions{Shards: 2})
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, legacy) {
			t.Fatalf("legacy resume: %v", err)
		}
	}
	tampered := bytes.Replace(bytes.Clone(legacy), []byte(`"reader":`), []byte(`"readex":`), 1)
	if _, err := ValidateArchive(bytes.NewReader(tampered)); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("tamper: %v", err)
	}
}

func TestArchiveResumeLegacyHeaderWithIdentityLikeReader(t *testing.T) {
	o := ArchiveOptions{Reader: `prefix,"schema":"archive","tier":"provisional"`, Shards: 2}
	full := runArchive(t, o)
	first := bytes.IndexByte(full, '\n') + 1
	var h headerRow
	if err := json.Unmarshal(full[:first], &h); err != nil {
		t.Fatal(err)
	}
	h.Schema, h.Tier = "", ""
	legacy, err := jsonLine(h)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "legacy.jsonl")
	if err := os.WriteFile(path, legacy, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ResumeArchive(context.Background(), f, archiveRoots(t), o)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(got, legacy) {
		t.Fatalf("legacy header changed: %s", got)
	}
	if _, err := ValidateArchive(bytes.NewReader(got)); err != nil {
		t.Fatal(err)
	}
}

// A matching path does not prove that the retained result is the one
// the reader wrote. Never replace the evidence of a damaged prefix.
func TestArchiveResumeRejectsChangedResults(t *testing.T) {
	full := runArchive(t, ArchiveOptions{})
	lines := bytes.SplitAfter(full, []byte("\n"))
	changed := bytes.Replace(lines[1], []byte(`"error":""`), []byte(`"error":"edited"`), 1)
	if bytes.Equal(changed, lines[1]) {
		t.Fatal("missing fixture error field")
	}
	legacy := func(line []byte) []byte {
		if i := bytes.LastIndex(line, []byte(`,"row_digest":`)); i >= 0 {
			return append(bytes.Clone(line[:i]), '}', '\n')
		}
		return line
	}
	for name, row := range map[string][]byte{"changed": changed, "removed digest": legacy(lines[1])} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "partial.jsonl")
			partial := append(bytes.Clone(lines[0]), row...)
			if err := os.WriteFile(path, partial, 0o600); err != nil {
				t.Fatal(err)
			}
			f, err := os.OpenFile(path, os.O_RDWR, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			_, err = ResumeArchive(t.Context(), f, archiveRoots(t), ArchiveOptions{})
			if !errors.Is(err, ErrResume) {
				t.Errorf("unverified prefix accepted: %v", err)
			}
			if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, partial) {
				t.Errorf("partial stream was modified: %v", err)
			}
		})
	}
	// Rebuild only the footer, as an unsafe resume used to do. These
	// streams have the correct outer digest, even for an edited row.
	reseal := func(rows [][]byte) []byte {
		body := bytes.Join(rows, nil)
		end, err := jsonLine(footerRow{Row: "footer", ArchiveSummary: ArchiveSummary{Files: 5},
			Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(body))})
		if err != nil {
			t.Fatal(err)
		}
		return append(body, end...)
	}
	body := lines[:len(lines)-2]
	old := append([][]byte{}, body...)
	for i := 1; i < len(old); i++ {
		old[i] = legacy(old[i])
	}
	if _, err := ValidateArchive(bytes.NewReader(reseal(old))); err != nil {
		t.Fatalf("valid legacy stream: %v", err)
	}
	altered := append([][]byte{}, body...)
	altered[1] = bytes.Replace(lines[1], []byte(`"name":"F"`), []byte(`"name":"G"`), 1)
	if bytes.Equal(altered[1], lines[1]) {
		t.Fatal("fixture missing symbol")
	}
	if _, err := ValidateArchive(bytes.NewReader(reseal(altered))); !errors.Is(err, ErrCorrupt) {
		t.Errorf("resealed edit: %v", err)
	}
	altered[1] = old[1]
	if _, err := ValidateArchive(bytes.NewReader(reseal(altered))); !errors.Is(err, ErrCorrupt) {
		t.Errorf("mixed digest modes: %v", err)
	}
	old[1], old[2] = old[2], old[1]
	if _, err := ValidateArchive(bytes.NewReader(reseal(old))); !errors.Is(err, ErrCorrupt) {
		t.Errorf("out-of-order legacy files: %v", err)
	}
}

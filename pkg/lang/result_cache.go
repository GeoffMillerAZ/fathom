package lang

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// ResultCache keeps readings on disk so the same file is not parsed twice,
// provisional. It is safe for concurrent use.
type ResultCache struct {
	dir      string // empty when the identity is unknown: nothing is read or kept
	identity string
}

// OpenResultCache opens a result cache under dir for readings made by
// identity, provisional. A cached result is returned as the reading, so dir
// follows the rules of EnableCompilationCache: an absolute path that no other
// user can write, created with mode 0700 when absent. An identity with no
// Digest names no reader, so the cache it opens keeps nothing.
func OpenResultCache(dir string, identity ReaderIdentity) (*ResultCache, error) {
	if dir == "" || !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("lang: result cache needs an absolute directory, got %q", dir)
	}
	if identity.Digest == "" {
		return &ResultCache{}, nil
	}
	results := filepath.Join(dir, "results")
	if err := os.MkdirAll(results, 0o700); err != nil {
		return nil, fmt.Errorf("lang: result cache: %w", err)
	}
	if fi, err := os.Lstat(results); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("lang: result cache: results must be a directory, not a symlink")
	}
	for _, d := range []string{dir, results} {
		if err := privateDir(d, "result cache", "it holds readings"); err != nil {
			return nil, err
		}
	}
	return &ResultCache{dir: results, identity: identity.Digest}, nil
}

type resultCacheKey struct{}

// WithResultCache returns a context in which Reader.Extract uses cache, including
// reads made by tree views. A nil cache disables reuse for an independent read.
// The caller supplies the reader identity to OpenResultCache. Provisional.
func WithResultCache(ctx context.Context, cache *ResultCache) context.Context {
	return context.WithValue(ctx, resultCacheKey{}, cache)
}

// cacheEntry preserves the fields that the JSON form of a Result leaves out.
type cacheEntry struct {
	Key             string         `json:"key"`
	Result          Result         `json:"result"`
	Joins           *Joins         `json:"joins"`
	SyntaxChecked   bool           `json:"syntax_checked"`
	MarkdownLinks   []MarkdownLink `json:"markdown_links"`
	MarkdownImages  int            `json:"markdown_images"`
	MarkdownAnchors []string       `json:"markdown_anchors"`
}

// Extract is r.Extract, answered from the cache when this identity has read
// these bytes, at this path, beside these siblings, with a Reader of this
// shape. A reading that is Incomplete, or was not started or not finished in
// time, is never kept. A Reader with a Go extractor is not cached, since its
// code has no digest. An entry that cannot be read back is a miss, and one
// that cannot be written is left out.
func (c *ResultCache) Extract(ctx context.Context, r *Reader, f File) (Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	key := c.key(r, f)
	if key == "" || f.Path == "" || len(f.Siblings) > maxSiblings || r.closing.Load() || ctx.Err() != nil {
		return r.extract(ctx, f)
	}
	name := filepath.Join(c.dir, key+".json")
	if res, ok := loadResult(name, key); ok {
		return res, nil
	}
	res, err := r.extract(ctx, f)
	if err == nil && ctx.Err() == nil && !res.Incomplete && res.Stop == "" && res.Skipped != SkipBusy && res.Skipped != SkipDeadline {
		c.store(name, key, res)
	}
	return res, err
}

// key names one reading, or is empty when the reading cannot be named.
func (c *ResultCache) key(r *Reader, f File) string {
	if c.dir == "" || len(r.natives) > 0 || r.pack != nil && r.packDigest == "" {
		return ""
	}
	h := sha256.New()
	content := sha256.Sum256(f.Src)
	writeField(h, c.identity)
	writeField(h, strconv.Itoa(r.maxFile))
	writeField(h, r.deadline.String())
	writeField(h, strconv.FormatUint(uint64(tsengine.MemoryLimit()), 10))
	writeField(h, r.packDigest)
	writeField(h, strconv.Itoa(len(r.dialects)))
	for _, d := range r.dialects {
		writeField(h, d.ID)
	}
	writeField(h, filepath.ToSlash(f.Path))
	writeField(h, string(content[:]))
	for _, s := range f.Siblings {
		writeField(h, s)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// writeField adds s with its length, so no two lists of fields hash alike.
func writeField(h hash.Hash, s string) {
	var n [8]byte
	binary.BigEndian.PutUint64(n[:], uint64(len(s)))
	h.Write(n[:])
	h.Write([]byte(s))
}

// packDigest digests every file of a dialect pack, or is empty when one
// cannot be read.
func packDigest(fsys fs.FS) string {
	h := sha256.New()
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		writeField(h, p)
		writeField(h, string(data))
		return nil
	})
	if err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// loadResult reads an entry: the digest of its body, a newline and the body.
func loadResult(name, key string) (Result, bool) {
	data, err := os.ReadFile(name)
	if err != nil {
		return Result{}, false
	}
	sum, body, _ := strings.Cut(string(data), "\n")
	if got := sha256.Sum256([]byte(body)); sum != hex.EncodeToString(got[:]) {
		return Result{}, false
	}
	return decodeResult([]byte(body), key)
}

func decodeResult(body []byte, key string) (Result, bool) {
	var e cacheEntry
	if json.Unmarshal(body, &e) != nil || e.Key != key {
		return Result{}, false
	}
	e.Result.Joins = e.Joins
	e.Result.MarkdownLinks, e.Result.MarkdownImages, e.Result.MarkdownAnchors = e.MarkdownLinks, e.MarkdownImages, e.MarkdownAnchors
	if e.SyntaxChecked && e.Result.SyntaxErrors == nil {
		e.Result.SyntaxErrors = []SyntaxError{}
	}
	return e.Result, true
}

// store writes res unless it would not read back as it is (JSON replaces
// bytes that are not UTF-8).
func (c *ResultCache) store(name, key string, res Result) {
	body, err := json.Marshal(cacheEntry{Key: key, Result: res, Joins: res.Joins, SyntaxChecked: res.SyntaxErrors != nil,
		MarkdownLinks: res.MarkdownLinks, MarkdownImages: res.MarkdownImages, MarkdownAnchors: res.MarkdownAnchors})
	if err != nil {
		return
	}
	if back, ok := decodeResult(body, key); !ok || !reflect.DeepEqual(back, res) {
		return
	}
	tmp, err := os.CreateTemp(c.dir, "entry-*")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name()) // nothing is left there after the rename
	sum := sha256.Sum256(body)
	_, err = tmp.WriteString(hex.EncodeToString(sum[:]) + "\n" + string(body))
	if closeErr := tmp.Close(); err == nil && closeErr == nil {
		_ = os.Rename(tmp.Name(), name)
	}
}

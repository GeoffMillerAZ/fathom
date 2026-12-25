package gittree

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// oid is a SHA-1 object id.
type oid [sha1.Size]byte

func (o oid) String() string { return hex.EncodeToString(o[:]) }

func parseOID(s string) (oid, bool) {
	var o oid
	if len(s) != 2*len(o) || strings.ToLower(s) != s {
		return o, false
	}
	_, err := hex.Decode(o[:], []byte(s))
	return o, err == nil
}

// maxTextBytes bounds a ref, HEAD or configuration file, and maxIndexBytes a
// pack index or packed-refs.
const (
	maxTextBytes  = 1 << 20
	maxIndexBytes = 1 << 30
)

// Pack object types that name a delta.
const (
	packOfsDelta = 6
	packRefDelta = 7
)

var packKinds = map[byte]string{1: "commit", 2: "tree", 3: "blob", 4: "tag"}

type store struct {
	gitDir, common string
	limits         Limits
	packs          []*pack
}

// pack is one pack file and its parsed version 2 index.
type pack struct {
	path                  string
	fanout                [256]uint32
	ids, offsets, offset8 []byte
}

func readFile(name string, limit int64) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file: %w", filepath.Base(name), ErrCorrupt)
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = fmt.Errorf("%s is over %d bytes: %w", filepath.Base(name), limit, ErrLimit)
	}
	return b, err
}

// openStore finds the git directory of dir and reads its pack indexes.
func openStore(dir string, limits Limits) (*store, error) {
	gitDir := dir
	dot := filepath.Join(dir, ".git")
	if info, err := os.Stat(dot); err == nil {
		gitDir = dot
		if !info.IsDir() {
			b, err := readFile(dot, maxTextBytes)
			if err != nil {
				return nil, err
			}
			target, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
			if !ok {
				return nil, fmt.Errorf(".git file without gitdir: %w", ErrCorrupt)
			}
			gitDir = joinDir(dir, target)
		}
	}
	s := &store{gitDir: gitDir, common: gitDir, limits: limits}
	if b, err := readFile(filepath.Join(gitDir, "commondir"), maxTextBytes); err == nil {
		s.common = joinDir(gitDir, strings.TrimSpace(string(b)))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if info, err := os.Stat(filepath.Join(s.common, "objects")); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("no git object store: %w", ErrNotFound)
	}
	packDir := filepath.Join(s.common, "objects", "pack")
	entries, err := os.ReadDir(packDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		base, ok := strings.CutSuffix(e.Name(), ".idx")
		if !ok {
			continue
		}
		p, err := readIndex(filepath.Join(packDir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("pack index %s: %w", e.Name(), err)
		}
		p.path = filepath.Join(packDir, base+".pack")
		s.packs = append(s.packs, p)
	}
	return s, nil
}

func joinDir(base, target string) string {
	target = filepath.FromSlash(target)
	if filepath.IsAbs(target) {
		return target
	}
	return filepath.Join(base, target)
}

func readIndex(name string) (*pack, error) {
	b, err := readFile(name, maxIndexBytes)
	if err != nil {
		return nil, err
	}
	const header = 8 + 256*4
	if len(b) < header || string(b[:4]) != "\xfftOc" || binary.BigEndian.Uint32(b[4:]) != 2 {
		return nil, fmt.Errorf("not a version 2 index: %w", ErrUnsupported)
	}
	p := &pack{}
	for i := range p.fanout {
		p.fanout[i] = binary.BigEndian.Uint32(b[8+4*i:])
		if i > 0 && p.fanout[i] < p.fanout[i-1] {
			return nil, fmt.Errorf("fanout out of order: %w", ErrCorrupt)
		}
	}
	n := int64(p.fanout[255])
	// Ids, CRCs and offsets, then large offsets and two checksums.
	large := int64(len(b)) - header - n*(sha1.Size+8) - 2*sha1.Size
	if large < 0 || large%8 != 0 {
		return nil, fmt.Errorf("truncated: %w", ErrCorrupt)
	}
	rest := b[header:]
	p.ids, rest = rest[:n*sha1.Size], rest[n*sha1.Size+n*4:]
	p.offsets, rest = rest[:n*4], rest[n*4:]
	p.offset8 = rest[:large]
	return p, nil
}

// find returns the pack offset of id.
func (p *pack) find(id oid) (int64, bool, error) {
	lo, hi := 0, int(p.fanout[id[0]])
	if id[0] > 0 {
		lo = int(p.fanout[id[0]-1])
	}
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		switch c := bytes.Compare(p.ids[mid*sha1.Size:(mid+1)*sha1.Size], id[:]); {
		case c < 0:
			lo = mid + 1
		case c > 0:
			hi = mid
		default:
			off := binary.BigEndian.Uint32(p.offsets[mid*4:])
			if off&0x80000000 == 0 {
				return int64(off), true, nil
			}
			i := int(off &^ 0x80000000)
			if i >= len(p.offset8)/8 {
				return 0, false, fmt.Errorf("large offset out of range: %w", ErrCorrupt)
			}
			v := binary.BigEndian.Uint64(p.offset8[i*8:])
			if v > 1<<62 {
				return 0, false, fmt.Errorf("large offset out of range: %w", ErrCorrupt)
			}
			return int64(v), true, nil
		}
	}
	return 0, false, nil
}

func (s *store) locate(id oid) (*pack, int64, error) {
	for _, p := range s.packs {
		off, ok, err := p.find(id)
		if err != nil || ok {
			return p, off, err
		}
	}
	return nil, 0, nil
}

// readKind reads an object, verifies its id and requires its type.
func (s *store) readKind(id oid, want string) ([]byte, error) {
	kind, content, err := s.read(id)
	if err != nil {
		return nil, err
	}
	if kind != want {
		return nil, fmt.Errorf("object %s is a %s, not a %s: %w", id, kind, want, ErrCorrupt)
	}
	return content, nil
}

// read returns the type and bytes of id, verified against id.
func (s *store) read(id oid) (string, []byte, error) {
	p, off, err := s.locate(id)
	var kind string
	var content []byte
	switch {
	case err != nil:
	case p == nil:
		kind, content, err = s.readLoose(id)
	default:
		kind, content, err = s.readPacked(p, off)
	}
	if err != nil {
		return "", nil, fmt.Errorf("object %s: %w", id, err)
	}
	h := sha1.New()
	fmt.Fprintf(h, "%s %d\x00", kind, len(content))
	h.Write(content)
	if oid(h.Sum(nil)) != id {
		return "", nil, fmt.Errorf("object %s: bytes do not hash to the id: %w", id, ErrCorrupt)
	}
	return kind, content, nil
}

// size returns the length the store states for id. It is not verified until
// the object is read.
func (s *store) size(id oid) (int64, error) {
	p, off, err := s.locate(id)
	if err != nil {
		return 0, err
	}
	if p == nil {
		l, err := s.openLoose(id)
		if err != nil {
			return 0, fmt.Errorf("object %s: %w", id, err)
		}
		defer l.close()
		return l.size, nil
	}
	f, err := os.Open(p.path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	o, err := s.packObject(f, off)
	if err != nil {
		return 0, fmt.Errorf("object %s: %w", id, err)
	}
	if o.kind != packOfsDelta && o.kind != packRefDelta {
		return o.size, nil
	}
	z, err := zlib.NewReader(o.data)
	if err != nil {
		return 0, fmt.Errorf("object %s: %w: %w", id, ErrCorrupt, err)
	}
	r := bufio.NewReader(z)
	_, err1 := binary.ReadUvarint(r)
	n, err2 := binary.ReadUvarint(r)
	if err1 != nil || err2 != nil {
		return 0, fmt.Errorf("object %s: delta size unreadable: %w", id, ErrCorrupt)
	}
	if n > uint64(s.limits.MaxObjectBytes) {
		return 0, fmt.Errorf("object %s: over %d bytes: %w", id, s.limits.MaxObjectBytes, ErrLimit)
	}
	return int64(n), nil
}

type loose struct {
	kind string
	size int64
	body *bufio.Reader
	file *os.File
	raw  *bufio.Reader
}

func (l *loose) close() { l.file.Close() }

// openLoose opens a loose object and reads its header.
func (s *store) openLoose(id oid) (*loose, error) {
	hexID := id.String()
	f, err := os.Open(filepath.Join(s.common, "objects", hexID[:2], hexID[2:]))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	fail := func() (*loose, error) {
		f.Close()
		return nil, fmt.Errorf("loose object header: %w", ErrCorrupt)
	}
	raw := bufio.NewReader(f)
	z, err := zlib.NewReader(raw)
	if err != nil {
		return fail()
	}
	l := &loose{body: bufio.NewReader(z), file: f, raw: raw}
	// A type, a space, a decimal size and a zero byte fit in 32 bytes.
	var header []byte
	for len(header) < 32 {
		c, err := l.body.ReadByte()
		if err != nil {
			return fail()
		}
		if c == 0 {
			break
		}
		header = append(header, c)
	}
	kind, size, ok := strings.Cut(string(header), " ")
	n, err := strconv.ParseUint(size, 10, 62)
	if !ok || err != nil {
		return fail()
	}
	l.kind, l.size = kind, int64(n)
	return l, nil
}

func (s *store) readLoose(id oid) (string, []byte, error) {
	l, err := s.openLoose(id)
	if err != nil {
		return "", nil, err
	}
	defer l.close()
	content, err := s.exactly(l.body, l.size)
	if err != nil {
		return "", nil, err
	}
	if _, err := l.raw.ReadByte(); err != io.EOF {
		return "", nil, fmt.Errorf("bytes after the loose object: %w", ErrCorrupt)
	}
	return l.kind, content, nil
}

// exactly reads size bytes that end their zlib stream, which checks its sum.
func (s *store) exactly(r io.Reader, size int64) ([]byte, error) {
	if size > s.limits.MaxObjectBytes {
		return nil, fmt.Errorf("object over %d bytes: %w", s.limits.MaxObjectBytes, ErrLimit)
	}
	// The buffer grows with what is read, never to a stated size up front.
	var b bytes.Buffer
	n, err := io.Copy(&b, io.LimitReader(r, size+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	if n != size {
		return nil, fmt.Errorf("length differs from the stated size: %w", ErrCorrupt)
	}
	return b.Bytes(), nil
}

func (s *store) inflate(r io.Reader, size int64) ([]byte, error) {
	z, err := zlib.NewReader(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	return s.exactly(z, size)
}

type packObject struct {
	kind    byte
	size    int64
	baseOff int64
	baseID  oid
	data    *bufio.Reader // the compressed bytes
}

// packObject reads the header of the object at off.
func (s *store) packObject(f *os.File, off int64) (packObject, error) {
	bad := fmt.Errorf("pack object header: %w", ErrCorrupt)
	o := packObject{}
	if off < 12 {
		return o, bad
	}
	r := bufio.NewReader(io.NewSectionReader(f, off, 1<<62-off))
	c, err := r.ReadByte()
	if err != nil {
		return o, bad
	}
	o.kind = c >> 4 & 7
	size := uint64(c & 15)
	for shift := 4; c&0x80 != 0; shift += 7 {
		if c, err = r.ReadByte(); err != nil || shift > 53 {
			return o, bad
		}
		size |= uint64(c&127) << shift
	}
	if size > uint64(s.limits.MaxObjectBytes) {
		return o, fmt.Errorf("object over %d bytes: %w", s.limits.MaxObjectBytes, ErrLimit)
	}
	o.size = int64(size)
	switch o.kind {
	case packOfsDelta:
		if c, err = r.ReadByte(); err != nil {
			return o, bad
		}
		back := int64(c & 127)
		for c&0x80 != 0 {
			if c, err = r.ReadByte(); err != nil || back >= off {
				return o, bad
			}
			back = (back+1)<<7 | int64(c&127)
		}
		if back <= 0 || back >= off {
			return o, bad
		}
		o.baseOff = off - back
	case packRefDelta:
		if _, err := io.ReadFull(r, o.baseID[:]); err != nil {
			return o, bad
		}
	default:
		if packKinds[o.kind] == "" {
			return o, bad
		}
	}
	o.data = r
	return o, nil
}

// readPacked rebuilds the object at off: it walks the delta chain down to a
// whole object, then applies the deltas back up. One delta is held at a time.
func (s *store) readPacked(p *pack, off int64) (string, []byte, error) {
	type link struct {
		pack *pack
		off  int64
	}
	var chain []link
	var kind string
	var content []byte
	for content == nil {
		f, err := os.Open(p.path)
		if err != nil {
			return "", nil, err
		}
		o, err := s.packObject(f, off)
		if err != nil {
			f.Close()
			return "", nil, err
		}
		if o.kind != packOfsDelta && o.kind != packRefDelta {
			kind = packKinds[o.kind]
			content, err = s.inflate(o.data, o.size)
			f.Close()
			if err != nil {
				return "", nil, err
			}
			if content == nil {
				content = []byte{}
			}
			break
		}
		f.Close()
		if len(chain) >= s.limits.MaxDeltaDepth {
			return "", nil, fmt.Errorf("delta chain over %d: %w", s.limits.MaxDeltaDepth, ErrLimit)
		}
		chain = append(chain, link{p, off})
		if o.kind == packOfsDelta {
			off = o.baseOff
			continue
		}
		next, nextOff, err := s.locate(o.baseID)
		if err != nil {
			return "", nil, err
		}
		if next == nil {
			if kind, content, err = s.readLoose(o.baseID); err != nil {
				return "", nil, fmt.Errorf("delta base %s: %w", o.baseID, err)
			}
			if content == nil {
				content = []byte{}
			}
			break
		}
		p, off = next, nextOff
	}
	for i := len(chain) - 1; i >= 0; i-- {
		f, err := os.Open(chain[i].pack.path)
		if err != nil {
			return "", nil, err
		}
		o, err := s.packObject(f, chain[i].off)
		var delta []byte
		if err == nil {
			delta, err = s.inflate(o.data, o.size)
		}
		f.Close()
		if err != nil {
			return "", nil, err
		}
		if content, err = s.apply(content, delta); err != nil {
			return "", nil, err
		}
	}
	return kind, content, nil
}

// apply rebuilds an object from its base and a delta.
func (s *store) apply(base, delta []byte) ([]byte, error) {
	bad := fmt.Errorf("malformed delta: %w", ErrCorrupt)
	from, n := binary.Uvarint(delta)
	if n <= 0 || from != uint64(len(base)) {
		return nil, bad
	}
	delta = delta[n:]
	size, n := binary.Uvarint(delta)
	if n <= 0 {
		return nil, bad
	}
	delta = delta[n:]
	if size > uint64(s.limits.MaxObjectBytes) {
		return nil, fmt.Errorf("object over %d bytes: %w", s.limits.MaxObjectBytes, ErrLimit)
	}
	out := []byte{}
	for len(delta) > 0 {
		op := delta[0]
		delta = delta[1:]
		var part []byte
		switch {
		case op&0x80 != 0: // copy from the base
			var at, length uint64
			for bit := range 7 {
				if op&(1<<bit) == 0 {
					continue
				}
				if len(delta) == 0 {
					return nil, bad
				}
				if bit < 4 {
					at |= uint64(delta[0]) << (8 * bit)
				} else {
					length |= uint64(delta[0]) << (8 * (bit - 4))
				}
				delta = delta[1:]
			}
			if length == 0 {
				length = 0x10000
			}
			if at+length > uint64(len(base)) {
				return nil, bad
			}
			part = base[at : at+length]
		case op != 0: // insert the next op bytes
			if int(op) > len(delta) {
				return nil, bad
			}
			part, delta = delta[:op], delta[op:]
		default:
			return nil, bad
		}
		if uint64(len(out)+len(part)) > size {
			return nil, bad
		}
		out = append(out, part...)
	}
	if uint64(len(out)) != size {
		return nil, bad
	}
	return out, nil
}

// treeOf resolves rev to a tree, peeling tags and commits. Each object on the
// way is verified.
func (s *store) treeOf(rev string) (oid, []byte, error) {
	id, err := openGitRevision(s, rev)
	if err != nil {
		return id, nil, err
	}
	for range 10 {
		kind, content, err := s.read(id)
		if err != nil {
			return id, nil, err
		}
		var key string
		switch kind {
		case "tree":
			return id, content, nil
		case "commit":
			key = "tree "
		case "tag":
			key = "object "
		default:
			return id, nil, fmt.Errorf("revision names a %s, not a tree: %w", kind, ErrUnsupported)
		}
		line, _, _ := strings.Cut(string(content), "\n")
		next, ok := strings.CutPrefix(line, key)
		parsed, valid := parseOID(next)
		if !ok || !valid {
			return id, nil, fmt.Errorf("%s %s: no %sline: %w", kind, id, key, ErrCorrupt)
		}
		id = parsed
	}
	return id, nil, fmt.Errorf("tag chain over 10: %w", ErrLimit)
}

// resolve reads a full object id or a ref name, in the order git tries names.
func (s *store) resolve(rev string) (oid, error) {
	if id, ok := parseOID(rev); ok {
		return id, nil
	}
	missing := fmt.Errorf("revision %q: %w", rev, ErrNotFound)
	if !fs.ValidPath(rev) || rev == "." || strings.ContainsAny(rev, "\\:~^?*[ ") {
		return oid{}, missing
	}
	var names []string
	if rev == "HEAD" || strings.HasPrefix(rev, "refs/") {
		names = []string{rev}
	} else {
		names = []string{"refs/" + rev, "refs/tags/" + rev, "refs/heads/" + rev, "refs/remotes/" + rev}
	}
	for _, name := range names {
		id, ok, err := s.ref(name, 0)
		if err != nil || ok {
			return id, err
		}
	}
	return oid{}, missing
}

// ref reads one ref: a file of the worktree or common directory, else a line
// of packed-refs.
func (s *store) ref(name string, depth int) (oid, bool, error) {
	if depth > 5 {
		return oid{}, false, fmt.Errorf("symbolic ref chain over 5: %w", ErrLimit)
	}
	for _, dir := range []string{s.gitDir, s.common} {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if info, err := os.Stat(file); err != nil || info.IsDir() {
			continue
		}
		b, err := readFile(file, maxTextBytes)
		if err != nil {
			return oid{}, false, err
		}
		text := strings.TrimSpace(string(b))
		if target, ok := strings.CutPrefix(text, "ref: "); ok {
			if !strings.HasPrefix(target, "refs/") || !fs.ValidPath(target) {
				return oid{}, false, fmt.Errorf("symbolic ref target: %w", ErrCorrupt)
			}
			return s.ref(target, depth+1)
		}
		id, ok := parseOID(text)
		if !ok {
			return oid{}, false, fmt.Errorf("ref %q: %w", name, ErrCorrupt)
		}
		return id, true, nil
	}
	b, err := readFile(filepath.Join(s.common, "packed-refs"), maxIndexBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return oid{}, false, nil
	}
	if err != nil {
		return oid{}, false, err
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		value, ref, ok := strings.Cut(strings.TrimSpace(line), " ")
		if ok && ref == name {
			id, valid := parseOID(value)
			if !valid {
				return oid{}, false, fmt.Errorf("packed ref %q: %w", name, ErrCorrupt)
			}
			return id, true, nil
		}
	}
	return oid{}, false, nil
}

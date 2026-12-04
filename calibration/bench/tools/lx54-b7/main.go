// Command lx54-b7 grades position independence over the T35 release pool.
package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type pin struct {
	dir, before, after string
}

var pins = []pin{
	{"cobra", "5f9c40898e795a9fb0fd5ca83b6e05c3720523d1", "40b5bc1437a564fc795d388b23835e84f54cd1d1"},
	{"go-cli", "fc19ff321a4b7f4198f788f08da20249c7950fbd", "45ffa3c668f7105e92089220d42aa64c9acbd11c"},
	{"prometheus", "cd875bd8c9211d7606981223d59ab3adf73432f2", "9ec59baffb547e24f1468a53eb82901e58feabd8"},
}

type declaration struct {
	key, text string
}

type occurrence struct {
	path, signature, body string
	start                 int
}

type catalog map[declaration][]occurrence

type count struct {
	pairs, sameOffset, equal, crossFile, keys int
}

var value = regexp.MustCompile(`^v1:sha256:[0-9a-f]{64}$`)

func git(ctx context.Context, clone string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, "git", append([]string{"-C", clone}, args...)...).Output()
}

func load(ctx context.Context, reader *lang.Reader, clone, commit string) (catalog, int, error) {
	tree, err := git(ctx, clone, "ls-tree", "-r", "-z", commit)
	if err != nil {
		return nil, 0, err
	}
	nodes := make(catalog)
	files := 0
	for entry := range bytes.SplitSeq(tree, []byte{0}) {
		meta, path, ok := strings.Cut(string(entry), "\t")
		if !ok || !strings.HasSuffix(path, ".go") {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) != 3 {
			return nil, files, fmt.Errorf("malformed Git tree entry")
		}
		if fields[1] != "blob" || (fields[0] != "100644" && fields[0] != "100755") {
			continue
		}
		src, err := git(ctx, clone, "cat-file", "blob", fields[2])
		if err != nil {
			return nil, files, err
		}
		res, err := reader.Extract(ctx, lang.File{Path: path, Src: src})
		if err != nil || res.Dialect != "go" || res.Skipped != "" || res.Incomplete {
			return nil, files, fmt.Errorf("incomplete Go blob read at %s: %v", path, err)
		}
		files++
		for _, s := range res.Symbols {
			if s.Node == nil {
				if s.SignatureFingerprint != "" || s.BodyFingerprint != "" {
					return nil, files, fmt.Errorf("fingerprint without a raw span at %s:%d", path, s.Line)
				}
				continue
			}
			start, end := s.Node.StartByte, s.Node.EndByte
			if start < 0 || start >= end || end > len(src) || s.Key == "" || s.FingerprintWithheld != "" {
				return nil, files, fmt.Errorf("invalid raw declaration span at %s:%d", path, s.Line)
			}
			id := declaration{s.Key, string(src[start:end])}
			nodes[id] = append(nodes[id], occurrence{path, s.SignatureFingerprint, s.BodyFingerprint, start})
		}
	}
	return nodes, files, nil
}

func compare(before, after catalog) count {
	var c count
	keys := make(map[string]struct{})
	for d, old := range before {
		for _, a := range old {
			for _, b := range after[d] {
				if a.start == b.start {
					c.sameOffset++
					continue
				}
				c.pairs++
				keys[d.key] = struct{}{}
				if a.path != b.path {
					c.crossFile++
				}
				if value.MatchString(a.signature) && a.signature == b.signature &&
					(a.body == "" || value.MatchString(a.body)) && a.body == b.body {
					c.equal++
				}
			}
		}
	}
	c.keys = len(keys)
	return c
}

func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("usage: lx54-b7 <directory containing cobra, go-cli and prometheus clones>")
	}
	if runtime.Version() != "go1.27.3" {
		return fmt.Errorf("need Go 1.27.3, have %s", runtime.Version())
	}
	ctx := context.Background()
	reader, err := lang.New()
	if err != nil {
		return err
	}
	defer reader.Close()
	var total, equal int
	for _, p := range pins {
		clone := filepath.Join(os.Args[1], p.dir)
		before, oldFiles, err := load(ctx, reader, clone, p.before)
		if err != nil {
			return fmt.Errorf("%s previous release: %w", p.dir, err)
		}
		after, newFiles, err := load(ctx, reader, clone, p.after)
		if err != nil {
			return fmt.Errorf("%s development release: %w", p.dir, err)
		}
		c := compare(before, after)
		fmt.Printf("%s files=%d/%d keys=%d moved-offset-pairs=%d equal=%d same-offset=%d cross-file=%d\n",
			p.dir, oldFiles, newFiles, c.keys, c.pairs, c.equal, c.sameOffset, c.crossFile)
		total += c.pairs
		equal += c.equal
	}
	fmt.Printf("total moved-offset-pairs=%d equal=%d\n", total, equal)
	if total < 30 || total != equal {
		return fmt.Errorf("B7 missed its population or equality bar")
	}
	return nil
}

func main() {
	log.SetFlags(0)
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

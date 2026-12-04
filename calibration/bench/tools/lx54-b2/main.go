// Command lx54-b2 replays the registered whole-cohort Go reformat reading.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const printerSHA = "798718e7bde7980be3a0c3649876fea538a56b5195ad32bfb2499aab0c6e2b7c"

var fingerprint = regexp.MustCompile(`^v1:sha256:[a-f0-9]{64}$`)

type cohort struct{ dir, commit string }

var cohorts = []cohort{
	{"cobra", "40b5bc1437a564fc795d388b23835e84f54cd1d1"},
	{"go-cli", "45ffa3c668f7105e92089220d42aa64c9acbd11c"},
	{"prometheus", "9ec59baffb547e24f1468a53eb82901e58feabd8"},
}

type lexeme struct {
	kind token.Token
	text string
}

func scan(src []byte) (tokens []lexeme, insertions []int, err error) {
	var s scanner.Scanner
	file := token.NewFileSet().AddFile("", -1, len(src))
	s.Init(file, src, func(pos token.Position, message string) {
		err = errors.Join(err, fmt.Errorf("%s: %s", pos, message))
	}, scanner.ScanComments)
	for {
		pos, kind, text := s.Scan()
		if kind == token.EOF {
			return
		}
		at := file.Offset(pos)
		if kind != token.SEMICOLON && at > 0 && (src[at-1] == ' ' || src[at-1] == '\t') {
			insertions = append(insertions, at)
		}
		if kind != token.COMMENT {
			tokens = append(tokens, lexeme{kind, text})
		}
	}
}

func unformat(src []byte, insertions []int) []byte {
	out := make([]byte, 0, len(src)+len(insertions))
	last := 0
	for _, at := range insertions {
		out = append(out, src[last:at]...)
		out = append(out, ' ')
		last = at
	}
	return append(out, src[last:]...)
}

type span struct{ start, end int }

type declaration struct {
	span
	kind, name      string
	hasBody         bool
	signature, body span
}

func declarations(src []byte) ([]declaration, error) {
	set := token.NewFileSet()
	f, err := parser.ParseFile(set, "input.go", src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	raw := set.File(f.Pos()).Offset
	var result []declaration
	nodeSpan := func(from, to token.Pos) span { return span{raw(from), raw(to)} }
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			kind := "func"
			if d.Recv != nil {
				kind = "method"
			}
			n := declaration{span: nodeSpan(d.Pos(), d.End()), kind: kind, name: d.Name.Name,
				signature: nodeSpan(d.Pos(), d.Type.End()), hasBody: d.Body != nil}
			if d.Body != nil {
				n.body = nodeSpan(d.Body.Pos(), d.Body.End())
			}
			result = append(result, n)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					end := s.Name.End()
					if s.TypeParams != nil {
						end = s.TypeParams.End()
					}
					if s.Assign.IsValid() {
						end = s.Assign + 1
					}
					result = append(result, declaration{span: nodeSpan(s.Pos(), s.End()), kind: "type",
						name: s.Name.Name, signature: nodeSpan(s.Pos(), end), hasBody: true,
						body: nodeSpan(s.Type.Pos(), s.Type.End())})
				case *ast.ValueSpec:
					if len(s.Names) != 1 || s.Names[0].Name == "_" ||
						(d.Tok == token.CONST && len(s.Values) == 0) {
						continue
					}
					n := declaration{span: nodeSpan(s.Pos(), s.End()), kind: d.Tok.String(),
						name: s.Names[0].Name, signature: nodeSpan(s.Pos(), s.End()), hasBody: len(s.Values) != 0}
					if n.hasBody {
						n.signature = nodeSpan(s.Pos(), s.Values[0].Pos())
						n.body = nodeSpan(s.Values[0].Pos(), s.Values[len(s.Values)-1].End())
					}
					result = append(result, n)
				}
			}
		}
	}
	return result, nil
}

func read(ctx context.Context, reader *lang.Reader, path string, src []byte) (map[span]lang.Symbol, error) {
	result, err := reader.Extract(ctx, lang.File{Path: path, Src: src})
	if err != nil {
		return nil, err
	}
	if result.Dialect != "go" || result.Skipped != "" || result.Incomplete {
		return nil, fmt.Errorf("door did not complete the Go read: %s %s %v", result.Dialect, result.Skipped, result.Notes)
	}
	index := make(map[span]lang.Symbol)
	for _, s := range result.Symbols {
		if s.Node == nil {
			if s.SignatureFingerprint != "" || s.BodyFingerprint != "" {
				return nil, fmt.Errorf("fingerprint without span at line %d", s.Line)
			}
			continue
		}
		key := span{s.Node.StartByte, s.Node.EndByte}
		if _, found := index[key]; found {
			return nil, fmt.Errorf("duplicate fingerprint span %v", key)
		}
		index[key] = s
	}
	return index, nil
}

func valid(s lang.Symbol, d declaration) bool {
	return s.FingerprintWithheld == "" && fingerprint.MatchString(s.SignatureFingerprint) &&
		(!d.hasBody && s.BodyFingerprint == "" || d.hasBody && fingerprint.MatchString(s.BodyFingerprint))
}

type counts struct {
	files, eligible, changed, equal int
}

func grade(ctx context.Context, reader *lang.Reader, printer, path string, orig []byte, total *counts) error {
	want, sites, err := scan(orig)
	if err != nil {
		return err
	}
	original, err := declarations(orig)
	if err != nil {
		return fmt.Errorf("original parse: %w", err)
	}
	unformatted := unformat(orig, sites)
	printed, err := command(ctx, unformatted, printer)
	if err != nil {
		return err
	}
	left, err := declarations(unformatted)
	if err != nil {
		return fmt.Errorf("unformatted parse: %w", err)
	}
	right, err := declarations(printed)
	if err != nil {
		return fmt.Errorf("printed parse: %w", err)
	}
	for _, src := range [][]byte{unformatted, printed} {
		got, _, err := scan(src)
		if err != nil || !slices.Equal(want, got) {
			return fmt.Errorf("native token sequence changed (scan error: %v)", err)
		}
	}
	if len(original) != len(left) || len(original) != len(right) {
		return fmt.Errorf("native eligible declaration count changed: %d %d %d", len(original), len(left), len(right))
	}
	before, err := read(ctx, reader, path, unformatted)
	if err != nil {
		return err
	}
	after, err := read(ctx, reader, path, printed)
	if err != nil {
		return err
	}
	if len(before) != len(left) || len(after) != len(right) {
		return fmt.Errorf("native/door span count differs: %d/%d before and %d/%d after", len(left), len(before), len(right), len(after))
	}
	total.files++
	total.eligible += len(original)
	for i, a := range left {
		b := right[i]
		for _, d := range []declaration{original[i], b} {
			if d.kind != a.kind || d.name != a.name || d.hasBody != a.hasBody {
				return fmt.Errorf("native declaration %d has different shape", i)
			}
		}
		x, y := before[a.span], after[b.span]
		if !valid(x, a) || !valid(y, b) {
			return fmt.Errorf("native declaration %d missing its fingerprint values", i)
		}
		if bytes.Equal(unformatted[a.start:a.end], printed[b.start:b.end]) {
			continue
		}
		total.changed++
		if x.SignatureFingerprint != y.SignatureFingerprint || x.BodyFingerprint != y.BodyFingerprint {
			return fmt.Errorf("native declaration %d at %v / %v changed fingerprint", i, a.span, b.span)
		}
		total.equal++
	}
	return nil
}

func command(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = bytes.NewReader(stdin)
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		err = fmt.Errorf("%s %v: %w: %s", name, args, err, exit.Stderr)
	}
	return out, err
}

func replay(ctx context.Context, reader *lang.Reader, printer, corpus string, c cohort) (counts, error) {
	var total counts
	git := func(args ...string) ([]byte, error) {
		return command(ctx, nil, "git", append([]string{"-C", filepath.Join(corpus, c.dir)}, args...)...)
	}
	tree, err := git("ls-tree", "-r", "-z", c.commit)
	if err != nil {
		return total, err
	}
	for _, entry := range bytes.Split(tree, []byte{0}) {
		meta, path, ok := strings.Cut(string(entry), "\t")
		if !ok || !strings.HasSuffix(path, ".go") {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) != 3 {
			return total, fmt.Errorf("unexpected git tree entry for %s", path)
		}
		mode, kind, blob := fields[0], fields[1], fields[2]
		if kind != "blob" || mode != "100644" && mode != "100755" {
			continue
		}
		src, err := git("cat-file", "blob", blob)
		if err != nil {
			return total, err
		}
		if err := grade(ctx, reader, printer, path, src, &total); err != nil {
			return total, fmt.Errorf("%s at %s: %w", path, blob, err)
		}
	}
	return total, nil
}

func commaControl(ctx context.Context, reader *lang.Reader) error {
	bodyValue := func(src string) (string, error) {
		got, err := read(ctx, reader, "control.go", []byte(src))
		if err != nil {
			return "", err
		}
		for _, symbol := range got {
			return symbol.BodyFingerprint, nil
		}
		return "", errors.New("comma control emitted no symbol fingerprint")
	}
	a, err := bodyValue("package p\nfunc f() { println(1) }\n")
	if err != nil {
		return err
	}
	b, err := bodyValue("package p\nfunc f() {\n println(\n  1,\n )\n}\n")
	if err != nil {
		return err
	}
	if !fingerprint.MatchString(a) || !fingerprint.MatchString(b) || a == b {
		return errors.New("manual trailing-comma control did not change the body value")
	}
	return nil
}

func run() error {
	if len(os.Args) != 2 {
		return errors.New("usage: lx54-b2 <directory containing cobra, go-cli and prometheus clones>")
	}
	if runtime.Version() != "go1.27.3" {
		return fmt.Errorf("need Go 1.27.3, have %s", runtime.Version())
	}
	printer := filepath.Join(runtime.GOROOT(), "bin", "gofmt")
	data, err := os.ReadFile(printer)
	if err != nil {
		return err
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" && digest != printerSHA {
		return fmt.Errorf("unexpected Darwin arm64 printer digest %s", digest)
	}
	fmt.Printf("printer %s %s/%s %s\n", runtime.Version(), runtime.GOOS, runtime.GOARCH, digest)
	reader, err := lang.New()
	if err != nil {
		return err
	}
	defer reader.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	var total counts
	for _, c := range cohorts {
		got, err := replay(ctx, reader, printer, os.Args[1], c)
		if err != nil {
			return fmt.Errorf("%s: %w", c.dir, err)
		}
		fmt.Printf("%s %s files=%d eligible=%d changed=%d equal=%d\n",
			c.dir, c.commit, got.files, got.eligible, got.changed, got.equal)
		total.files += got.files
		total.eligible += got.eligible
		total.changed += got.changed
		total.equal += got.equal
	}
	fmt.Printf("total files=%d eligible=%d changed=%d untouched=%d equal=%d\n",
		total.files, total.eligible, total.changed, total.eligible-total.changed, total.equal)
	if total.changed < 300 || total.changed != total.equal {
		return errors.New("B2 population or exact equality missed its bar")
	}
	if err := commaControl(ctx, reader); err != nil {
		return err
	}
	fmt.Println("manual trailing comma: changed")
	return nil
}

func main() {
	log.SetFlags(0)
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

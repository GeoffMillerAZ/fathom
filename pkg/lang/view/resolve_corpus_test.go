package view_test

import (
	"bytes"
	"cmp"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

var resolveExt = map[string]string{".go": "go", ".py": "python", ".ts": "typescript", ".tsx": "typescript", ".java": "java", ".rs": "rust",
	".js": "javascript", ".mjs": "javascript", ".cjs": "javascript", ".jsx": "javascript"}

// resolveUnrelated is one new declaration to append.
var resolveUnrelated = map[string]string{
	"go": "\nfunc zzUnrelated() {}\n", "python": "\n\ndef zz_unrelated():\n    pass\n", "typescript": "\nfunction zzUnrelated() {}\n",
	"java": "\nclass ZzUnrelated {}\n", "rust": "\nfn zz_unrelated() {}\n", "javascript": "\nfunction zzUnrelated() {}\n",
}

type resolveMutation struct{ Asked, Found, Ambiguous, Stale, Unread, Other, Wrong int }

func (m *resolveMutation) add(got view.Resolution, line int) {
	m.Asked++
	switch got.Status {
	case view.ResolveFound:
		m.Found++
		if got.Symbol.Line != line {
			m.Wrong++
		}
	case view.ResolveAmbiguous:
		m.Ambiguous++
	case view.ResolveStale:
		m.Stale++
	case view.ResolveUnread:
		m.Unread++
	default:
		m.Other++
	}
}

func (m *resolveMutation) merge(o resolveMutation) {
	m.Asked, m.Found, m.Ambiguous, m.Stale = m.Asked+o.Asked, m.Found+o.Found, m.Ambiguous+o.Ambiguous, m.Stale+o.Stale
	m.Unread, m.Other, m.Wrong = m.Unread+o.Unread, m.Other+o.Other, m.Wrong+o.Wrong
}

// resolveEdit changes the body of every function that has a body fingerprint and returns their indexes.
func resolveEdit(dialect string, src []byte, symbols []lang.Symbol) ([]byte, []int) {
	insert, back := "", 0
	switch dialect {
	case "go":
		insert, back = "\n_ = 0\n", 1
	case "python":
		insert = "; pass"
	case "javascript":
		insert, back = ";0;", 1
	default:
		return nil, nil
	}
	var edited, at []int
	for i, s := range symbols {
		if s.Node == nil || s.BodyFingerprint == "" || s.Canonical != "function" && s.Canonical != "method" {
			continue
		}
		if dialect == "javascript" && src[s.Node.EndByte-1] != '}' {
			continue // an expression body takes no statement
		}
		edited, at = append(edited, i), append(at, s.Node.EndByte-back)
	}
	slices.SortFunc(at, func(a, b int) int { return cmp.Compare(b, a) })
	out := slices.Clone(src)
	for _, n := range at {
		out = slices.Insert(out, n, []byte(insert)...)
	}
	return out, edited
}

func resolveMutate(t *testing.T, rd *lang.Reader, dialect, name string, src []byte, sums map[string]*resolveMutation) {
	r := resolveRead(t, rd, name, src)
	if r.Incomplete || r.Skipped != "" || r.SyntaxErrorCount > 0 {
		return
	}
	addresses := lang.SymbolAddresses(name, r.Symbols)
	ask := func(mutation string, now lang.Result, shift int, only []int, withPrint bool) {
		for i, s := range r.Symbols {
			if addresses[i] == "" || only != nil && !slices.Contains(only, i) {
				continue
			}
			expected := ""
			if withPrint {
				if expected = cmp.Or(s.BodyFingerprint, s.SignatureFingerprint); expected == "" {
					continue
				}
			}
			got := mustResolve(t, addresses[i], expected, now)
			line := s.Line + shift
			if s.Name == "<module>" { // the whole file, which starts on line 1 whatever is put above
				line = 1
			}
			if got.Status == view.ResolveFound && got.Symbol.Line != line {
				t.Logf("%s, %s: line %d, want %d", mutation, addresses[i], got.Symbol.Line, line)
			}
			sums[mutation].add(got, line)
		}
	}
	if !bytes.HasPrefix(src, []byte("#!")) {
		ask("two blank lines above", resolveRead(t, rd, name, append([]byte("\n\n"), src...)), 2, nil, false)
	}
	ask("unrelated declaration below", resolveRead(t, rd, name, append(slices.Clone(src), resolveUnrelated[dialect]...)), 0, nil, false)
	twin := src
	if dialect == "go" {
		at := bytes.Index(src, []byte("\nfunc "))
		if at < 0 {
			at = len(src)
		}
		twin = src[at:]
	}
	ask("a second copy below", resolveRead(t, rd, name, slices.Concat(src, []byte("\n"), twin)), 0, nil, false)
	if changed, edited := resolveEdit(dialect, src, r.Symbols); len(edited) > 0 {
		ask("every body edited", resolveRead(t, rd, name, changed), 0, edited, true)
	}
}

// TestResolveCorpusReading is the opt-in LP2-21 reading. FATHOM_LP221_REPO names a clean clone. It mutates every
// tracked file of the five dialects, then compares each side of the commits FATHOM_LP221_COMMITS lists.
func TestResolveCorpusReading(t *testing.T) {
	repo := os.Getenv("FATHOM_LP221_REPO")
	if repo == "" {
		t.Skip("FATHOM_LP221_REPO not set")
	}
	files := map[string][]string{}
	for _, name := range strings.Split(gitOut(t, repo, "ls-files", "-z"), "\x00") {
		if d := resolveExt[path.Ext(name)]; d != "" {
			files[d] = append(files[d], name)
		}
	}
	const workers = 6
	for _, dialect := range []string{"go", "java", "javascript", "python", "rust", "typescript"} {
		t.Run(dialect, func(t *testing.T) {
			var mu sync.Mutex
			var wg sync.WaitGroup
			total := map[string]*resolveMutation{}
			for w := range workers {
				rd := resolveReader(t)
				wg.Go(func() {
					sums := map[string]*resolveMutation{}
					for _, m := range []string{"two blank lines above", "unrelated declaration below", "a second copy below", "every body edited"} {
						sums[m] = &resolveMutation{}
					}
					for i := w; i < len(files[dialect]); i += workers {
						src, err := os.ReadFile(filepath.Join(repo, files[dialect][i]))
						if err != nil {
							continue
						}
						resolveMutate(t, rd, dialect, files[dialect][i], src, sums)
					}
					mu.Lock()
					defer mu.Unlock()
					for m, s := range sums {
						if total[m] == nil {
							total[m] = &resolveMutation{}
						}
						total[m].merge(*s)
					}
				})
			}
			wg.Wait()
			for m, s := range total {
				fmt.Printf("%s | %s | %+v\n", dialect, m, *s)
				if s.Wrong != 0 || m == "every body edited" && s.Found != 0 {
					t.Errorf("%s, %s: %+v", dialect, m, *s)
				}
			}
		})
	}
	t.Run("history", func(t *testing.T) {
		sums := map[string]*resolveTally{}
		rd := resolveReader(t)
		for _, commit := range strings.Fields(os.Getenv("FATHOM_LP221_COMMITS")) {
			for _, name := range strings.Fields(gitOut(t, repo, "diff-tree", "-r", "--no-commit-id", "--name-only", "--diff-filter=M", commit)) {
				d := resolveExt[path.Ext(name)]
				if d == "" {
					continue
				}
				var pair [2][]byte
				for i, rev := range []string{commit + "^", commit} {
					b, err := exec.Command("git", "-C", repo, "cat-file", "blob", rev+":"+name).Output()
					if err != nil {
						t.Fatal(err)
					}
					pair[i] = b
				}
				if !bytes.Equal(bytes.Join(bytes.Fields(pair[0]), nil), bytes.Join(bytes.Fields(pair[1]), nil)) {
					t.Fatalf("%s changes more than white space in %s", commit, name)
				}
				if sums[d] == nil {
					sums[d] = &resolveTally{}
				}
				resolveAcross(t, rd, name, pair[0], pair[1], sums[d])
			}
		}
		for d, s := range sums {
			fmt.Printf("history %s | %+v\n", d, *s)
			s.check(t)
		}
	})
}

package change

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

type flipHistory struct {
	Project string
	Path    string
	Steps   []flipStep
}

// flipStep is the index of a step's text and of its native reading, or -1 and
// -1 where the file is gone.
type flipStep [2]int

type flipNative struct {
	Unread string
	Sites  []struct {
		Entity, Name, Pinned string
	}
}

func readGzipJSON(t *testing.T, name string, into any) {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(z).Decode(into); err != nil {
		t.Fatal(err)
	}
}

func (s flipStep) reading(native []flipNative) flipNative {
	if s[1] < 0 {
		return flipNative{}
	}
	return native[s[1]]
}

// nativeFlips is the flips of one history by the native readings alone. A
// step without an answer for a site is passed over, so the flip spans it.
func nativeFlips(h flipHistory, native []flipNative) []string {
	var sites []map[string]string
	keys := map[string]bool{}
	for _, step := range h.Steps {
		at, seen := map[string]string{}, map[string]int{}
		for _, s := range step.reading(native).Sites {
			id := s.Entity + " " + s.Name
			seen[id]++
			id = fmt.Sprintf("%s %d", id, seen[id])
			at[id], keys[id] = s.Pinned, true
		}
		sites = append(sites, at)
	}
	var out []string
	for key := range keys {
		last, known := "", 0
		for i, at := range sites {
			answer := at[key]
			if answer != "yes" && answer != "no" {
				continue
			}
			if last != "" && last != answer {
				out = append(out, fmt.Sprintf("%s %s>%s(%d,%d]", key, last, answer, known, i))
			}
			last, known = answer, i
		}
	}
	slices.Sort(out)
	return out
}

func toolFlips(f Flips) []string {
	var out []string
	for _, s := range f.Sites {
		for _, p := range s.Flips {
			out = append(out, fmt.Sprintf("%s %s %d %s>%s(%d,%d]", s.Entity, s.Name, s.Occurrence, p.From, p.To, p.After, p.At))
		}
	}
	slices.Sort(out)
	return out
}

// graded drops the flips that span a step the native parser refused, where it
// gives no answer to compare with. It also counts them.
func graded(f *Flips, h flipHistory, native []flipNative) (ungraded int) {
	for i := range f.Sites {
		f.Sites[i].Flips = slices.DeleteFunc(f.Sites[i].Flips, func(p Flip) bool {
			refused := slices.ContainsFunc(h.Steps[p.After:p.At+1], func(s flipStep) bool { return s.reading(native).Unread != "" })
			if refused {
				ungraded++
			}
			return refused
		})
	}
	return ungraded
}

func spansRefused(flip string, h flipHistory, native []flipNative) bool {
	var after, at int
	if _, err := fmt.Sscanf(flip[strings.LastIndex(flip, "("):], "(%d,%d]", &after, &at); err != nil {
		return false
	}
	return slices.ContainsFunc(h.Steps[after:at+1], func(s flipStep) bool { return s.reading(native).Unread != "" })
}

// TestFindFlipsAgreesWithNativeHistory replays recorded file histories of
// public projects. The native readings are GitHub's workflow parser and
// BuildKit's parser at every step.
func TestFindFlipsAgreesWithNativeHistory(t *testing.T) {
	var corpus struct {
		Histories []flipHistory
		Texts     []string
	}
	var native []flipNative
	readGzipJSON(t, "testdata/flips/histories.json.gz", &corpus)
	readGzipJSON(t, "testdata/flips/native.json.gz", &native)

	var steps, flips, up, down, several, read, reused, masked, hidden, ungraded int
	projects := map[string]bool{}
	for _, h := range corpus.Histories {
		name := h.Project + " " + h.Path
		trees := make([]Step, len(h.Steps))
		for i, s := range h.Steps {
			tree := fstest.MapFS{}
			if s[0] >= 0 {
				tree[h.Path] = &fstest.MapFile{Data: []byte(corpus.Texts[s[0]])}
			}
			trees[i] = Step{Label: fmt.Sprint(i), Tree: tree}
		}
		kept := map[fileKey]fileReading{}
		got := findFlips(context.Background(), trees, Pinned(), kept)
		want := nativeFlips(h, native)
		ungraded += graded(&got, h, native)
		want = slices.DeleteFunc(want, func(flip string) bool { return spansRefused(flip, h, native) })
		if have := toolFlips(got); !slices.Equal(have, want) {
			t.Errorf("%s:\n tool   %q\n native %q", name, have, want)
		}
		steps, read, reused = steps+len(h.Steps), read+got.FilesRead, reused+got.FilesReused
		flips += len(want)
		if len(want) > 0 {
			projects[h.Project] = true
		}
		if len(want) > 1 {
			several++
		}
		for _, s := range got.Sites {
			for _, p := range s.Flips {
				if p.To == Yes {
					up++
				} else {
					down++
				}
				// One step next to the flip is unreadable. The step of the
				// flip is taken, else the one before where the answer turns
				// back at once.
				var span bool
				held := false
				for _, gone := range []int{p.At, p.After} {
					broken := slices.Clone(trees)
					broken[gone].Tree = nil
					for _, other := range findFlips(context.Background(), broken, Pinned(), kept).Sites {
						if other.Path != s.Path || other.Entity != s.Entity || other.Name != s.Name || other.Occurrence != s.Occurrence {
							continue
						}
						for _, w := range other.Flips {
							held = held || w.From == p.From && w.To == p.To && w.After < p.At && p.At <= w.At && w.At-w.After > 1
						}
						if gone == p.At {
							span = slices.ContainsFunc(other.Unknown, func(u UnknownSpan) bool {
								return u.First <= gone && gone <= u.Last
							})
						}
					}
					if held {
						break
					}
				}
				switch {
				case held:
					masked++
				// No other step holds evidence of the flip: the next known
				// answer turns back, or no later step knows the site. Both
				// sides gave no window above, and the step must read unknown.
				case span && (slices.ContainsFunc(s.Flips, func(back Flip) bool { return back.After == p.At }) ||
					slices.ContainsFunc(s.Unknown, func(gone UnknownSpan) bool { return gone.First == p.At+1 && gone.Last == len(trees)-1 })):
					hidden++
					t.Logf("%s: unread span, no window: %s %s step %d", name, s.Entity, s.Name, p.At)
				default:
					t.Errorf("%s: masked flip not reported: %s %s step %d", name, s.Entity, s.Name, p.At)
				}
			}
		}
	}
	t.Logf("histories=%d projects=%d steps=%d flips=%d pin=%d unpin=%d several=%d windows=%d hidden=%d read=%d reused=%d ungraded=%d",
		len(corpus.Histories), len(projects), steps, flips, up, down, several, masked, hidden, read, reused, ungraded)
	if len(projects) < 3 || steps < 1000 || flips < 40 || up < 10 || down < 10 || several < 10 {
		t.Errorf("the recorded histories are under the bar")
	}
}

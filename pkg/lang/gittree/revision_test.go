package gittree

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// collide returns two commits whose ids share their first seven digits.
func collide(parent string) (a, b string) {
	seen := map[string]string{}
	for n := 100; ; n++ {
		content := commit(n, parent)
		short := commitID("commit", content).String()[:7]
		if first, ok := seen[short]; ok {
			return first, content
		}
		seen[short] = content
	}
}

func TestOpenGitTreeShortAndParentForms(t *testing.T) {
	r := newWriter(t)
	r.loose("tree", "")
	ids, side := line(r)
	first, second := collide(ids[0])
	one, two := r.loose("commit", first), r.pack(second)
	// The same object loose and packed is one id.
	r.loose("commit", commit(1, ids[0]))
	r.flush()
	r.file("HEAD", "ref: refs/heads/main\n")
	r.file("refs/heads/main", ids[3]+"\n")
	r.file("refs/heads/"+side[:8], ids[0]+"\n")
	s, err := openStore(r.dir, Limits{MaxCommits: 100, MaxObjectBytes: 1 << 20, MaxDeltaDepth: 10, MaxEntries: 10})
	if err != nil {
		t.Fatal(err)
	}
	for rev, want := range map[string]string{
		"HEAD~0": ids[3], "HEAD~1": ids[2], "main~3": ids[0], "HEAD~1~1": ids[1],
		ids[2][:7]: ids[2], ids[1][:12]: ids[1], ids[1][:39]: ids[1], ids[3][:7] + "~2": ids[1],
		ids[3] + "~1": ids[2],
		// A ref name wins over a short id, as in git.
		side[:8]: ids[0],
	} {
		got, err := openGitRevision(s, rev)
		if err != nil || got.String() != want {
			t.Errorf("%s: %s %v, want %s", rev, got, err, want)
		}
		if _, err := OpenGitTree(r.dir, rev, Limits{}); err != nil {
			t.Errorf("%s: %v", rev, err)
		}
	}
	for _, rev := range []string{one[:7], two[:7], ids[2][:6], "HEAD~4", "HEAD~", "HEAD~-1", "HEAD~x", "~1",
		"HEAD~99999999999999999999", "HEAD^", "0000000"} {
		if _, err := openGitRevision(s, rev); !errors.Is(err, ErrNotFound) {
			t.Errorf("%q: %v, want not found", rev, err)
		}
	}
	if _, err := openGitRevision(s, "HEAD~101"); !errors.Is(err, ErrLimit) {
		t.Errorf("over the commit limit: %v", err)
	}
	for name, c := range map[string]struct {
		file, content, rev string
		want               error
	}{
		"shallow":    {"shallow", ids[2] + "\n", "HEAD~2", ErrShallow},
		"grafts":     {"info/grafts", ids[3] + "\n", "HEAD~1", ErrReplaced},
		"replace":    {"refs/replace/" + ids[3], ids[0] + "\n", "HEAD~1", ErrReplaced},
		"alternates": {"objects/info/alternates", "elsewhere\n", ids[2][:7], ErrUnsupported},
	} {
		r.file(c.file, c.content)
		if _, err := openGitRevision(s, c.rev); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
		if err := os.Remove(filepath.Join(r.dir, c.file)); err != nil {
			t.Fatal(err)
		}
	}
}

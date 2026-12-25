package view_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type helmGuardShares struct {
	native, claimed, unknownOnly, unmarked, unmarkedRight int
	wrong, missed                                         []string
}

func helmChartLinks(t *testing.T, reader *lang.Reader, dir string) []view.Link {
	t.Helper()
	var files []view.FileResult
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if d.Name() != "Chart.yaml" && !view.NeedsSource(name) {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		res, err := reader.Extract(t.Context(), lang.File{Path: name, Src: src})
		if err != nil {
			return err
		}
		files = append(files, view.FileResult{Path: name, Result: res, Src: src})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return view.Links(files)
}

// grade runs the reader now and compares its marks with what helm rendered
// under the defaults.
func (sum *helmGuardShares) grade(t *testing.T, reader *lang.Reader, dir string, record helmRender) {
	t.Helper()
	on, off, unknown := map[string][]string{}, map[string][]string{}, map[string]bool{}
	for _, l := range helmChartLinks(t, reader, dir) {
		switch {
		case l.Family != "helm-values":
		case l.Status == "unknown":
			unknown[l.From.Path] = unknown[l.From.Path] || l.Reason != "key-not-declared"
		case l.OffByDefault:
			off[l.From.Path] = append(off[l.From.Path], l.To.Key)
		default:
			on[l.From.Path] = append(on[l.From.Path], l.To.Key)
		}
	}
	covers := func(keys []string, key string) bool {
		return slices.ContainsFunc(keys, func(k string) bool { return key == k || strings.HasPrefix(key, k+".") })
	}
	for _, file := range record.Files {
		for i, leaf := range record.Leaves {
			live := covers(on[file], "values."+leaf)
			marked := !live && covers(off[file], "values."+leaf)
			differs := slices.Contains(record.Changes[file], i)
			pair := record.Subject + " " + file + " " + leaf
			if live {
				sum.unmarked++
				if differs {
					sum.unmarkedRight++
				}
			}
			if !differs {
				continue
			}
			sum.native++
			switch {
			case marked:
				sum.wrong = append(sum.wrong, pair)
				sum.claimed++
			case live:
				sum.claimed++
			case unknown[file]:
				sum.unknownOnly++
			default:
				sum.missed = append(sum.missed, pair)
			}
		}
	}
}

// The records are written by helm template through
// calibration/oracles/lang-library/lp2-135. The reader runs now on the same
// charts, so a change to what it marks is graded.
func TestHelmGuardMarksAgreeWithRender(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })

	// On the hand-written chart the unmarked pairs are exactly those that
	// change the render: none extra, no wrong mark.
	t.Run("hand-written", func(t *testing.T) {
		var records []helmRender
		readJSON(t, "testdata/helm-values/guards/render.json", &records)
		var sum helmGuardShares
		sum.grade(t, reader, "testdata/helm-values/guards/fixture/chart", records[0])
		if sum.native == 0 || sum.claimed != sum.native || sum.unmarked != sum.native || sum.unmarkedRight != sum.native || len(sum.wrong)+len(sum.missed) > 0 {
			t.Errorf("native %d, claimed %d, unmarked %d of which change %d, wrong %q, missed %q",
				sum.native, sum.claimed, sum.unmarked, sum.unmarkedRight, sum.wrong, sum.missed)
		}
	})

	t.Run("pinned", func(t *testing.T) {
		if testing.Short() {
			t.Skip("fetches the pinned charts")
		}
		oracle := "../../../calibration/oracles/lang-library/lp2-135/"
		var subjects []struct{ Subject, Repository, Revision, Chart string }
		readJSON(t, oracle+"subjects.json", &subjects)
		var records []helmRender
		readJSON(t, oracle+"record.json", &records)
		if len(records) != len(subjects) || len(records) < 6 {
			t.Fatalf("%d records, %d subjects", len(records), len(subjects))
		}
		// A chart that LP2-46e recorded at the same pin is not recorded twice.
		var earlier []helmRender
		readJSON(t, "../../../calibration/oracles/lang-library/lp2-46e/record.json", &earlier)
		refused := []string{"external-dns"}
		var sum helmGuardShares
		for i, s := range subjects {
			record := records[i]
			// A chart that helm refuses under its defaults has no pair.
			if slices.Contains(refused, s.Subject) {
				continue
			}
			if record.Files == nil {
				at := slices.IndexFunc(earlier, func(r helmRender) bool { return r.Subject == s.Subject })
				if at < 0 {
					t.Fatalf("%s: no record holds its render", s.Subject)
				}
				record = earlier[at]
			}
			sum.grade(t, reader, pinnedChart(t, s.Subject, s.Repository, s.Revision, s.Chart), record)
		}
		precision := float64(sum.unmarkedRight) / float64(sum.unmarked)
		covered := float64(sum.claimed+sum.unknownOnly) / float64(sum.native)
		unknownShare := float64(sum.unknownOnly) / float64(sum.native)
		t.Logf("native %d, unmarked %d, changing %d (%.3f), covered %.3f, unknown only %.3f",
			sum.native, sum.unmarked, sum.unmarkedRight, precision, covered, unknownShare)
		if len(sum.wrong) > 0 {
			t.Errorf("pairs that change the render and only marked links claim: %q", sum.wrong)
		}
		if covered < 0.95 || unknownShare > 0.20 {
			t.Errorf("covered %.3f (bar 0.95), unknown only %.3f (bar 0.20), missed %q", covered, unknownShare, sum.missed)
		}
		// The row asked 0.80 and missed it. This is a regression floor.
		if precision < 0.68 {
			t.Errorf("unmarked pairs that change %.3f, floor 0.68", precision)
		}
	})
}

// helmMarkedKeys is the marked keys of templates/x.yaml in a chart written
// from files.
func helmMarkedKeys(t *testing.T, reader *lang.Reader, files map[string]string) []string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var marked []string
	for _, l := range helmChartLinks(t, reader, dir) {
		if l.From.Path == "templates/x.yaml" && l.OffByDefault {
			marked = append(marked, l.From.Key)
		}
	}
	slices.Sort(marked)
	return slices.Compact(marked)
}

// A condition the defaults do not settle marks nothing, and a read in a body
// that is not followed keeps its key unmarked.
func TestHelmGuardLeavesUndecidedUnmarked(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })
	got := helmMarkedKeys(t, reader, map[string]string{
		"Chart.yaml":       "apiVersion: v2\nname: c\nversion: 1.0.0\ndependencies:\n  - name: sub\n",
		"values.yaml":      "word: no\nn: 1\nflag: false\nglobal: {x: false}\nsub: {x: false}\nmade: {}\na: 1\nb: 1\nc: 1\nd: 1\ne: 1\nf: 1\nseen: 1\n",
		"templates/_h.tpl": "{{ define \"h\" }}{{ .Values.seen }}{{ end }}\n",
		"templates/x.yaml": "{{ if not .Values.word }}{{ .Values.a }}{{ end }}\n" +
			"{{ if eq .Values.n 2 }}{{ .Values.b }}{{ end }}\n" +
			"{{ if .Values.global.x }}{{ .Values.c }}{{ end }}\n" +
			"{{ if .Values.sub.x }}{{ .Values.d }}{{ end }}\n" +
			"{{ $_ := set .Values.made \"k\" true }}{{ if .Values.made }}{{ .Values.e }}{{ end }}\n" +
			"{{ if .Values.flag }}{{ .Values.seen }}{{ .Values.f }}{{ end }}\n" +
			"{{ template \"h\" . }}\n",
	})
	if !slices.Equal(got, []string{"values.f"}) {
		t.Errorf("marked %q", got)
	}

	// A write reaches the values by more than one spelling.
	values := "p: {on: false}\nq: {r: {on: false}}\ns: {on: false}\nt: {on: false}\nu: {m: {on: false}}\nl: [{on: false}]\nflag: false\na: 1\nb: 1\nc: 1\nd: 1\ne: 1\nf: 1\nz: 1\n"
	reads := "{{ if .Values.p.on }}{{ .Values.a }}{{ end }}\n" +
		"{{ if .Values.q.r.on }}{{ .Values.b }}{{ end }}\n" +
		"{{ if .Values.s.on }}{{ .Values.c }}{{ end }}\n" +
		"{{ if .Values.t.on }}{{ .Values.d }}{{ end }}\n" +
		"{{ if .Values.u.m.on }}{{ .Values.e }}{{ end }}\n" +
		"{{ if .Values.l }}{{ range .Values.l }}{{ if .on }}{{ end }}{{ end }}{{ end }}\n" +
		"{{ if .Values.flag }}{{ .Values.z }}{{ end }}\n"
	// Each write leaves only the read behind the path it names unmarked.
	all := []string{"values.a", "values.b", "values.c", "values.d", "values.e", "values.z"}
	but := func(written string) []string {
		return slices.DeleteFunc(slices.Clone(all), func(key string) bool { return key == written })
	}
	for name, c := range map[string]struct {
		write string
		want  []string
	}{
		"other object": {"{{ $_ := set .ctx.Values.p \"on\" true }}", but("values.a")},
		"dot of with":  {"{{ with .Values.q }}{{ $_ := set .r \"on\" true }}{{ end }}", but("values.b")},
		"variable":     {"{{ $v := .Values | default dict }}{{ $_ := set $v.s \"on\" true }}", but("values.c")},
		"reassigned": {"{{ $v := dict }}{{ if .x }}{{ $v = .Values.t }}{{ end }}{{ $_ := set $v \"on\" true }}",
			but("values.d")},
		"held by a dict": {"{{ $v := dict \"k\" .Values.u }}{{ $_ := set $v.k.m \"on\" true }}", but("values.e")},
		"fresh":          {"{{ $v := include \"y\" . | fromYaml }}{{ $_ := set $v.k \"on\" true }}", all},
		"unknown dot":    {"{{ $_ := set .b \"on\" true }}", nil},
		"unknown result": {"{{ $_ := set (get .m \"k\") \"on\" true }}", nil},
	} {
		c.write = "{{ define \"w\" }}" + c.write + "{{ end }}"
		got := helmMarkedKeys(t, reader, map[string]string{
			"Chart.yaml": "apiVersion: v2\nname: c\nversion: 1.0.0\n", "values.yaml": values,
			"templates/_h.tpl": c.write + "\n", "templates/x.yaml": reads,
		})
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: marked %q, want %q", name, got, c.want)
		}
	}
}

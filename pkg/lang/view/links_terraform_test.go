package view

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func terraformTree(t *testing.T, sources map[string]string) []FileResult {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })
	var files []FileResult
	for name, src := range sources {
		result, err := reader.Extract(context.Background(), lang.File{Path: name, Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, FileResult{Path: name, Result: result, Src: []byte(src)})
	}
	return files
}

func TestTerraformModuleLinks(t *testing.T) {
	call := func(source string) string { return "module \"a\" {\n  source = \"" + source + "\"\n}\n" }
	child := "variable \"x\" {}\n"
	for _, tc := range []struct {
		name    string
		sources map[string]string
		reason  string
		to      string
	}{
		{"below", map[string]string{"main.tf": call("./mod"), "mod/v.tf": child}, "", "mod"},
		{"hidden caller ignored", map[string]string{"main.tf": call("./mod"), ".old.tf": call("./other"), "mod/v.tf": child}, "", "mod"},
		{"hidden override ignored", map[string]string{"main.tf": call("./mod"), ".old_override.tf": call("./other"), "mod/v.tf": child}, "", "mod"},
		{"hidden json override ignored", map[string]string{"main.tf": call("./mod"), ".old_override.tf.json": "{}", "mod/v.tf": child}, "", "mod"},
		{"hidden file locates directory", map[string]string{"main.tf": call("./mod"), "mod/.old.tf": child}, "", "mod"},
		{"dot directory", map[string]string{".root/main.tf": call("./mod"), ".root/mod/v.tf": child}, "", ".root/mod"},
		{"leaves", map[string]string{"a/b/main.tf": call("../../mod/"), "mod/v.tf": child}, "", "mod"},
		{"self", map[string]string{"a/main.tf": call("./")}, "", "a"},
		{"missing", map[string]string{"main.tf": call("./none")}, "target-not-in-tree", ""},
		{"outside", map[string]string{"main.tf": call("../none")}, "outside-tree", ""},
		{"absolute", map[string]string{"main.tf": call("/none")}, "outside-tree", ""},
		{"json only", map[string]string{"main.tf": call("./mod"), "mod/main.tf.json": "{}"}, "unreadable", ""},
		{"registry", map[string]string{"main.tf": call("acme/net/aws")}, "remote", ""},
		{"git", map[string]string{"main.tf": call("git::https://example.test/m.git")}, "remote", ""},
		{"archive", map[string]string{"main.tf": call("https://example.test/m.zip")}, "remote", ""},
		{"interpolated", map[string]string{"main.tf": call("./${var.m}"), "mod/v.tf": child}, "needs-render", ""},
		{"syntax error", map[string]string{"main.tf": call("./mod") + "resource {{\n", "mod/v.tf": child}, "unreadable", ""},
		{"override", map[string]string{"main.tf": call("./mod"), "override.tf": call("./mod"), "mod/v.tf": child}, "ambiguous", ""},
		{"named override", map[string]string{"main.tf": call("./mod"), "x_override.tf": call("acme/net/aws"), "mod/v.tf": child}, "ambiguous", ""},
		{"json override", map[string]string{"main.tf": call("./mod"), "override.tf.json": "{}", "mod/v.tf": child}, "unreadable", ""},
		{"override alone", map[string]string{"override.tf": call("./mod"), "mod/v.tf": child}, "ambiguous", ""},
		{"tofu twin", map[string]string{"main.tf": call("./mod"), "main.tofu": "", "mod/v.tf": child}, "ambiguous", ""},
		{"override without source", map[string]string{"main.tf": call("./mod"), "override.tf": "module \"a\" {\n  x = 1\n}\n", "mod/v.tf": child}, "", "mod"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := slices.DeleteFunc(Links(terraformTree(t, tc.sources)), func(l Link) bool { return l.Edge != "module" })
			if len(got) != 1 {
				t.Fatalf("links = %+v", got)
			}
			link := got[0]
			to, status := "", "unknown"
			if link.To != nil {
				to = link.To.Path
			}
			if tc.to != "" {
				status = "linked"
			}
			if tc.name == "missing" {
				status = "missing"
			}
			if link.Family != "terraform" || link.Status != status || link.Reason != tc.reason || to != tc.to {
				t.Errorf("link = %+v to %q", link, to)
			}
		})
	}
}

func TestTerraformModuleLinksCarryTheSourceRange(t *testing.T) {
	src := "module \"a\" {\n  source = \"./mod\"\n}\n"
	got := Links(terraformTree(t, map[string]string{"main.tf": src}))
	if len(got) != 1 || len(got[0].Operands) != 1 || got[0].Operands[0].Range == nil {
		t.Fatalf("links = %+v", got)
	}
	r := got[0].Operands[0].Range
	if src[r.StartByte:r.EndByte] != "./mod" || got[0].Line != 2 {
		t.Errorf("range = %+v line %d", r, got[0].Line)
	}
}

type nativeCall struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Name   string `json:"name"`
	Source string `json:"source"`
	Target string `json:"target"`
}

// The record holds what tofu get listed for pinned public projects: names,
// paths and lines. Each tree is written again from those alone.
func TestTerraformModuleLinksAgreeWithNativeManifest(t *testing.T) {
	raw, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-46d/record.json")
	if err != nil {
		t.Fatal(err)
	}
	var subjects []struct {
		Subject string       `json:"subject"`
		Calls   []nativeCall `json:"calls"`
	}
	if err := json.Unmarshal(raw, &subjects); err != nil {
		t.Fatal(err)
	}
	total, leaving, projects := 0, 0, 0
	for _, subject := range subjects {
		calls := subject.Calls
		slices.SortFunc(calls, func(a, b nativeCall) int {
			return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line))
		})
		sources, lines, want := map[string]string{}, map[string]int{}, map[string]string{}
		for _, call := range calls {
			// The source line is the second line of the written block.
			pad := strings.Repeat("\n", call.Line-2-lines[call.File])
			sources[call.File] += pad + fmt.Sprintf("module %q {\n  source = %q\n}\n", call.Name, call.Source)
			lines[call.File] = call.Line + 1
			want[fmt.Sprintf("%s:%d", call.File, call.Line)] = call.Target
			if dir := path.Dir(call.File); dir != "." && !strings.HasPrefix(call.Target+"/", dir+"/") {
				leaving++
			}
		}
		for _, call := range calls {
			sources[path.Join(call.Target, "recorded_child.tf")] = ""
		}
		linked := 0
		for _, link := range Links(terraformTree(t, sources)) {
			if link.Status != "linked" {
				continue
			}
			at := fmt.Sprintf("%s:%d", link.From.Path, link.Line)
			if link.To.Path != want[at] {
				t.Errorf("%s %s: linked %s, native %s", subject.Subject, at, link.To.Path, want[at])
			}
			linked++
		}
		if float64(linked) < 0.95*float64(len(calls)) {
			t.Errorf("%s: linked %d of %d", subject.Subject, linked, len(calls))
		}
		total += len(calls)
		if len(calls) > 0 {
			projects++
		}
	}
	if total < 200 || leaving < 20 || projects < 3 {
		t.Errorf("record holds %d calls, %d leaving, %d projects", total, leaving, projects)
	}
}

package view

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
)

// terraformNames renders each name link as "path:line strategy status target".
func terraformNames(files []FileResult) []string {
	var out []string
	for _, l := range Links(files) {
		if l.Family != "terraform" || l.Edge != "references" {
			continue
		}
		end := l.Reason
		switch {
		case l.To != nil:
			end = l.To.Path + " " + l.To.Key
		case l.Target != nil:
			end = l.Target.Path + " " + l.Target.Key
		}
		out = append(out, fmt.Sprintf("%s:%d %s %s %s", l.From.Path, l.Line, l.Strategy, l.Status, end))
	}
	return out
}

func TestTerraformNameLinks(t *testing.T) {
	child := "output \"o\" { value = 1 }\n"
	call := "module \"m\" { source = \"./c\" }\n"
	for _, tc := range []struct {
		name, main string
		more       map[string]string
		want       []string
	}{
		{name: "each prefix", main: `variable "v" {}
locals { a = var.v }
data "d_t" "n" {}
resource "r_t" "n" {}
module "m" { source = "./c" }
output "x" { value = [local.a, data.d_t.n.id, r_t.n.id, module.m.o] }
`, want: []string{
			"main.tf:2 module-name linked main.tf main.var.v",
			"main.tf:6 module-name linked main.tf main.data.d_t.n",
			"main.tf:6 module-name linked main.tf main.local.a",
			"main.tf:6 module-name linked main.tf main.module.m",
			"main.tf:6 module-output linked c/o.tf o.output.o",
			"main.tf:6 module-name linked main.tf main.r_t.n",
		}},
		{name: "renamed variable", main: "variable \"w\" {}\noutput \"x\" { value = var.v }\n",
			want: []string{"main.tf:2 module-name missing . var.v"}},
		{name: "other file", main: "output \"x\" { value = var.v }\n", more: map[string]string{"v.tf": "variable \"v\" {}\n"},
			want: []string{"main.tf:1 module-name linked v.tf v.var.v"}},
		{name: "renamed output", main: call + "output \"x\" { value = module.m.gone }\n", want: []string{
			"main.tf:2 module-name linked main.tf main.module.m", "main.tf:2 module-output missing c output.gone"}},
		{name: "instances", main: `module "m" {
  source = "./c"
  count  = 2
}
output "a" { value = module.m[0].o }
output "b" { value = module.m[*].gone }
output "c" { value = module.m[count.index].o }
`, want: []string{
			"main.tf:5 module-name linked main.tf main.module.m", "main.tf:5 module-output linked c/o.tf o.output.o",
			"main.tf:6 module-name linked main.tf main.module.m", "main.tf:6 module-output missing c output.gone",
			"main.tf:7 module-name linked main.tf main.module.m", "main.tf:7 module-output linked c/o.tf o.output.o",
		}},
		{name: "tried output", main: call + "output \"x\" { value = try(module.m.gone, 1) }\n", want: []string{
			"main.tf:2 module-name linked main.tf main.module.m", "main.tf:2 module-output unknown fallback"}},
		{name: "remote child", main: "module \"m\" { source = \"a/b/c\" }\noutput \"x\" { value = module.m.o }\n", want: []string{
			"main.tf:2 module-name linked main.tf main.module.m", "main.tf:2 module-output unknown remote"}},
		{name: "bound names", main: `resource "r_t" "n" {
  for_each = {}
  a        = [each.key, self.id, path.module, terraform.workspace, tofu.workspace]
  b        = [for k, x in {} : x.id if k.z]
  c        = <<-EOT
    %{for y in []}${y.z}%{endfor}
  EOT
  dynamic "tag" {
    for_each = {}
    content { k = tag.value }
  }
  dynamic "other" {
    for_each = {}
    iterator = it
    content { k = it.value }
  }
  lifecycle { ignore_changes = [tags.Name] }
}
`},
		{name: "heredoc", main: "locals {\n  a = <<-EOT\n    ${var.gone}\n  EOT\n}\n",
			want: []string{"main.tf:3 module-name missing . var.gone"}},
		{name: "provider alias", main: `terraform {
  required_providers { p = { configuration_aliases = [p.east] } }
}
resource "r_t" "n" { provider = p.west }
module "m" {
  source    = "./c"
  providers = { p = p.east }
}
`},
		{name: "hidden declarations", main: `ephemeral "e_t" "n" {}
check "c" {
  data "d_t" "n" {}
  assert { condition = data.d_t.n.id != ephemeral.e_t.n.id }
}
`, want: []string{"main.tf:4 module-name linked main.tf data.d_t.n", "main.tf:4 module-name linked main.tf ephemeral.e_t.n"}},
		{name: "resource escape", main: `resource "r_t" "n" {}
output "x" { value = [resource.r_t.n.id, resource.r_t.gone.id] }
`, want: []string{"main.tf:2 module-name linked main.tf main.r_t.n", "main.tf:2 module-name missing . r_t.gone"}},
		{name: "actions", main: `action "a_t" "n" {}
resource "r_t" "n" {
  lifecycle {
    action_trigger {
      events  = [after_create]
      actions = [action.a_t.n, action.a_t.gone]
    }
  }
}
`, want: []string{"main.tf:6 module-name linked main.tf action.a_t.n", "main.tf:6 module-name missing . action.a_t.gone"}},
		{name: "state addresses", main: "moved {\n  from = r_t.a\n  to = r_t.b\n}\nimport {\n  to = r_t.c\n  id = \"x\"\n}\n"},
		{name: "unread file", main: "output \"x\" { value = var.v }\n", more: map[string]string{"bad.tf": "resource {{\n"},
			want: []string{"main.tf:1 module-name unknown unreadable"}},
		{name: "json file", main: "output \"x\" { value = var.v }\n", more: map[string]string{"j.tf.json": "{}"},
			want: []string{"main.tf:1 module-name unknown unreadable"}},
		{name: "override", main: "output \"x\" { value = var.v }\n", more: map[string]string{"override.tf": ""},
			want: []string{"main.tf:1 module-name unknown ambiguous"}},
		{name: "hidden config excluded", main: "output \"x\" { value = var.old }\noutput \"y\" { value = var.ok }\n",
			more: map[string]string{".old.tf": "variable \"old\" {}\noutput \"z\" { value = var.ok }\n", "vars.tf": "variable \"ok\" {}\n"},
			want: []string{"main.tf:1 module-name missing . var.old", "main.tf:2 module-name linked vars.tf vars.var.ok"}},
		{name: "hidden alternatives do not open a module", main: "output \"x\" { value = var.v }\n",
			more: map[string]string{".x_override.tf": "", ".old.tf.json": "{}", ".other.tofu": "", ".alt.tofu.json": "{}"},
			want: []string{"main.tf:1 module-name missing . var.v"}},
		{name: "hidden child output ignored", main: "module \"m\" { source = \"./child\" }\noutput \"x\" { value = module.m.o }\n",
			more: map[string]string{"child/.old.tf": child},
			want: []string{"main.tf:2 module-name linked main.tf main.module.m", "main.tf:2 module-output missing child output.o"}},
		{name: "visible output in dot directory", main: "module \"m\" { source = \"./.child\" }\noutput \"x\" { value = module.m.o }\n",
			more: map[string]string{".child/outputs.tf": child},
			want: []string{"main.tf:2 module-name linked main.tf main.module.m", "main.tf:2 module-output linked .child/outputs.tf outputs.output.o"}},
		{name: "tofu twin", main: "output \"x\" { value = var.v }\n", more: map[string]string{"main.tofu": ""},
			want: []string{"main.tf:1 module-name unknown ambiguous"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sources := map[string]string{"main.tf": tc.main}
			if strings.Contains(tc.main, `"./c"`) {
				sources["c/o.tf"] = child
			}
			for name, src := range tc.more {
				sources[name] = src
			}
			got := terraformNames(terraformTree(t, sources))
			slices.Sort(got)
			slices.Sort(tc.want)
			if !slices.Equal(got, tc.want) {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

// The record holds, for pinned public modules, each declaration that was
// renamed and the lines where tofu validate then refused its name. The sources
// are written again from those addresses and lines: with every declaration each
// reference must link, and without them each must read missing.
func TestTerraformNameLinksAgreeWithValidate(t *testing.T) {
	raw, err := os.ReadFile("testdata/terraform-names-native.json")
	if err != nil {
		t.Fatal(err)
	}
	var subjects []struct {
		Repo    string `json:"repo"`
		Commit  string `json:"commit"`
		Renames []struct {
			Address string   `json:"address"`
			File    string   `json:"file"`
			Sites   [][2]any `json:"sites"`
		} `json:"renames"`
	}
	if err := json.Unmarshal(raw, &subjects); err != nil {
		t.Fatal(err)
	}
	native, renames := 0, 0
	for _, subject := range subjects {
		declared, refs := map[string]string{}, map[string]map[int][]string{}
		want := map[string]bool{}
		for _, r := range subject.Renames {
			renames++
			decls := path.Join(path.Dir(r.File), "zz_decls.tf")
			names := strings.Split(r.Address, ".")
			switch {
			case names[0] == "var":
				declared[decls] += fmt.Sprintf("variable %q {}\n", names[1])
			case names[0] == "local":
				declared[decls] += fmt.Sprintf("locals {\n  %s = 1\n}\n", names[1])
			case names[0] == "module":
				declared[decls] += fmt.Sprintf("module %q {}\n", names[1])
			case names[0] == "data":
				declared[decls] += fmt.Sprintf("data %q %q {}\n", names[1], names[2])
			default:
				declared[decls] += fmt.Sprintf("resource %q %q {}\n", names[0], names[1])
			}
			for _, site := range r.Sites {
				file, line := site[0].(string), int(site[1].(float64))
				if refs[file] == nil {
					refs[file] = map[int][]string{}
				}
				refs[file][line] = append(refs[file][line], r.Address)
				want[fmt.Sprintf("%s:%d %s", file, line, r.Address)] = true
			}
		}
		sources := map[string]string{}
		for file, lines := range refs {
			var src strings.Builder
			last := 0
			for _, line := range slices.Sorted(maps.Keys(lines)) {
				src.WriteString(strings.Repeat("\n", line-last-1))
				fmt.Fprintf(&src, "output \"r%d\" { value = [%s] }\n", line, strings.Join(lines[line], ", "))
				last = line
			}
			sources[file] = src.String()
		}
		at := func(links []Link, status string) map[string]bool {
			got := map[string]bool{}
			for _, l := range links {
				if l.Status != status || l.Strategy != "module-name" {
					continue
				}
				var key string
				if l.To != nil {
					key = l.To.Key[strings.Index(l.To.Key, ".")+1:]
				} else {
					key = l.Target.Key
				}
				got[fmt.Sprintf("%s:%d %s", l.From.Path, l.Line, key)] = true
			}
			return got
		}
		missing := at(Links(terraformTree(t, sources)), "missing")
		maps.Copy(sources, declared)
		linked := at(Links(terraformTree(t, sources)), "linked")
		for site := range want {
			native++
			if !linked[site] || !missing[site] {
				t.Errorf("%s %s: linked %v, missing when renamed %v", subject.Repo, site, linked[site], missing[site])
			}
		}
	}
	if len(subjects) < 3 || native < 300 || renames < 200 {
		t.Errorf("record holds %d subjects, %d references, %d renames", len(subjects), native, renames)
	}
}

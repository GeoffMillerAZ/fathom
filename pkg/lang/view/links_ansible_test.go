package view

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func ansibleFile(name, src string) FileResult {
	f := srcFile(name, src)
	f.Result.Dialect = "ansible"
	return f
}

func TestAnsibleLinksFollowImportsAndRoles(t *testing.T) {
	files := []FileResult{
		ansibleFile("play/site.yml", `- import_playbook: other.yml
- ansible.builtin.import_playbook: gone.yml
- import_playbook: ns.coll.book
- hosts: all
  vars_files:
    - vars/a.yml
    - b.yml
    - [no.yml, c.yml]
    - "{{ x }}.yml"
  roles:
    - web
    - role: ns.coll.role
    - {role: shared, when: x}
    - absent
  tasks:
    - include_tasks: more.yml
    - ansible.builtin.import_tasks:
        file: nofile.yml
    - include_tasks: "{{ y }}.yml"
    - include_tasks: more.yml
      with_items: [1]
    - include_vars: file=b.yml name=n
    - include_vars:
        dir: vars
    - block:
        - include_role:
            name: web
            tasks_from: extra
    - import_role: {name: web, tasks_from: nothere}
  handlers:
    - import_tasks: ../../out.yml
`),
		ansibleFile("play/other.yml", "- hosts: all\n"),
		srcFile("play/more.yml", "- include_tasks: deep.yml\n"),
		srcFile("play/deep.yml", "[]\n"),
		srcFile("play/vars/a.yml", "a: 1\n"),
		srcFile("play/b.yml", "b: 1\n"),
		srcFile("play/c.yml", "c: 1\n"),
		ansibleFile("play/roles/web/tasks/main.yml", "- include_tasks: sub.yml\n- include_vars: r.yml\n- include_tasks: lost.yml\n"),
		ansibleFile("play/roles/web/tasks/sub.yml", "- import_tasks: extra.yml\n"),
		ansibleFile("play/roles/web/tasks/extra.yml", "[]\n"),
		ansibleFile("play/roles/web/vars/r.yml", "a: 1\n"),
		ansibleFile("play/roles/web/meta/main.yml", "dependencies:\n  - role: common\n"),
		ansibleFile("play/roles/common/defaults/main.yml", "a: 1\n"),
		ansibleFile("roles/shared/tasks/main.yaml", "[]\n"),
		ansibleFile("roles/other/tasks/lost.yml", "[]\n"),
	}
	got := map[string][]string{}
	for _, l := range Links(files) {
		to := l.Reason
		if l.To != nil {
			to = l.To.Path
		} else if l.Target != nil {
			to = "missing " + l.Target.Path
		}
		got[l.From.Path] = append(got[l.From.Path], fmt.Sprintf("%d %s %s", l.Line, l.Edge, to))
	}
	want := map[string][]string{
		"play/more.yml":                {"1 include_tasks play/deep.yml"},
		"play/roles/web/meta/main.yml": {"2 dependencies play/roles/common/defaults/main.yml"},
		"play/roles/web/tasks/main.yml": {
			"1 include_tasks play/roles/web/tasks/sub.yml",
			"2 include_vars play/roles/web/vars/r.yml",
			"3 include_tasks missing play/roles/web/tasks/lost.yml",
		},
		"play/roles/web/tasks/sub.yml": {"1 import_tasks play/roles/web/tasks/extra.yml"},
		"play/site.yml": {
			"1 import_playbook play/other.yml",
			"2 import_playbook missing play/gone.yml",
			"3 import_playbook collection",
			"6 vars_files play/vars/a.yml",
			"7 vars_files play/b.yml",
			"8 vars_files play/c.yml",
			"9 vars_files needs-render",
			"11 roles play/roles/web/meta/main.yml",
			"11 roles play/roles/web/tasks/main.yml",
			"12 roles collection",
			"13 roles roles/shared/tasks/main.yaml",
			"14 roles target-not-in-tree",
			"16 include_tasks play/more.yml",
			"18 import_tasks missing play/nofile.yml",
			"19 include_tasks needs-render",
			"20 include_tasks needs-render",
			"22 include_vars play/b.yml",
			"24 include_vars directory",
			"27 include_role play/roles/web/meta/main.yml",
			"27 include_role play/roles/web/tasks/extra.yml",
			"29 import_role missing play/roles/web/tasks/nothere.yml",
			"29 import_role play/roles/web/meta/main.yml",
			"31 import_tasks outside-tree",
		},
	}
	for from := range got {
		slices.Sort(got[from])
	}
	for from := range want {
		slices.Sort(want[from])
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("got %q\nwant %q", got, want)
	}
	reversed := slices.Clone(files)
	slices.Reverse(reversed)
	if !reflect.DeepEqual(Links(files), Links(reversed)) {
		t.Error("the order of files changes the links")
	}
}

func TestAnsibleLinksNestedRoleName(t *testing.T) {
	linkSet(t, []FileResult{
		ansibleFile("site.yml", "- hosts: all\n  roles:\n    - net/node\n"),
		ansibleFile("roles/net/node/tasks/main.yml", "[]\n"),
		ansibleFile("roles/net/cni/meta/main.yml", "dependencies:\n  - role: net/node\n"),
	}, map[string][]string{
		"site.yml":                    {"3 roles roles/net/node/tasks/main.yml role-name"},
		"roles/net/cni/meta/main.yml": {"2 dependencies roles/net/node/tasks/main.yml role-name"},
	})
}

func TestAnsibleLinksRoleFoldersAndUnclaimedFiles(t *testing.T) {
	meta := srcFile("roles/a/b/meta/main.yml", "dependencies:\n  - c\n")
	meta.Result.Skipped = lang.SkipUnclassified
	linkSet(t, []FileResult{
		ansibleFile("site.yml", "- hosts: all\n  roles: [a/b]\n"),
		meta,
		srcFile("roles/a/b/defaults/main/x.yml", "a: 1\n"),
		ansibleFile("roles/c/tasks/main.yml", "[]\n"),
	}, map[string][]string{
		"site.yml": {
			"2 roles roles/a/b/defaults/main/x.yml role-name",
			"2 roles roles/a/b/meta/main.yml role-name",
		},
		"roles/a/b/meta/main.yml": {"2 dependencies roles/c/tasks/main.yml role-name"},
	})
}

func TestAnsibleLinksMissingBesideATaskFile(t *testing.T) {
	linkSet(t, []FileResult{
		ansibleFile("roles/a/tasks/main.yml", "- import_tasks: facts.yml\n- import_tasks: shared.yml\n"),
		ansibleFile("playbooks/facts.yml", "- hosts: all\n"),
		ansibleFile("playbooks/shared.yml", "- debug: {}\n"),
	}, map[string][]string{"roles/a/tasks/main.yml": {
		"1 import_tasks target-not-in-tree repo-path",
		"2 import_tasks search-path repo-path",
	}})
}

func TestAnsibleLinksUnreadFile(t *testing.T) {
	links := Links([]FileResult{ansibleFile("site.yml", "- hosts: [\n")})
	if len(links) != 1 || links[0].Status != "unknown" || links[0].Reason != "unreadable" {
		t.Errorf("got %+v", links)
	}
}

func TestAnsibleLinksSelfReferencingAnchor(t *testing.T) {
	linkSet(t, []FileResult{
		ansibleFile("site.yml", "- &a {block: [*a], rescue: [*a], always: [*a]}\n- hosts: all\n  tasks: &t\n    - block: *t\n    - include_tasks: more.yml\n"),
		ansibleFile("more.yml", "[]\n"),
	}, map[string][]string{"site.yml": {"5 include_tasks more.yml repo-path"}})
}

// Ansible reads a named file whatever its name.
func TestAnsibleLinksReadNamedFilesWhateverTheirName(t *testing.T) {
	linkSet(t, []FileResult{
		ansibleFile("site.yml", "- import_playbook: all.yml.sample\n- hosts: all\n  tasks:\n    - include_tasks: inc\n"),
		srcFile("all.yml.sample", "- import_playbook: web.yml.sample\n"),
		srcFile("web.yml.sample", "- hosts: all\n  tasks:\n    - import_tasks: t.sample\n"),
		srcFile("t.sample", "- include_tasks: inc\n"),
		srcFile("inc", "[]\n"),
		srcFile("lone.yml.sample", "- import_playbook: web.yml.sample\n"),
	}, map[string][]string{
		"site.yml":       {"1 import_playbook all.yml.sample repo-path", "4 include_tasks inc repo-path"},
		"all.yml.sample": {"1 import_playbook web.yml.sample repo-path"},
		"web.yml.sample": {"3 import_tasks t.sample repo-path"},
		"t.sample":       {"1 include_tasks inc repo-path"},
	})
}

// A name that fits more than one dialect says nothing about a named file.
func TestAnsibleLinksNamedFileOfAnAmbiguousName(t *testing.T) {
	vars := srcFile("config.cfg", "a: 1\n")
	vars.Result.Skipped = lang.SkipAmbiguous
	linkSet(t, []FileResult{
		ansibleFile("site.yml", "- hosts: all\n  vars_files:\n    - config.cfg\n"),
		vars,
	}, map[string][]string{"site.yml": {"3 vars_files config.cfg repo-path"}})
}

# LP2-201: what an Ansible playbook loads

Read on 2026-12-25. `fathom-lang links -family ansible` was compared with the
loader that `ansible-playbook --list-tasks` runs. No play was run.

## Subjects

| Project | Commit |
|---|---|
| ceph/ceph-ansible | c1d682b08d6b8b8b4f70f72b167e5b5d475ce139 |
| kubernetes-sigs/kubespray | 0483b8a10c56d6b09c08c03a76d43246f28d1b0d |
| openshift/openshift-ansible | 440ea65eb643090218c8b92556bd5afec83735bd |

The playbooks are every `.yml` and `.yaml` file outside `roles/` and `tests/`
with a play or a playbook import. ansible-core 2.17.14 read all three.
kubespray was read again with ansible-core 2.18, because 2.17 failed on 5 of its
32 playbooks. The scripts are `calibration/oracles/lang-library/lp2-201/`.

## Result

A pair is one source file and one loaded file, playbook or role folder. The
pairs are those of `import_playbook`, `import_tasks`, `import_role`, `roles` and
role dependencies.

| Project | Playbooks (failed) | Links | Native pairs | Confirmed | Invented | Missed | Not loaded by any playbook |
|---|---|---|---|---|---|---|---|
| ceph-ansible | 50 (2) | 1114 | 187 | 145 | 0 | 42 | 10 |
| kubespray | 32 (0) | 995 | 229 | 229 | 0 | 0 | 79 |
| openshift-ansible | 5 (0) | 31 | 8 | 8 | 0 | 0 | 3 |

The row asks that the task list confirm every static import and role. That mark
is missed: 42 of 424 native pairs are not reported. All 42 are in ceph-ansible.
382 are confirmed and none is invented. The last column is fathom's pairs whose
source no successful playbook loaded. They are not confirmed.

Of the 42 missed pairs, 39 are from or to `.sample` playbooks, which are not read
as YAML. Two have a templated name, which reads `needs-render`. One names a file
that the tree does not hold, which ansible also failed to find.

## Native pairs

| Measure | Resolved | Sites | Unknown | Ungraded | Disagreed |
|---|---|---|---|---|---|
| Native pairs | 382 | 424 | 2 | 1 | 39 |

A site here is one native pair. Unknown is a templated name, ungraded is the
absent file and disagreed is a pair of a `.sample` playbook.

Apart from the pairs, the three projects emit 2140 link rows: 2103 linked, 33
unknown and 4 missing.

## Seeded missing files

`seed.py` deletes every k-th file that a written path links, at most 20 a
project, in a copy of the tree.

| Project | Files deleted | Sites that loaded them | Reported missing |
|---|---|---|---|
| ceph-ansible | 20 | 22 | 22 |
| kubespray | 20 | 34 | 34 |
| openshift-ansible | 7 | 5 | 5 |

## Limits

- The task list does not load `include_tasks`, `include_role`, `include_vars` or
  `vars_files`. Those links are proven by fixtures only.
- A role use links the `main` file of each of its folders, so links outnumber
  pairs.
- `roles_path` in `ansible.cfg` is not read. A role found only there is unknown.
- `template` and `copy` sources are not links.

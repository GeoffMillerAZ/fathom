LP2-201 verdict: PASS

# LP2-201: what an Ansible playbook loads

Read on 2026-12-25. `fathom-lang links -family ansible` was compared with the
loader that `ansible-playbook --list-tasks` runs. No play was run. This is the
second and last reading. The first result is kept below.

The mark: every pair the native loader resolves inside the tree is reported,
except one with a templated name, which reads `unknown`, and no link is
invented.

## Subjects

| Project | Commit | ansible-core |
|---|---|---|
| ceph/ceph-ansible | c1d682b08d6b8b8b4f70f72b167e5b5d475ce139 | 2.17.14 |
| kubernetes-sigs/kubespray | 0483b8a10c56d6b09c08c03a76d43246f28d1b0d | 2.18.20 |
| openshift/openshift-ansible | 440ea65eb643090218c8b92556bd5afec83735bd | 2.17.14 |
| trailofbits/algo | eac969fe6e17ff2a1095fb826f6ddeedd5665534 | 2.17.14 |

algo is the project not read before. It was pinned before the run. The `ansible`
package gave the collections. `openstack.config_template` came from its source
repository at 259ef01d69c1830caf3fd5ff3adfae69f0138ae4.

`trace.py` was corrected for this reading. A variable file that loaded between
an `import_tasks` and its task file was counted as the imported file. The
playbooks are chosen as in the first reading.

## Result

A pair is one source file and one loaded file, playbook or role folder, for
`import_playbook`, `import_tasks`, `import_role`, `roles` and role
dependencies.

| Project | Playbooks (failed) | Links | Native pairs | Confirmed | Invented | Missed | Not loaded by any playbook |
|---|---|---|---|---|---|---|---|
| ceph-ansible | 50 (2) | 1441 | 187 | 184 | 0 | 3 | 10 |
| kubespray | 32 (0) | 995 | 229 | 229 | 0 | 0 | 79 |
| openshift-ansible | 5 (0) | 31 | 8 | 8 | 0 | 0 | 3 |
| algo | 7 (0) | 126 | 32 | 32 | 0 | 0 | 20 |

453 of 456 native pairs are confirmed and none is invented. All three missed
pairs are in ceph-ansible. Two have a templated name, which reads
`needs-render`. One names a file that the tree does not hold, which ansible also
failed to find. The last column is fathom's pairs whose source no successful
playbook loaded. They are not confirmed.

## Native pairs

| Measure | Resolved | Sites | Unknown | Ungraded | Disagreed |
|---|---|---|---|---|---|
| Native pairs | 453 | 456 | 2 | 1 | 0 |

The four projects emit 2593 link rows: 2541 linked, 48 unknown and 4 missing.
Two runs of each project gave the same bytes.

## Seeded missing files

`seed.py` deletes every k-th file that a written path links, at most 20 a
project, in a copy of the tree.

| Project | Files deleted | Sites that loaded them | Read missing | Read unknown | Not read |
|---|---|---|---|---|---|
| ceph-ansible | 20 | 21 | 19 | 2 | 0 |
| kubespray | 20 | 34 | 34 | 0 | 0 |
| openshift-ansible | 7 | 5 | 5 | 0 | 0 |
| algo | 20 | 22 | 21 | 0 | 1 |

The two `unknown` sites name `dashboard.yml`. The `.gitignore` of ceph-ansible
matches it, and a missing path that an ignore rule matches reads `unknown` in
every link family. They are reported, with reason `target-not-in-tree`, but not
as `missing`. The algo site that was not read is in a file whose importers were
deleted with it. A file that nobody imports is not read for its name.

## Limits

- The task list does not load `include_tasks`, `include_role` or `include_vars`.
  Those links are proven by fixtures only. `vars_files` pairs are not graded.
- A role use links the `main` file of each of its folders, so links outnumber
  pairs.
- `roles_path` in `ansible.cfg` is not read. A role found only there is unknown.
- `template` and `copy` sources are not links.

## First result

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

### First native pairs

| Measure | Resolved | Sites | Unknown | Ungraded | Disagreed |
|---|---|---|---|---|---|
| First native pairs | 382 | 424 | 2 | 1 | 39 |

A site here is one native pair. Unknown is a templated name, ungraded is the
absent file and disagreed is a pair of a `.sample` playbook.

Apart from the pairs, the three projects emit 2140 link rows: 2103 linked, 33
unknown and 4 missing.

### First seeded missing files

`seed.py` deletes every k-th file that a written path links, at most 20 a
project, in a copy of the tree.

| Project | Files deleted | Sites that loaded them | Reported missing |
|---|---|---|---|
| ceph-ansible | 20 | 22 | 22 |
| kubespray | 20 | 34 | 34 |
| openshift-ansible | 7 | 5 | 5 |

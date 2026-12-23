# LP2-63b: walk a commit range in `bisect`

Date: 2026-12-23.

## Method

`calibration/oracles/lang-library/lp2-63b/record.py` clones three public projects at a tag, commits only. Each project has one range over its whole first-parent chain and seven ranges of a fifth of the chain at even starts. New commits are named by an annotated tag and old commits by a packed ref. The express clone is unpacked into loose objects. The other two stay packed. The script compares `gittree.ListFirstParents` with `git rev-list --first-parent` on the real clones. It then writes the commit graph and the answers as positions, with no id and no text. `TestFirstParentsAgreeWithRevList` rebuilds each graph offline with commits of its own, half loose and half packed, under multi-line signature headers.

## Result

| Project | Tag | Commit | Chain | Merges on it | Ranges equal | Commits listed | Off chain refused | Shallow clone, depth 100 |
|---|---|---|---|---|---|---|---|---|
| cli/cli | v2.60.0 | 44ee17760709 | 2,249 | 1,592 | 8 of 8 | 5,391 | 3 of 3 | refused |
| prometheus/prometheus | v2.55.0 | 91d80252c3e5 | 6,128 | 2,791 | 8 of 8 | 14,702 | 3 of 3 | refused |
| expressjs/express | 4.21.1 | 8e229f92752a | 4,450 | 369 | 8 of 8 | 10,679 | 3 of 3 | refused |

The chains hold 12,827 commits and 4,752 merges, against a bar of 5,000 and 500. 24 ranges are graded against a bar of 20.

On a full clone of express, `bisect -git` over the last 100 commits of the tag listed the 100 commits `rev-list` gives plus the old one, exited 0 and wrote byte-equal output twice. It found no flip there.

On the 22 LP2-63a histories, rebuilt as commits, the sites, flips, unknown spans and gap rows equal the ones read from directories (`TestBisectGitHistoriesEqualDirectories`).

## Choices the row did not state

- OLD is step 0 and is not part of the range. It is the known answer a flip at the first commit is compared with.
- A site row of `-git` is `commit-site`, so its flips can require the two commit ids.
- One range holds at most 100,000 commits.
- `info/grafts`, replace refs and a reftable are refused.

## Not proven

- Alternates are not read. A commit held only there is `not-found`.
- A submodule in a commit tree is not read. It is a `gap` row with reason `unreadable`, and its sites are unknown at that step (`TestBisectGitSubmoduleIsAGap`).
- A symlinked workflow file in a commit tree is not followed, so it can differ from a checked-out directory.
- Each commit reads its whole tree again. The time of a long range on a large tree is not measured.
- A SHA-256 repository is not tried.

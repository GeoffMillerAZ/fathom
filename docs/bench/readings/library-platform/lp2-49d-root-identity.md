LP2-49d verdict: PASS

# LP2-49d: joining roots on ecosystem and package name

Go and npm met the bar. LP2-49b left Cargo outside the admitted ecosystems.
A readable Cargo provider gives `ecosystem-unmeasured` and no link. Go is judged on five subjects pinned after the
last oracle change. The sample of matcher pairs there is small: 11 of 11 native.

An earlier set of unseen subjects missed the bar at 112 of 113. See "Earlier
grades".

## Method

`calibration/oracles/lang-library/lp2-49d` splits each repository of its
`subjects.json`, at the pinned revision, into one root per workspace member. A
pair is an importing member directory and a target package. Its README gives the
commands. `record.json` holds every pair of both sides. Go 1.27.4 and npm
11.19.0 were used. `google-cloud-go` is limited to 20 listed modules.

## Result

The bar is precision 1.000 and at least 20 native pairs from at least three
repositories. Go counts only subjects pinned after both oracle rules and graded
by no reading before. All five pinned were kept.

| Subject | Ecosystem | Roots | Matcher pairs | Agreed | Native pairs |
|---|---|---|---|---|---|
| sys | go | 11 | 2 | 2 | 2 |
| go-genproto | go | 9 | 5 | 5 | 7 |
| go-control-plane | go | 7 | 1 | 1 | 8 |
| consul | go | 15 | 0 | 0 | 24 |
| go-sdk-contrib | go | 22 | 3 | 3 | 3 |
| cli | npm | 17 | 27 | 27 | 27 |
| opentelemetry-js | npm | 50 | 51 | 51 | 224 |
| socket.io | npm | 13 | 5 | 5 | 13 |

| Ecosystem | Precision | Recall | Bar |
|---|---|---|---|
| go | 11/11 (1.000) | 11/44 (0.250) | met |
| npm | 83/83 (1.000) | 83/264 (0.314) | met |

The five new subjects ran one at a time. Two more runs of each matched the
record. The npm rows were not run again.

The oracle used to leave its `go.work` in the checkout. A second run then copied
it into a root, and `consul` counted 2848 `identity-unread` in place of 6754.
The pairs did not change. The run now restores the checkout.

### Go subjects graded before

These rows do not count. They were run again with the current oracle.

| Subject | Roots | Matcher pairs | Agreed | Native pairs |
|---|---|---|---|---|
| etcd | 14 | 0 | 0 | 34 |
| google-cloud-go | 20 | 44 | 44 | 45 |
| grpc-go | 11 | 1 | 1 | 16 |
| opentelemetry-go | 31 | 0 | 0 | 115 |
| azure-sdk-for-go | 35 | 98 | 98 | 99 |
| contrib | 27 | 1 | 1 | 1 |
| go-autorest | 11 | 13 | 13 | 15 |
| storage | 38 | 0 | 0 | 7 |

`azure-sdk-for-go` lists every module below `sdk/` outside
`sdk/resourcemanager`.

## Earlier grades

- First set (`etcd`, `google-cloud-go`, `grpc-go`, `opentelemetry-go`): 45 of 46.
  It reached 45 of 45 only with the build tag rule, added after the grade.
- Second set (`azure-sdk-for-go`, `contrib`, `go-autorest`, `storage`), pinned
  after that rule: 112 of 113, a miss. The matcher joined `sdk/azidentity` to
  `sdk/storage/azblob`. The only import is in a module under
  `sdk/azidentity/testdata`, which the split had copied into the `azidentity`
  root and `go list` does not read. The split now drops every nested module.
  Because that rule came after the grade, this set counts no longer.

A real repository root does hold its nested modules. The matcher still reports
their imports for that root. The split rule only keeps the comparison to what
the native tool can answer.

## Why recall is low

- Go: `etcd`, `grpc-go` and `opentelemetry-go` wire their modules with
  `replace` directives. The dependency reader gives no external edge for a
  replaced module, so there is nothing to match. These are subjects graded
  before. The missed pairs of the new subjects were not examined.
- npm: a native pair is a declared dependency, and a matcher pair needs an
  import in source that the reader calls external. The reading does not split
  the missed pairs between these causes.

## Changes after the first grade of the first set

- A nested `package.json` now names a package only as a workspace member of the
  root's top manifest. In `cli`, a test fixture named `tap` had taken 16 pairs.
  This is a change to the matcher.
- The npm split now drops non-member directories with a `package.json`. npm does
  not read them, so it could not answer for their imports.
- A matcher pair written only in files that Go builds on none of darwin, linux
  and windows counts toward nothing, as in LP2-49b. It removed one pair, in
  `longrunning`, from a file built only under the `modhack` tag. With that pair
  counted, Go precision is 45/46 and Go misses the bar. The record keeps it
  under `unread`.
- Three oracle faults were fixed: an unresolved checkout path, nested modules
  left in a limited split, and a repository root sharing a member's name.

## Limits

The reading compares names, not versions. An arc says `version_match: unknown`.
The offline test replays a hand-written split through the matcher and checks the
record. It does not rerun the pinned repositories.

## Workspace membership controls

The original split removes nested manifests from each member. A separate
control keeps them together in the provider tree. Eight possible packages
include a hidden directory, the parent itself and a directory outside the
workspace. A second tree imports all eight by their declared names.

`TestWorkspaceMembershipAcrossRoots` records the member sets from
`npm pkg get name --workspaces --json` (npm 11.19.1) and
`pnpm -r list --depth=-1 --json` (pnpm 12.30.1) on local fixtures.
Both ran offline without installation or scripts. Each tool saw five cases
covering a middle or trailing `**`, exclusions in both orders and a later
explicit inclusion. The pnpm fixtures also declare a conflicting npm workspace.

| Projection | Before | After |
| --- | ---: | ---: |
| Cross-root member decisions | 41/80 | 80/80 |
| Exact workspace unit sets | 9/10 | 10/10 |

The comparisons require a member's name, directory and target root, or
`identity-not-member` without a target. Malformed root declarations and
unsupported exclusions give `identity-unread` for affected names. An unmatched
Cargo import with an unread manifest also carries that reason. A readable
Cargo provider still gives `ecosystem-unmeasured`. These controls leave
the pinned repository precision and recall figures above unchanged.

The five Go subjects from `a6afe3efd` supersede the tuning concern about
44 of 45 matches coming from one repository. The record replay still finds
11/11 across four contributing repositories and 11/44 recall. It makes no
claim about live package listings.

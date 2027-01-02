# Go module and package membership on independent public sources

LX-41 public Go holdout verdict: PASS for K1 and K2

## Selection and gate

Before opening the Go comparison, the cohort and rollup sources were
frozen in th-2bf4c2de. The sources are all module content pins in
`5f5738eec:go.sum` under `cuelang.org/`, `github.com/google/`,
`github.com/hashicorp/`, `golang.org/x/` and `google.golang.org/`.
Exclude `golang.org/x/tools`, already in the
[earlier Go reading](lx-41-go-unit-membership.md). That leaves 14 modules.
None of those subjects appears in the original
[K1 and K2 development sets](lx-41-unit-rollup.md). This is a public
test of transfer to additional subjects. It uses no sealed sample.

Use the unchanged `TestRollupNativeGoList` with Go 1.27.3 on darwin/arm64.
Require at least 300 graded K1 directories and 10 K2 module paths, with
exact agreement on both. Do not replace a subject after grading.
Run `go mod verify` and compare every cached module checksum with its
recorded sum before reading the subjects. The oracle copies the sources
and runs Go with an empty module cache and no network lookups.

## Reading

All 454 graded directories and all 14 module paths agreed. Go gave a
native answer for every eligible directory. Rule 6 excluded 98 other
directories and rule 8 excluded none. The 98 earn no agreement credit.

| Module | Version | K1 agreed | Rule 6 excluded | K2 agreed |
|---|---|---:|---:|---:|
| `cuelang.org/go` | `v0.16.1` | 164 | 14 | 1 |
| `github.com/google/go-cmp` | `v0.7.0` | 9 | 1 | 1 |
| `github.com/google/pprof` | `v0.0.0-20250317173921-a4b03ec1a45e` | 16 | 0 | 1 |
| `github.com/google/uuid` | `v1.6.0` | 0 | 1 | 1 |
| `github.com/hashicorp/golang-lru/v2` | `v2.0.7` | 4 | 0 | 1 |
| `github.com/hashicorp/hcl/v2` | `v2.24.0` | 22 | 2 | 1 |
| `golang.org/x/exp` | `v0.0.0-20231006140011-7918f672742d` | 17 | 9 | 1 |
| `golang.org/x/mod` | `v0.42.0` | 11 | 0 | 1 |
| `golang.org/x/net` | `v0.61.0` | 25 | 17 | 1 |
| `golang.org/x/oauth2` | `v0.36.0` | 42 | 0 | 1 |
| `golang.org/x/sync` | `v0.24.0` | 4 | 0 | 1 |
| `golang.org/x/sys` | `v0.49.0` | 2 | 12 | 1 |
| `golang.org/x/text` | `v0.43.0` | 31 | 32 | 1 |
| `google.golang.org/protobuf` | `v1.33.0` | 107 | 10 | 1 |
| Total | | 454 | 98 | 14 |

K1 checks package and test members and import paths in directories for
which Go answered. Rule 6 excludes build conditions and multiple package
clauses. Rule 8 excludes gaps in the inventory. No answer from Go earns
no agreement. K2 checks the written module paths against `go list -m`.
This does not test resolved dependencies with a populated module cache.

## Replay

Use a local module cache containing all 14 pinned versions. From the
repository root, with Go 1.27.3 on PATH, run the following in Bash.
Set `OUT` to a new directory outside the module.

```sh
set -eu
mkdir "$OUT"
export GOWORK=off GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off
git show 5f5738eec:go.sum | awk '
  $1 ~ /^(cuelang[.]org|github[.]com\/(google|hashicorp)|golang[.]org\/x|google[.]golang[.]org)\// &&
  $1 != "golang.org/x/tools" && $2 !~ /\/go[.]mod$/ {print}' > "$OUT/go.sum"
test "$(wc -l < "$OUT/go.sum")" -eq 14
{
  echo 'module example.org/rollup-check'
  echo 'go 1.27.3'
  echo 'require ('
  awk '{print $1, $2}' "$OUT/go.sum"
  echo ')'
} > "$OUT/go.mod"
(cd "$OUT" && go mod verify)
cache=$(go env GOMODCACHE)
subjects=
while read -r mod ver sum; do
  test -d "$cache/$mod@$ver"
  test "$(cat "$cache/cache/download/$mod/@v/$ver.ziphash")" = "$sum"
  subjects="${subjects:+$subjects:}$cache/$mod@$ver"
done < "$OUT/go.sum"
unset FATHOM_LX41_MODULE_SUBJECTS
export FATHOM_LX41_SUBJECTS="$subjects"
export FATHOM_LX41_GO="$(go env GOROOT)/bin/go"
export FATHOM_LX41_OUT="$OUT/result.json"
go test -race -count=1 -timeout 45m -run '^TestRollupNativeGoList$' ./pkg/depgraph/compose
jq -e '.k1_packages>=300 and .k1_packages==.k1_agree and
  .k2_go_mod>=10 and .k2_go_mod==.k2_agree' "$OUT/result.json"
```

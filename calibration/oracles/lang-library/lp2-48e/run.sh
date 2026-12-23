#!/bin/sh
# Fetches the projects of pins.txt at their commits, tofu and the AWS provider into a temporary folder, reads the
# policy blocks with tofu offline and grades the reader against it. Nothing fetched or derived from it stays in
# the tree. With the argument "fixtures" it rewrites the committed reading of the hand-written fixtures instead.
# Set LP2_48E_WORK to keep the downloads between runs.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../../.." && pwd)
tofu_version=1.13.13
aws_version=6.75.0
os=$(go env GOOS)
arch=$(go env GOARCH)
work=${LP2_48E_WORK:-}
if [ -z "$work" ]; then
	work=$(mktemp -d)
	trap 'rm -rf "$work"' EXIT
fi
mirror="$work/mirror/registry.opentofu.org/hashicorp/aws"
mkdir -p "$work/tofu" "$mirror" "$work/corpus" "$work/cache"
if [ ! -x "$work/tofu/tofu" ]; then
	curl -fsSL -o "$work/tofu.zip" "https://github.com/opentofu/opentofu/releases/download/v$tofu_version/tofu_${tofu_version}_${os}_$arch.zip"
	unzip -qo "$work/tofu.zip" tofu -d "$work/tofu"
fi
zip="terraform-provider-aws_${aws_version}_${os}_$arch.zip"
[ -f "$mirror/$zip" ] || curl -fsSL -o "$mirror/$zip" "https://releases.hashicorp.com/terraform-provider-aws/$aws_version/$zip"
cat >"$work/tofurc" <<EOF
provider_installation {
  filesystem_mirror {
    path = "$work/mirror"
  }
}
EOF
export TOFU="$work/tofu/tofu" TF_CLI_CONFIG_FILE="$work/tofurc" TF_PLUGIN_CACHE_DIR="$work/cache"
(cd "$here" && go build -o "$work/oracle" .)
if [ "${1:-}" = fixtures ]; then
	dir="$root/internal/iacfacts/testdata/policy"
	"$work/oracle" -corpus "$dir" -aws "$aws_version" -out "$dir/expected.json"
	exit
fi
subjects=
while read -r name url commit; do
	if [ ! -d "$work/corpus/$name" ]; then
		git init -q "$work/corpus/$name"
		git -C "$work/corpus/$name" fetch -q --depth 1 "$url" "$commit"
		git -C "$work/corpus/$name" checkout -q FETCH_HEAD
	fi
	subjects="$subjects $name"
done <"$here/pins.txt"
# shellcheck disable=SC2086
"$work/oracle" -corpus "$work/corpus" -aws "$aws_version" -out "$work/corpus/native.json" $subjects
echo "native.json sha256 $(shasum -a 256 "$work/corpus/native.json" | cut -d' ' -f1)"
cd "$root"
FATHOM_TF_POLICY_CORPUS="$work/corpus" go test -count=1 -v ./internal/iacfacts -run '^TestTerraformPoliciesAgreeWithTofu$'

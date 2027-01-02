#!/bin/sh
# Populate only the seven public dependencies needed to list the eight
# directories with no native file list in the original LX-41 comparison.
set -eu
: "${COBRA:?}" "${PROM:?}" "${FATHOM_LX41_GO:?}" "${NW:?}"
test "$(git -C "$COBRA" rev-parse HEAD)" = 40b5bc1437a564fc795d388b23835e84f54cd1d1
test "$(git -C "$PROM" rev-parse HEAD)" = 9ec59baffb547e24f1468a53eb82901e58feabd8
case "$NW" in
    /*) ;;
    *) echo 'NW must be an absolute path for a new directory' >&2; exit 1 ;;
esac
mkdir "$NW"
mkdir "$NW/pins"
cd "$NW/pins"
export GOMODCACHE="$NW/cache" GOENV=off GOWORK=off GOTOOLCHAIN=local GOFLAGS=
export GOPROXY=https://proxy.golang.org GOPRIVATE='' GONOPROXY=none GOSUMDB=off
test "$("$FATHOM_LX41_GO" env GOVERSION)" = go1.26.3
git -C "$COBRA" show HEAD:go.sum > sums
git -C "$PROM" show HEAD:documentation/examples/remote_storage/go.sum |
    awk '$1=="github.com/prometheus/prometheus" && $2 ~ /^v0[.]308[.]1(\/go.mod)?$/' >> sums
test "$(wc -l < sums)" -eq 14
cp sums go.sum
{
    echo 'module example.org/native'
    echo 'go 1.26.3'
    echo 'require ('
    awk '$2 !~ /\/go[.]mod$/ {print $1, $2}' sums
    echo ')'
} >go.mod
"$FATHOM_LX41_GO" mod download -json >pins.json
jq -rs '.[] | "\(.Path) \(.Version) \(.Sum)\n\(.Path) \(.Version)/go.mod \(.GoModSum)"' pins.json | LC_ALL=C sort >actual
LC_ALL=C sort sums >want
cmp actual want
cmp go.sum sums
export GOPROXY=off
"$FATHOM_LX41_GO" mod verify
cat >"$NW/go" <<'SH'
#!/bin/sh
set -eu
export GOMODCACHE="$NW/cache" GOPROXY=off
exec "$PINNED_GO" "$@"
SH
chmod 700 "$NW/go"

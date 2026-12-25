#!/bin/sh
# sh run.sh REPO_ROOT SCRATCH_DIR
# Reads each subject of pins.json with the reader of HEAD and of the work tree on a
# clone without packages, then installs packages with scripts off and runs the
# oracle. A subject whose result is saved is not read again.
set -eu
repo=$(cd "$1" && pwd)
s=$(cd "$2" && pwd)
here=$repo/calibration/oracles/lang-library/lp2-240
mkdir -p "$s/old" "$s/ts" "$s/clones" "$s/out"
if [ ! -x "$s/fathom-old" ]; then
  git -C "$repo" archive HEAD | tar -x -C "$s/old"
  (cd "$s/old" && go build -o "$s/fathom-old" ./cmd/fathom-lang)
fi
(cd "$repo" && go build -o "$s/fathom-new" ./cmd/fathom-lang && go build -o "$s/configs" "$here/main.go")
[ -d "$s/ts/node_modules/typescript" ] || npm install --prefix "$s/ts" --ignore-scripts --no-audit --no-fund typescript@5.9.3 >/dev/null
export COREPACK_HOME="$s/corepack" COREPACK_ENABLE_DOWNLOAD_PROMPT=0 npm_config_cache="$s/npm-cache"
node -e 'for (const p of require(process.argv[1]).subjects) console.log(p.name, p.repo, p.commit, p.install)' "$here/pins.json" |
while read -r name from commit install; do
  out=$s/out/$name
  [ -f "$out.result.json" ] && continue
  tree=$s/clones/$name
  rm -rf "$tree"
  git init -q "$tree"
  git -C "$tree" fetch -q --depth 1 "https://github.com/$from.git" "$commit" </dev/null
  git -C "$tree" checkout -q FETCH_HEAD
  for side in old new; do
    (cd "$tree" && git ls-files -z '*.ts' '*.tsx' '*.mts' '*.cts' |
      xargs -0 "$s/fathom-$side" deps -rows -trust-unmeasured typescript >"$out.$side.jsonl" 2>"$out.$side.err") || true
  done
  if [ "$install" = pnpm ]; then
    (cd "$tree" && corepack pnpm install --ignore-scripts --frozen-lockfile --store-dir "$s/store" </dev/null >"$out.install.log" 2>&1)
  else
    (cd "$tree" && npm install --ignore-scripts --legacy-peer-deps --no-audit --no-fund </dev/null >"$out.install.log" 2>&1)
  fi
  git -C "$tree" ls-files | grep -E '(^|/)((ts|js)config[^/]*|package)\.json$' | "$s/configs" "$tree" >"$out.configs.jsonl"
  node "$here/oracle.cjs" "$s/ts/node_modules/typescript" "$tree" "$out.new.jsonl" "$out.configs.jsonl" >"$out.result.tmp"
  mv "$out.result.tmp" "$out.result.json"
  rm -rf "$tree"
  echo "done $name"
done

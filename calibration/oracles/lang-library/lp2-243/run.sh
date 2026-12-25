#!/bin/sh
# sh run.sh REPO_ROOT SCRATCH_DIR
# For each subject of pins.json: reads its TypeScript files with the reader of
# HEAD and of the work tree on a clone without packages, judges every pinned
# version of a probe import, installs packages with scripts off and judges the
# imports with the compiler. A subject whose result is saved is not read again.
set -eu
repo=$(cd "$1" && pwd)
s=$(cd "$2" && pwd)
here=$repo/calibration/oracles/lang-library/lp2-243
mkdir -p "$s/old" "$s/tools" "$s/clones" "$s/out"
if [ ! -x "$s/fathom-old" ]; then
  git -C "$repo" archive HEAD | tar -x -C "$s/old"
  (cd "$s/old" && go build -o "$s/fathom-old" ./cmd/fathom-lang)
fi
(cd "$repo" && go build -o "$s/fathom-new" ./cmd/fathom-lang && go build -o "$s/configs" "$here/../lp2-240/main.go")
[ -d "$s/tools/node_modules/typescript" ] || npm install --prefix "$s/tools" --ignore-scripts --no-audit --no-fund \
  typescript@5.9.3 yarn@1.22.22 @yarnpkg/lockfile@1.1.0 @yarnpkg/parsers@3 >/dev/null
export COREPACK_HOME="$s/corepack" COREPACK_ENABLE_DOWNLOAD_PROMPT=0 npm_config_cache="$s/npm-cache"
export COREPACK_ENABLE_STRICT=0 npm_config_manage_package_manager_versions=false
export YARN_CACHE_FOLDER="$s/yarn-cache" YARN_GLOBAL_FOLDER="$s/yarn-global" YARN_ENABLE_SCRIPTS=false
export YARN_ENABLE_GLOBAL_CACHE=false PUPPETEER_SKIP_DOWNLOAD=1 CYPRESS_INSTALL_BINARY=0
bin=$s/tools/node_modules/.bin
node -e 'for (const p of require(process.argv[1]).subjects) console.log(p.name, p.repo, p.commit, p.manager)' "$here/pins.json" |
while read -r name from commit manager; do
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
  # A probe asks about the manifest and the lockfile only. A configuration whose
  # parent package is not installed would leave every name unknown.
  (cd "$tree" && git ls-files -z 'tsconfig*.json' '*/tsconfig*.json' 'jsconfig.json' '*/jsconfig.json' | xargs -0 rm -f)
  git -C "$tree" ls-files 'package.json' '*/package.json' | node "$here/probe.cjs" "$tree" >"$out.probes"
  (cd "$tree" && tr '\n' '\0' <"$out.probes" | xargs -0 "$s/fathom-new" deps -rows -trust-unmeasured typescript >"$out.probe.jsonl" 2>"$out.probe.err") || true
  (cd "$tree" && tr '\n' '\0' <"$out.probes" | xargs -0 rm -f)
  git -C "$tree" checkout -q -- .
  : >"$out.list.json"
  [ "$manager" = pnpm ] && (cd "$tree" && corepack pnpm list -r --depth 0 --json --lockfile-only >"$out.list.json" </dev/null)
  node "$here/judge.cjs" "$s/tools" "$tree" "$manager" "$out.probe.jsonl" "$out.list.json" >"$out.pins.json"
  case $manager in
    pnpm) (cd "$tree" && corepack pnpm install --ignore-scripts --frozen-lockfile --store-dir "$s/store" </dev/null >"$out.install.log" 2>&1) ;;
    berry) (cd "$tree" && corepack yarn install --mode=skip-build </dev/null >"$out.install.log" 2>&1) ;;
    classic) (cd "$tree" && "$bin/yarn" install --ignore-scripts --ignore-engines --frozen-lockfile </dev/null >"$out.install.log" 2>&1) ;;
  esac
  git -C "$tree" ls-files | grep -E '(^|/)((ts|js)config[^/]*|package)\.json$' | "$s/configs" "$tree" >"$out.configs.jsonl"
  node "$here/oracle.cjs" "$s/tools/node_modules/typescript" "$tree" "$out.new.jsonl" "$out.configs.jsonl" >"$out.result.tmp"
  mv "$out.result.tmp" "$out.result.json"
  rm -rf "$tree" "$s/store" "$s/yarn-cache" "$s/yarn-global"
  echo "done $name"
done

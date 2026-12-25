#!/bin/sh
# usage: prepare.sh WORK
# Writes WORK/ts (the pinned compiler), WORK/subjects/NAME (clean clones, read
# by the product) and WORK/installed/NAME (the same pins with packages
# installed, scripts off, compiled by the grader).
set -eu
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$1/ts" "$1/subjects" "$1/installed"
work=$(cd "$1" && pwd)
export GIT_TERMINAL_PROMPT=0 GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.hooksPath GIT_CONFIG_VALUE_0=/dev/null

mkdir -p "$work/tools"
(cd "$work/tools" && npm install --ignore-scripts --no-audit --no-fund pnpm@12 @yarnpkg/cli-dist@4.19.0 >/dev/null)
(cd "$work/ts" && npm pack -q typescript@6.0.3 >/dev/null && tar xzf typescript-6.0.3.tgz)

jq -r '([.subjects[].round // 0] | max) as $r | .subjects[] | select((.round // 0) == $r) | "\(.name) \(.url) \(.commit)"' "$here/pins.json" | while read -r name url commit; do
	for dir in "$work/subjects/$name" "$work/installed/$name"; do
		[ -d "$dir/.git" ] || git init -q "$dir"
		git -C "$dir" rev-parse -q --verify "$commit^{commit}" >/dev/null || git -C "$dir" fetch -q --depth=1 "$url" "$commit"
		git -C "$dir" checkout -q --detach "$commit"
	done
	(
		cd "$work/installed/$name"
		if [ -f package-lock.json ]; then
			npm ci --ignore-scripts --no-audit --no-fund --legacy-peer-deps </dev/null
		elif [ -f pnpm-lock.yaml ]; then
			COREPACK_ENABLE_STRICT=0 "$work/tools/node_modules/.bin/pnpm" install --frozen-lockfile --ignore-scripts --ignore-pnpmfile </dev/null
		else
			# The subject's yarn settings name code of its own to run.
			rm -f .yarnrc.yml
			YARN_ENABLE_SCRIPTS=false YARN_NODE_LINKER=node-modules "$work/tools/node_modules/.bin/yarn" install --mode=skip-build </dev/null
		fi
	) >"$work/install-$name.log" 2>&1 && echo "$name installed" || echo "$name install failed"
done

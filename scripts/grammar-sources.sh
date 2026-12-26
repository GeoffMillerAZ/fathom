#!/usr/bin/env bash
# Release-only. Fetches every grammar source the lock names into the folder as
# <tarball_sha256>.tar.gz and checks each digest. It unpacks and runs nothing.
# It uses the module proxy, so the offline notice build that follows has its
# modules.
set -euo pipefail
cd "$(dirname "$0")/.."
exec go run ./cmd/grammarnotice fetch internal/extractor/tsengine/grammars/grammars.lock.json "${1:-workspace/grammar-sources}"

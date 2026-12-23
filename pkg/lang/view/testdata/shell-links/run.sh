#!/usr/bin/env bash
here="$(cd "$(dirname "$0")" && pwd)"
source "$here/lib/one.sh"
echo "run.sh>lib/one.sh"
bash lib/two.sh

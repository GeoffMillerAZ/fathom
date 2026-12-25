#!/bin/sh
# Judges PHP files with `php -l`, which compiles and never runs: one line of
# accepted, rejected (a parse error) or other (parsed, then refused) per file.
#   PHP=<scratch php> php_lint.sh FILE...
for f in "$@"; do
  if out=$("${PHP:-php}" -n -d display_errors=1 -l "$f" 2>&1); then
    echo accepted
  else
    case $out in
    *"Parse error"*) echo rejected ;;
    *) echo other ;;
    esac
  fi
done

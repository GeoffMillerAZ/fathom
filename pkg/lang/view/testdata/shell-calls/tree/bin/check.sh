. "$(dirname "${BASH_SOURCE[0]}")/../lib/str.sh"
. "$(dirname "${BASH_SOURCE[0]}")/../lib/log.sh"
check() {
  str_join a b | str_upper
  old_lint
  for f in *; do str_trim < "$f"; done
  while read -r line; do log_info "$line"; done
  case $1 in x) log_warn x ;; *) log_fail y ;; esac
  trap 'log_info bye; rm -f x' INT TERM
}
lint_v2() { shellcheck ./*.sh; }

. "$(dirname "${BASH_SOURCE[0]}")/../lib/net.sh"
. "$(dirname "${BASH_SOURCE[0]}")/../lib/fs.sh"
deploy() {
  fs_ensure out
  old_clean out
  net_check host && log_info ok
  trap cleanup_tmp EXIT
  command git status
  env LANG=C sort file
  exec rsync a b
}
cleanup_tmp() { fs_clean_v2 tmp; }

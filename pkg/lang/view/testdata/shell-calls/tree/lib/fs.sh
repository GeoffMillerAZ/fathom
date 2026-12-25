. "$(dirname "${BASH_SOURCE[0]}")/log.sh"
fs_ensure() { [ -d "$1" ] || mkdir -p "$1"; }
fs_clean_v2() {
  if [ -n "$1" ]; then
    rm -rf "$1"
  else
    log_warn empty
  fi
}
fs_stamp() { x=$(date +%s); echo "$x"; }

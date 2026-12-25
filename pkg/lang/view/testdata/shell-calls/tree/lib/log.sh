log_info() { printf '%s\n' "$1"; }
log_warn() { log_info "$1" >&2; }
log_fail() {
  log_warn "$1"
  return 1
}

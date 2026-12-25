. "$(dirname "${BASH_SOURCE[0]}")/log.sh"
net_get() { log_info get; curl -s "$1" | str_trim; }
net_check() { net_get "$1" || log_fail down; old_retry "$1"; }
net_retry_v2() { sleep 1; net_get "$1"; }

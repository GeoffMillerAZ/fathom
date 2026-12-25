[ -n "${CYCLE_SEEN:-}" ] || { CYCLE_SEEN=1; . "$(dirname "${BASH_SOURCE[0]}")/a.sh"; }
cycle_b() { cycle_a; }

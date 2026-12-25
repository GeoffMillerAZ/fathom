. "$(dirname "${BASH_SOURCE[0]}")/../lib/a.sh"
run() { cycle_a; cycle_b; log_info z; make all; }

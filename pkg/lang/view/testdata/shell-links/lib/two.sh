echo "run.sh>lib/two.sh"
. "${BASH_SOURCE[0]%/*}/three.sh"
echo "lib/two.sh>lib/three.sh"

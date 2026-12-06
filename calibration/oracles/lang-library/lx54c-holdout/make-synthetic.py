"""Create the outside-manifest test checkout with a continued native refusal."""
import json
from pathlib import Path
import subprocess
import sys

directory = Path(sys.argv[1]).resolve()
directory.mkdir(parents=True, exist_ok=True)
root = directory / "outside-manifest"
root.mkdir()

def git(*args):
    return subprocess.check_output(
        ["git", "-C", root, "-c", "user.name=T45 Synthetic Fixture",
         "-c", "user.email=fixture@example.invalid", *args]
    )

git("init", "-q")
valid = root / "valid.py"
valid.write_bytes(
    b"from __future__ import annotations\n\n"
    b"answer: tuple = (1,2)\n\n"
    b"def compute(x):\n    return (x, 1)\n\n"
    b"class Example:\n    def method(self, x):\n        return [x, 2]\n"
)
(root / "syntax_refused.py").write_bytes(b"def broken(:\n    pass\n")
(root / "bom_refused.py").write_bytes(b"\xef\xbb\xbfdef other():\n    return 1\n")
(root / "ignored.txt").write_text("not a Python file\n")
git("add", ".")
git("commit", "-qm", "fixture: synthetic native-only control")
pin = git("rev-parse", "HEAD").strip().decode()
pin_file = directory / "synthetic.json"
pin_file.write_text(json.dumps({"subjects": [{"root": root.name, "commit": pin}]}, indent=2) + "\n")
valid.write_bytes(b"def dirty_only(:\n")
print(pin_file)

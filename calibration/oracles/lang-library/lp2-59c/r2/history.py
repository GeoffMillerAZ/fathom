"""Run ../history.py with a limit of 60 seconds for one git command. usage: python3 -I history.py HIST OUT"""

import importlib.util
import pathlib
import subprocess
import sys

spec = importlib.util.spec_from_file_location("history", pathlib.Path(__file__).resolve().parent.parent / "history.py")
history = importlib.util.module_from_spec(spec)
spec.loader.exec_module(history)


def git(root, *args):
    command = ["git", "-C", str(root), *args]
    return subprocess.run(command, capture_output=True, text=True, errors="replace", timeout=60).stdout


history.git = git
history.main(*sys.argv[1:])

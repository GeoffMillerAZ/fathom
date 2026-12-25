"""Serve aider's repository map over lines of JSON, with a budget in bytes.

Run with a Python 3.12 environment holding aider-chat==0.86.2 and scipy==1.18.1 and numpy==2.3.5
(the scipy aider pins does not load on current macOS): python -I aider_map.py
"""

import json
import os
import sys

import aider
from aider.io import InputOutput
from aider.repomap import RepoMap

assert aider.__version__ == "0.86.2", aider.__version__


class ByteModel:
    """A token is a byte, so aider's token budget is a byte budget."""

    def token_count(self, text):
        return len(text.encode())


out = os.fdopen(os.dup(1), "w")
os.dup2(2, 1)
for line in sys.stdin:
    request = json.loads(line)
    root = request["root"]
    chat = [os.path.join(root, name) for name in request["chat"]]
    other = [os.path.join(root, name) for name in request["other"]]
    maps = []
    for budget in request["budgets"]:
        repo_map = RepoMap(map_tokens=budget, root=root, main_model=ByteModel(), io=InputOutput(yes=True),
                           max_context_window=None, refresh="always")
        maps.append(repo_map.get_repo_map(chat, other) or "")
    print(json.dumps(maps), file=out, flush=True)

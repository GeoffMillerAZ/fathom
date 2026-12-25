"""Run ansible-playbook --list-tasks and log which file each static load came from.

Usage: trace.py PLAYBOOK, from the project root. Prints JSON lines of paths.
Written for ansible-core 2.17. No play is run.
"""

import json
import os
import sys

from ansible.cli.playbook import PlaybookCLI
from ansible.parsing.dataloader import DataLoader
from ansible.playbook import Playbook
from ansible.playbook.handler_task_include import HandlerTaskInclude
from ansible.playbook.playbook_include import PlaybookInclude
from ansible.playbook.role.definition import RoleDefinition
from ansible.playbook.task_include import TaskInclude

root = os.path.realpath(".")
log = sys.__stderr__
state = {"task": None, "book": None}


def rel(name):
    return os.path.relpath(os.path.realpath(name), root)


def emit(**row):
    log.write("TRACE " + json.dumps(row, sort_keys=True) + "\n")


def source(ds):
    pos = getattr(ds, "ansible_pos", None)
    return rel(pos[0]) if pos else None


load_file = DataLoader.load_from_file


def traced_file(self, file_name, *args, **kwargs):
    path = self.path_dwim(file_name)
    emit(loaded=rel(path))
    # A variable file can load between an import and its task file.
    caller = sys._getframe(1).f_code.co_filename.replace(os.sep, "/")
    if state["task"] and not caller.endswith("/vars/manager.py"):
        emit(edge="tasks", source=state["task"], target=rel(path))
        state["task"] = None
    return load_file(self, file_name, *args, **kwargs)


load_task = TaskInclude.load


def importing(load):
    def traced(data, *args, **kwargs):
        out = load(data, *args, **kwargs)
        action = str(out.action).rsplit(".", 1)[-1]
        state["task"] = source(data) if action == "import_tasks" else None
        return out

    return staticmethod(traced)


load_role = RoleDefinition.preprocess_data


def traced_role(self, ds):
    state["task"] = None
    origin = source(ds)
    out = load_role(self, ds)
    if origin:
        emit(edge="role", source=origin, target=rel(self._role_path))
    return out


load_include = PlaybookInclude.load_data


def traced_include(self, ds, *args, **kwargs):
    previous, state["book"] = state["book"], source(ds)
    try:
        return load_include(self, ds, *args, **kwargs)
    finally:
        state["book"] = previous


load_book = Playbook._load_playbook_data


def traced_book(self, file_name, *args, **kwargs):
    if state["book"]:
        name = file_name if os.path.isabs(file_name) else os.path.join(self._basedir, file_name)
        emit(edge="playbook", source=state["book"], target=rel(name))
        state["book"] = None
    return load_book(self, file_name, *args, **kwargs)


DataLoader.load_from_file = traced_file
TaskInclude.load = importing(load_task)
HandlerTaskInclude.load = importing(HandlerTaskInclude.load)
RoleDefinition.preprocess_data = traced_role
PlaybookInclude.load_data = traced_include
Playbook._load_playbook_data = traced_book

PlaybookCLI.cli_executor(["ansible-playbook", "--list-tasks", "-i", "localhost,", sys.argv[1]])

"""Run a script of the first reading on the data of this folder. usage: python3 -I run.py SCRIPT ARGS"""

import importlib.util
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("script", HERE.parent / (sys.argv[1] + ".py"))
script = importlib.util.module_from_spec(spec)
spec.loader.exec_module(script)
script.HERE = HERE
script.main(*sys.argv[2:])

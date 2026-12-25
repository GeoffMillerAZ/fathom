# python3 -I share.py ROWS_JSONL
# Prints the files read, and those with no unknown.
import json
import sys

files, stopped = set(), set()
for line in open(sys.argv[1]):
    row = json.loads(line)
    if row["row"] == "file":
        files.add(row["path"])
    elif row["row"] == "unknown":
        stopped.add(row["from"])
print(len(files), len(files - stopped))

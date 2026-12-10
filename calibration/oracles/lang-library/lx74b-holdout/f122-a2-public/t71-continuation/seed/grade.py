"""Native-only helpers used by the preserved r3 seed algorithms."""
import json
import subprocess

def fmt(cue,data):
    result=subprocess.run([str(cue),"fmt","-"],input=data,capture_output=True,timeout=45)
    return (result.stdout,"") if result.returncode==0 else (None,result.stderr.decode(errors="replace"))

def records(path):
    with path.open() as source:
        for line in source:
            yield json.loads(line)

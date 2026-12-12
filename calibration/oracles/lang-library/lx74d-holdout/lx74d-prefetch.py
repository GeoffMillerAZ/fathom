"""Fetch the frozen Markdown source blobs in a bounded Git request per subject."""
import argparse, json, subprocess
from pathlib import Path

def run(args, **kw): return subprocess.run(args,check=True,**kw)
def main():
    p=argparse.ArgumentParser(); p.add_argument("selection",type=Path); a=p.parse_args()
    plan=json.loads(a.selection.read_bytes())
    for subject in plan["selection"]:
        root=subject["root"]
        blobs=sorted({site[k] for site in subject["files"] for k in ("before","after")})
        if subject["name"]!="kit":
            subprocess.run(["git","-C",root,"config","--local","--unset","remote.origin.partialclonefilter"],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
            run(["git","-C",root,"fetch","--no-tags","--no-write-fetch-head","origin",*blobs],stdout=subprocess.DEVNULL)
        proc=subprocess.run(["git","-C",root,"cat-file","--batch-check"],input=("\n".join(blobs)+"\n").encode(),stdout=subprocess.PIPE,check=True)
        rows=proc.stdout.decode().splitlines()
        if len(rows)!=len(blobs) or any(len(row.split())!=3 or row.split()[1]!="blob" for row in rows):
            raise ValueError(f"{subject['name']}: frozen blob batch is incomplete")
        print(f"{subject['name']}: {len(blobs)} unique frozen Markdown blobs verified")
if __name__=="__main__": main()

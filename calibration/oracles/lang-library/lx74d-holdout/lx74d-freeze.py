"""Freeze LX-74d's already-registered Markdown development histories."""
import argparse, json, subprocess
from pathlib import Path

REGULAR={b"100644",b"100755"}
KIT_COMMITS="""dfc2c4b389479e08e3fc11da896700f0961bdcc0
6875d004eeb05b7c7627716c901145040a0c6150
89195c29aa97e98e5778593dd2c287d5f057ea1b
4b49a2a332448546455d437754a06e492576d8d9
543076c417b29b337dfd26f9d1850d39925bd313
ff3abf9a3ff44aec91edf88311b3789ee4b2f014
be7308126acce00d276b5620e3a6eee751c0dd6e
a300eda48b22c54d831de796acf8628eea9e5f7d
89b542c4c98196a39e29de43cdef00e875fe248f
6d3d7e5f95ba2d82336fb24512ba20f66a7143d5
4f4e77f04fcfed1322c3b2b97e7a05b0c148bde4
c6282faf52745a0d19bbe42fa5a3a5f5f34c503d
68e15334c90f1dd8f5852fab2e00f0e367582839
40f6a308917cb69b9d089ba44e72d03ef1ec299e
195199ddce3075cb288b7d01907ada6bcd45fd6c
964c3dc60ffdccc734df6db626eef901f767f286
ce31ab2cf4b6095d6c6463e34db0db6e85e7979c
1d264d4565e24a6f12bde041a24f69bf8aab45a7
cbfbfeb7f741c5260b13dbd4a65409a6ce33a50a
 a550895cd4e5d30988a8921560a065c6c3b4ca41
fc2b79223448e33ded17272400a0e76d25c52d08
74c604389fca11cc6f7a5341eec954cde8a38eda
1b6a58d07bbb5be684b1fe49ad66286db096f7f3""".split()
KIT_COMMITS=[x for x in KIT_COMMITS if x]
PINS=[("book","book","4717cec4ba387b4925cff394d71e3d95fb36476b"),
("community","community","1b20e8f66c13f35a59b690958610bdcac51ae93a"),
("docusaurus","docusaurus","f37f9035584917a97a260b91fc2842cba4f8b94f"),
("reference","reference","8ae7bb4e14595acba232a957446c440066bafeb3")]
def git(root,*args): return subprocess.check_output(["git","-C",str(root),*args])
def changed(root,commit,prefix=""):
    parent=git(root,"rev-parse",f"{commit}^1").decode().strip()
    raw=git(root,"diff","--no-renames","--diff-filter=M","--raw","--no-abbrev","-z",parent,commit,"--","*.md").split(b"\0")
    if raw[-1]!=b"" or len(raw)%2!=1: raise ValueError(f"bad diff: {commit}")
    rows=[]
    for hdr,p in zip(raw[:-1:2],raw[1:-1:2]):
        om,nm,before,after,status=hdr.split()
        path=p.decode("utf8")
        if status!=b"M" or not path.endswith(".md"): raise ValueError("unexpected diff row")
        if prefix and not path.startswith(prefix): continue
        if om.lstrip(b":") in REGULAR and nm in REGULAR:
            rows.append({"parent":parent,"commit":commit,"path":path,"before":before.decode(),"after":after.decode()})
    return parent,rows
def main():
    p=argparse.ArgumentParser(); p.add_argument("--root",required=True); p.add_argument("--pool",required=True); p.add_argument("--kit-root",required=True); p.add_argument("--out",required=True)
    a=p.parse_args(); roots=json.loads(Path(a.pool).read_text()); selection=[]
    for name,short,pin in PINS:
        root=Path(roots[short]).resolve()
        if git(root,"rev-parse",f"{pin}^{{commit}}").decode().strip()!=pin: raise ValueError(f"pin mismatch {name}")
        commits=git(root,"log","--first-parent","-n","200","--format=%H",pin,"--","*.md").decode().splitlines()
        if not commits or len(commits)>200 or len(set(commits))!=len(commits): raise ValueError(f"{name}: wanted 1-200 distinct markdown commits, got {len(commits)}")
        files=[row for c in commits for _,rows in [changed(root,c)] for row in rows]
        selection.append({"name":name,"root":str(root),"pin":pin,"commits":commits,"files":files})
    root=Path(a.kit_root).resolve(); files=[]
    for c in KIT_COMMITS:
        if git(root,"rev-parse",f"{c}^{{commit}}").decode().strip()!=c: raise ValueError(f"kit pin missing {c}")
        _,rows=changed(root,c); files.extend(rows)
    selection.append({"name":"kit","root":str(root),"pin":KIT_COMMITS[-1],"commits":KIT_COMMITS,"files":files})
    out={"selection":selection,"revisions":sum(len(s["files"]) for s in selection)}
    Path(a.out).write_text(json.dumps(out,sort_keys=True,indent=2)+"\n")
    print(json.dumps({"revisions":out["revisions"],"subjects":{s["name"]:len(s["files"]) for s in selection}},sort_keys=True))
if __name__=="__main__": main()

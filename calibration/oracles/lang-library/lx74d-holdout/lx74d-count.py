"""Native-only LX-74d N1-N7 count over the frozen LX-74c development pool."""
import argparse, base64, collections, json, re, subprocess
from pathlib import Path

SPACE=r"\t\n\f\r "
AUTHORITY=rf"[^/\\?#{SPACE}\"'<>]*"
SCHEME=re.compile(rf"(?P<scheme>[A-Za-z][A-Za-z0-9+.\-]*):(?P<slashes>//?)(?P<account>{AUTHORITY})@")
RELATIVE=re.compile(rf"(?P<boundary>^|[^A-Za-z0-9+\-:/])//{AUTHORITY}@")
BARE=re.compile(rf"""(?P<boundary>^|[{SPACE}\"'=,(\[{{>|;])(?P<kind>[A-Za-z0-9._~%+\-]+):[^{SPACE}/\\?#\"'<>@]*@(?=[A-Za-z0-9\[])""")
DIGEST=re.compile(r"(?:sha256|sha384|sha512):[0-9A-Fa-f]+")
URI=frozenset(("mailto","sip","sips","xmpp","im","acct","tel","callto","skype"))
CHANGELOG=re.compile(r"^change[-_ ]?log(?:[._ -]|$)",re.I)

def scrubbed(name):
    def scheme(m):
        label=m["scheme"].lower(); tail=name[m.end():]
        keep=len(label)==1 or ((label in ("ssh","git") or label.endswith("+ssh")) and m["account"]=="git") or (label in ("docker","oci") and DIGEST.match(tail))
        return m[0] if keep else m["scheme"]+":"+m["slashes"]
    normalized=SCHEME.sub(scheme,name)
    normalized=RELATIVE.sub(lambda m:m["boundary"]+"//",normalized)
    def bare(m):
        keep=m["kind"].lower() in URI or DIGEST.match(normalized[m.end():])
        return m[0] if keep else m["boundary"]
    return BARE.sub(bare,normalized)

class Stream:
    def __init__(self,args): self.p=subprocess.Popen(args,stdin=subprocess.PIPE,stdout=subprocess.PIPE)
    def send(self,b): self.p.stdin.write(b); self.p.stdin.flush(); return self.p.stdout.readline()
    def blob(self,oid):
        row=self.send(oid.encode()+b"\n").split()
        if len(row)!=3 or row[0].decode()!=oid or row[1]!=b"blob": raise ValueError("unverified Git blob response")
        n=int(row[2]); data=self.p.stdout.read(n)
        if len(data)!=n or self.p.stdout.read(1)!=b"\n": raise ValueError("short Git blob response")
        return data
    def close(self):
        self.p.stdin.close(); code=self.p.wait()
        if code: raise RuntimeError("stream process failed")

def headkey(row): return scrubbed(row["name"])
def bodykey(row): return tuple(row["body"])
def written_heading(row):
    first=row["heading"][0].removesuffix("\r").lstrip(" ")
    return first.lstrip("#") if first.startswith("#") else first
def m8(a,b):
    if a["level"]==b["level"]: return a["name"]==b["name"]
    return written_heading(a)==written_heading(b)
def pathkey(row): return tuple(scrubbed(x) for x in row["outline"])
# D4: the product reports the reader's names, credentials withheld and the ssh
# `git` account and digest images kept; the witness states the same names.
def public_name(row): return scrubbed(row["name"])
def public_path(row): return list(pathkey(row))
def groups(rows,key):
    out=collections.defaultdict(list)
    for row in rows: out[key(row)].append(row)
    return out

def request(node,req):
    line=node.send((json.dumps(req,separators=(",",":"))+"\n").encode())
    if not line: raise RuntimeError("native oracle ended early")
    return json.loads(line)
def snapshot(node,path,raw): return request(node,{"path":path,"source":base64.b64encode(raw).decode()})

def counter(): return collections.Counter()
def add_metric(c,outcome,endpoints,entries):
    c[outcome+":endpoints"]+=endpoints; c[outcome+":entries"]+=entries

def baseline(sides):
    old,new=[s["sections"] for s in sides]; a,b=groups(old,lambda x:x["name"]),groups(new,lambda x:x["name"])
    c=counter(); answered=0; emitted=0; residual=0; by_name=collections.Counter()
    skipped=[side for side in sides if side["present"] and side["skip"]]
    if skipped:
        # LX-74c B8 counts source-native sections minus symbol residuals. A skipped
        # document has no symbol endpoints, so only the non-skipped side contributes
        # to the product's no-fingerprint residual; skipped source sections remain
        # in the historical denominator and therefore in the reported answered count.
        skipped_ids={id(side) for side in skipped}
        residual_endpoints=sum(len(side["sections"]) for side in sides if side["present"] and id(side) not in skipped_ids)
        c["no-fingerprint:endpoints"]+=residual_endpoints
        c["no-fingerprint:entries"]+=int(residual_endpoints>0)
        for side in skipped:
            c[f"skipped:{side['skip']}:endpoints"]+=len(side["sections"])
            for row in side["sections"]: by_name[row["name"]]+=1
        return c,sum(len(side["sections"]) for side in skipped),0,int(residual_endpoints>0),by_name
    if any(not side["usable"] and side["present"] for side in sides):
        before,after=len(old),len(new)
        c["no-fingerprint:endpoints"]+=before+after
        c["no-fingerprint:entries"]+=int(before+after>0)
        return c,0,int(before+after>0),int(before+after>0),by_name
    for key in a.keys()|b.keys():
        x,y=a.get(key,[]),b.get(key,[])
        if len(x)>1 or len(y)>1:
            c["unknown-occurrence:endpoints"]+=len(x)+len(y); c["unknown-occurrence:entries"]+=1; residual+=1
        elif not x:
            c["added:endpoints"]+=len(y); c["added:entries"]+=1; answered+=len(y); by_name[key]+=len(y); emitted+=1
        elif not y:
            c["removed:endpoints"]+=len(x); c["removed:entries"]+=1; answered+=len(x); by_name[key]+=len(x); emitted+=1
        elif not m8(x[0],y[0]):
            c["unknown-identity:endpoints"]+=2; c["unknown-identity:entries"]+=2; residual+=2
        else:
            z,w=x[0],y[0]
            if z["level"]!=w["level"] or z["body"]!=w["body"]:
                c["changed:endpoints"]+=2; c["changed:entries"]+=1; answered+=2; by_name[key]+=2; emitted+=1
            else:
                c["equal:endpoints"]+=2; answered+=2; by_name[key]+=2
    return c,answered,emitted,residual,by_name

def path_grade(sides):
    c=counter(); flags=collections.Counter(); rowout=[]; allpathentries=0; move_entries=0
    old,new=[s["sections"] for s in sides]
    a,b=groups(old,headkey),groups(new,headkey)
    tier_names={n for n in a.keys()|b.keys() if len(a.get(n,[]))>=2 or len(b.get(n,[]))>=2}
    if not all(side["pathUsable"] for side in sides if side["present"]):
        endpoints=sum(len(a.get(n,[]))+len(b.get(n,[])) for n in tier_names)
        add_metric(c,"unknown-identity-tiling",endpoints,endpoints)
        c["unusable-side-members:endpoints"]+=sum(len(s["sections"]) for s in sides if s["present"] and not s["usable"])
        c["unusable-side-members:entries"]+=sum(len(s["sections"]) for s in sides if s["present"] and not s["usable"])
        return c,rowout,endpoints,tier_names
    for name in a.keys()|b.keys():
        xs,ys=a.get(name,[]),b.get(name,[])
        if len(xs)<2 and len(ys)<2:
            continue
        xp,yp=groups(xs,pathkey),groups(ys,pathkey)
        for p in xp.keys()|yp.keys():
            x,y=xp.get(p,[]),yp.get(p,[])
            if len(x)>1 or len(y)>1:
                add_metric(c,"unknown-occurrence",len(x)+len(y),1); allpathentries+=1
                rowout.append(("unknown-occurrence",name,p,x,y)); continue
            if not x:
                add_metric(c,"added",len(y),1); allpathentries+=1; rowout.append(("added",name,p,x,y)); continue
            if not y:
                add_metric(c,"removed",len(x),1); allpathentries+=1; rowout.append(("removed",name,p,x,y)); continue
            z,w=x[0],y[0]
            if not sides[0]["usable"] or not sides[1]["usable"]:
                add_metric(c,"unusable-side-members",2,2); continue
            if z["ancestors"] and w["ancestors"]:
                bad=False
                for aa,bb in zip(z["ancestors"],w["ancestors"]):
                    if not m8(aa,bb): bad=True
                if bad:
                    add_metric(c,"unknown-identity-ancestor",2,2); allpathentries+=2; rowout.append(("unknown-identity-ancestor",name,p,x,y)); continue
            elif len(z["ancestors"])!=len(w["ancestors"]):
                add_metric(c,"unknown-identity-ancestor",2,2); allpathentries+=2; rowout.append(("unknown-identity-ancestor",name,p,x,y)); continue
            if not m8(z,w):
                add_metric(c,"unknown-identity-section",2,2); allpathentries+=2; rowout.append(("unknown-identity-section",name,p,x,y)); continue
            if z["level"]!=w["level"] or z["body"]!=w["body"]:
                typ="changed:both" if z["level"]!=w["level"] and z["body"]!=w["body"] else ("changed:level" if z["level"]!=w["level"] else "changed:body")
                add_metric(c,typ,2,1); allpathentries+=1; rowout.append(("changed",name,p,x,y));
            else:
                add_metric(c,"clean-pair-no-entry",2,0); rowout.append(("clean-pair-no-entry",name,p,x,y))
    return c,rowout,allpathentries,tier_names

def grade_revision(node,gitblobs,site):
    path=site["path"]; raw=[gitblobs.blob(site[k]) for k in ("before","after")]
    sides=[snapshot(node,path,s) for s in raw]
    old,new=[s["sections"] for s in sides]
    # N1: B4 repeats are raw reader names and include both side endpoints.
    rawgroups=[groups(s["sections"],lambda x:x["name"]) for s in sides]
    repeat_names={n for n in rawgroups[0].keys()|rawgroups[1].keys() if len(rawgroups[0].get(n,[]))>=2 or len(rawgroups[1].get(n,[]))>=2}
    n1=sum(len(g.get(n,[])) for g in rawgroups for n in repeat_names)
    usable=all(s["usable"] for s in sides)
    if usable: n1usable=n1
    else: n1usable=0
    n1ex= n1-n1usable
    bucket="changelog" if CHANGELOG.match(Path(path).stem) else "other"
    base,baseanswered,baseemitted,baseresid,basebyname=baseline(sides)
    pathc,rows,pentries,tier_names=path_grade(sides)
    # N3 path movements, with exact same leaf name/body.
    removed=[r for r in rows if r[0]=="removed"]
    added=[r for r in rows if r[0]=="added"]
    n3a=[]
    for rr in removed:
      for aa in added:
        if rr[1]==aa[1] and rr[3][0]["body"]==aa[4][0]["body"]:
          oldanc=rr[2][:-1]; newanc=aa[2][:-1]
          mode="one-ancestor" if len(oldanc)==len(newanc) and sum(u!=v for u,v in zip(oldanc,newanc))==1 else ("depth" if len(oldanc)!=len(newanc) else "multiple-or-none")
          n3a.append(mode)
    # Changed path pair whose old body is now carried by an added path of same own name.
    n3b=0
    for ch in (r for r in rows if r[0]=="changed"):
        oldrow=ch[3][0]
        if any(ad[1]==ch[1] and ad[4][0]["body"]==oldrow["body"] for ad in added): n3b+=1
    # N4 group tier flips and unchanged name-tier siblings under a changed ancestor.
    flips=sum((len(groups(sides[0]["sections"],headkey).get(n,[]))==1 and len(groups(sides[1]["sections"],headkey).get(n,[]))>=2) or (len(groups(sides[1]["sections"],headkey).get(n,[]))==1 and len(groups(sides[0]["sections"],headkey).get(n,[]))>=2) for n in tier_names)
    n4_silent=0; n4_silent_revision=False
    before_names=groups(old,headkey); after_names=groups(new,headkey)
    for rr in removed:
      for aa in added:
        if rr[1]!=aa[1] or rr[2][:-1]==aa[2][:-1]: continue
        old_parent,new_parent=rr[2][:-1],aa[2][:-1]
        old_siblings=[x for x in old if tuple(scrubbed(v) for v in x["outline"][:-1])==old_parent and headkey(x)!=rr[1]]
        for left in old_siblings:
          key=headkey(left)
          if len(before_names.get(key,[]))!=1 or len(after_names.get(key,[]))!=1: continue
          right=after_names[key][0]
          if tuple(scrubbed(v) for v in right["outline"][:-1])==new_parent and m8(left,right) and left["body"]==right["body"]:
            n4_silent+=1; n4_silent_revision=True
    # N4 records the state each tier-flipping name group reaches under P2-P5.
    flip_outcomes=collections.Counter()
    for name in tier_names:
        x,y=before_names.get(name,[]),after_names.get(name,[])
        if not ((len(x)==1 and len(y)>=2) or (len(y)==1 and len(x)>=2)):
            continue
        states=sorted({r[0] for r in rows if r[1]==name})
        if not states and not all(side["pathUsable"] for side in sides if side["present"]):
            states=["unknown-identity-tiling"]
        flip_outcomes["+".join(states) or "unclassified"]+=1
    # N5 hazards from path-tier outcomes.
    hazard=collections.Counter(); depth=collections.Counter(); noancestor=0
    for r in rows:
        for sideidx,items in ((0,r[3]),(1,r[4])):
            for item in items:
                anc=item["ancestors"]; depth[str(len(anc))]+=1; noancestor+=not anc
                hazard["userinfo-ancestor-members"]+=sum(scrubbed(a["name"])!=a["name"] for a in anc)
                for left,right in zip(anc,anc[1:]):
                    hazard["level-skip-members"]+=right["level"]>left["level"]+1
        if r[0]=="unknown-identity-ancestor": hazard["ancestor-failed-M8-pairs"]+=1
        for aa,bb in zip((r[3][0]["ancestors"] if r[3] else []),(r[4][0]["ancestors"] if r[4] else [])):
            if aa["level"]==bb["level"] and aa["name"]==bb["name"] and aa["heading"]!=bb["heading"]: hazard["ancestor-edge-or-closer-only-pairs"]+=1
    # file's prior shape and whether path-tier outcomes answer a case
    path_answer=sum(v for k,v in pathc.items() if k.endswith(":endpoints") and k.split(":endpoints")[0] in ("added","removed","clean-pair-no-entry","changed:both","changed:level","changed:body"))
    path_statements=sum(v for k,v in pathc.items() if k.endswith(":entries") and k.split(":entries")[0] in ("added","removed","changed:both","changed:level","changed:body"))
    base_non_tier=sum(v for n,v in basebyname.items() if scrubbed(n) not in tier_names)
    path_answered=path_answer+base_non_tier
    excluded_causes=collections.Counter()
    if n1ex:
        reasons=sorted({cause for side in sides if side["present"] and not side["usable"]
                        for cause in (side["withholds"] or [side["skip"] or "other-unusable"])})
        excluded_causes["+".join(reasons) or "unknown-unusable-cause"]+=n1ex
    for key in ("userinfo-ancestor-members","ancestor-failed-M8-pairs","ancestor-edge-or-closer-only-pairs","level-skip-members"):
        hazard.setdefault(key,0)
    invalid_utf8_sides=sum("invalid" in side["withholds"] for side in sides)
    return {"subject":site.get("subject"),"bucket":bucket,"n1_all":n1,"n1_usable":n1usable,"n1_excluded":n1ex,
      "usable":usable,"base":base,"base_answered":baseanswered,"base_emitted":baseemitted,"base_residual":baseresid,
      "path":pathc,"path_rows":rows,"path_entries":pentries,"path_answered":path_answered,
      "n6_base_non_tier_answered":base_non_tier,
      "n3a":collections.Counter(n3a),"n3b":n3b,"n4_flips":flips,"n4_flip_outcomes":flip_outcomes,
      "n4_name_tier_silence":n4_silent,"n4_silent_revisions":int(n4_silent_revision),"n5":hazard,"depth":depth,"noancestor":noancestor,
      "n7_invalid_utf8_sides":invalid_utf8_sides,
      "path_statements":path_statements,
      "n1_excluded_causes":excluded_causes,
      "n6_residual_only_files_gaining_statement":int(baseemitted==0 and baseresid>0 and path_statements>0),
      "n6_no_entry_files_gaining_statement":int(baseemitted==0 and baseresid==0 and path_statements>0),
      "withholds":[sorted(s["withholds"]) for s in sides],"skip":[s["skip"] for s in sides],"file":path}

def main():
    p=argparse.ArgumentParser(); p.add_argument("selection",type=Path); p.add_argument("node",type=Path); p.add_argument("oracle",type=Path); p.add_argument("out",type=Path); a=p.parse_args()
    plan=json.loads(a.selection.read_bytes()); subjects=[]; allresults=[]
    node=Stream([str(a.node),str(Path(__file__).with_name("lx74d-native.cjs")),str(a.oracle)])
    try:
      for subject in plan["selection"]:
        blobs=Stream(["git","-C",subject["root"],"cat-file","--batch"]); results=[]
        try:
          for site in subject["files"]:
            site["subject"]=subject["name"]
            results.append(grade_revision(node,blobs,site))
        finally: blobs.close()
        subjects.append((subject["name"],results)); allresults.extend(results)
    finally: node.close()
    pooled=collections.defaultdict(int); per={}
    for name,rows in subjects:
      c=collections.defaultdict(int)
      for r in rows:
        for key in ("n1_all","n1_usable","n1_excluded","base_answered","base_emitted","base_residual","path_entries","path_answered","n3b","n4_flips","n4_name_tier_silence","n4_silent_revisions","path_statements","n6_residual_only_files_gaining_statement","n6_no_entry_files_gaining_statement","noancestor","n7_invalid_utf8_sides"):
          c[key]+=r[key]
        for k,v in r["base"].items(): c["base:"+k]+=v
        for k,v in r["path"].items(): c["path:"+k]+=v
        for k,v in r["n3a"].items(): c["n3a:"+k]+=v
        for k,v in r["n5"].items(): c["n5:"+k]+=v
        for k,v in r["n4_flip_outcomes"].items(): c["n4_flip_outcome:"+k]+=v
        for k,v in r["depth"].items(): c["depth:"+k]+=v
        for k,v in r["n1_excluded_causes"].items(): c["n1_excluded_cause:"+k]+=v
        for side,causes in enumerate(r["withholds"]):
          for cause in causes: c[f"withhold:side{side}:{cause}"]+=1
      per[name]=dict(sorted(c.items()))
      for k,v in c.items(): pooled[k]+=v
    # Only aggregate counts leave this function; no source contents or per-path records are emitted.
    out={"pool_revisions":plan["revisions"],"subjects":per,"pooled":dict(sorted(pooled.items()))}
    with a.out.open("x") as f: json.dump(out,f,sort_keys=True,indent=2); f.write("\n")
    print(json.dumps({"pool_revisions":plan["revisions"],"subjects":{n:len(r) for n,r in subjects},"N1_usable_repeat_endpoints":pooled["n1_usable"],"N1_all_repeat_endpoints":pooled["n1_all"]},sort_keys=True))
if __name__=="__main__": main()

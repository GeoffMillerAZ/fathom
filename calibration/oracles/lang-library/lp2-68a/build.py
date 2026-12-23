"""Build the LP2-68a tree from the projects of subjects.tsv.

usage: python3 -I build.py OUT, run from any folder. Each project is fetched at
its pinned commit into a temporary folder. A check file goes under
OUT/checks/<category>/<project>/ (the path the dialect claims), a Terraform file
under OUT/<project>/ at its own path, and each project keeps its licence. File
contents are unchanged. The ephemeral checks import data_loader.py from their
own folder, so it is copied beside them. A file that holds an e-mail address outside the
reserved example domains is left out, and so are the nine awscc checks of
BROKEN, which import a name Checkov 3.2.500 does not have and so never run.
"""
import os, re, shutil, subprocess, sys, tempfile

here = os.path.dirname(os.path.abspath(__file__))
out = os.path.abspath(sys.argv[1])
INIT = """from os.path import basename, dirname, isfile, join
import glob

modules = glob.glob(join(dirname(__file__), "*.py"))
__all__ = [basename(f)[:-3] for f in modules if isfile(f) and not f.endswith("__init__.py")]
"""
email = re.compile(r"[\w.+-]+@(?!example\.)[\w-]+\.[a-z]{2,}")

BROKEN = {"custom_checks/awscc/checks/%s.py" % n for n in (
    "EBSDefaultEncryption", "EBSSnapshotPublicAccess", "EC2IMDSv2", "LambdaInVPC", "LambdaMultiAZ",
    "S3BucketPublicReadAccess", "S3BucketSSLRequestsOnly", "VPCDefaultSecurityGroup", "VPCFlowLogging")}

def place(src, dst):
    os.makedirs(os.path.dirname(dst), exist_ok=True)
    shutil.copyfile(src, dst)

shutil.rmtree(out, ignore_errors=True)
with tempfile.TemporaryDirectory() as tmp:
    for line in open(os.path.join(here, "subjects.tsv")):
        name, repo, commit, _ = line.rstrip("\n").split("\t")
        src = os.path.join(tmp, name)
        git = ["git", "-C", src]
        subprocess.run(["git", "init", "-q", src], check=True)
        subprocess.run(git + ["fetch", "-q", "--depth", "1", "https://github.com/" + repo, commit], check=True)
        subprocess.run(git + ["checkout", "-q", "FETCH_HEAD"], check=True)
        for root, dirs, files in os.walk(src):
            dirs[:] = sorted(d for d in dirs if d != ".git")
            for f in sorted(files):
                path = os.path.join(root, f)
                rel = os.path.relpath(path, src)
                ext = os.path.splitext(f)[1]
                if root == src and f.startswith(("LICENSE", "LICENCE", "NOTICE")):
                    place(path, os.path.join(out, name, f))
                    continue
                if rel.replace(os.sep, "/") in BROKEN:
                    continue
                if ext not in (".tf", ".py", ".yaml", ".yml"):
                    continue
                text = open(path, encoding="utf-8").read()
                if email.search(text):
                    print("left out, e-mail:", name, rel)
                    continue
                if name == "ephemeral" and f == "data_loader.py":
                    for category in ("data", "resource"):
                        place(path, os.path.join(out, "checks", category, name, f))
                    continue
                if ext == ".tf":
                    place(path, os.path.join(out, name, rel))
                    continue
                if ext == ".py":
                    if not re.search(r"supported_(resources|data|provider)", text):
                        continue
                    base = re.search(r"\bBase(Data|Provider|Module)\w*Check\b", text)
                    category = base.group(1).lower() if base else "resource"
                elif re.search(r"(?m)^definition:", text):
                    category = "graph_checks"
                else:
                    continue
                folder = os.path.join(out, "checks", category, name)
                place(path, os.path.join(folder, rel.replace(os.sep, "__")))
                with open(os.path.join(folder, "__init__.py"), "w") as init:
                    init.write(INIT)

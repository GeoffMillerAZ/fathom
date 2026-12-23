"""Record which block Checkov 3.2.500 runs each custom check of a tree on.

usage: <venv>/bin/python -I record.py TREE > records.tsv, with checkov==3.2.500
installed in the venv. Python checks are recorded at BaseCheck.run, so a check
that returns UNKNOWN is kept, and graph checks at BaseGraphCheck.run. A record
is one check: its id, its file, the count of its (block file, block name) pairs
and the SHA-256 of those pairs as sorted "file<TAB>block" lines. Checkov
loads only the first graph check of an id. A check that fails to load stops the
run.
"""
import glob, hashlib, logging, os, sys

root = os.path.realpath(sys.argv[1])
sys.dont_write_bytecode = True
# Checkov logs to stdout, so only the records are written there.
records_out, sys.stdout = sys.stdout, sys.stderr

class Fail(logging.Handler):
    def emit(self, record):
        if "Cannot load" in record.getMessage():
            sys.stderr.write(record.getMessage() + "\n")
            failed.append(record)

failed = []
logging.getLogger("checkov").addHandler(Fail(level=logging.ERROR))

from checkov.common.checks.base_check import BaseCheck
from checkov.common.checks_infra.solvers.resource_solvers.not_exists_resource_solver import NotExistsResourcerSolver
from checkov.common.graph.checks_infra.base_check import BaseGraphCheck
from checkov.runner_filter import RunnerFilter
from checkov.terraform.checks.data.base_check import BaseDataCheck
from checkov.terraform.checks.resource.base_resource_check import BaseResourceCheck
from checkov.terraform.runner import Runner

dirs = sorted(d for k in ("resource", "data", "provider", "module", "graph_checks")
              for d in glob.glob(root + "/checks/" + k + "/*"))
records = set()

def address(name):
    # The instances of count and for_each are one block.
    return name.split("[", 1)[0]

def rel(p):
    p = p[len(root):] if p.startswith(root) else p
    return p.lstrip("/")

run = BaseCheck.run

def record_run(self, scanned_file, entity_configuration, entity_name, entity_type, skip_info):
    # Modules are keyed by file stem, so the class's own code names its file.
    source = os.path.realpath(type(self).__init__.__code__.co_filename)
    if source.startswith(root) and isinstance(self, (BaseResourceCheck, BaseDataCheck)):
        block = str(entity_type) + "." + address(str(entity_name))
        if isinstance(self, BaseDataCheck):
            block = "data." + block
        records.add((self.id, rel(source), rel(str(scanned_file)), block))
    return run(self, scanned_file, entity_configuration, entity_name, entity_type, skip_info)

graph_run = BaseGraphCheck.run

def record_graph_run(self, connector):
    result = graph_run(self, connector)
    source = os.path.realpath(self.check_path)
    if source.startswith(root):
        # not_exists on a resource puts every block it does not name in the
        # third list and says they are ignored, so only the first two are kept.
        ignored = isinstance(self.solver, NotExistsResourcerSolver)
        for part in result[:2] if ignored else result:
            for v in part:
                kind = v.get("block_type_")
                if kind in ("resource", "data"):
                    prefix = "data." if kind == "data" else ""
                    records.add((self.id, rel(source), rel(v["file_path_"]), prefix + address(v["block_name_"])))
    return result

BaseCheck.run = record_run
BaseGraphCheck.run = record_graph_run
Runner().run(root_folder=root, external_checks_dir=dirs,
             runner_filter=RunnerFilter(framework=["terraform"], download_external_modules=False))
if failed:
    sys.exit("checks failed to load")
checks = {}
for check, source, path, block in records:
    checks.setdefault((check, source), []).append(path + "\t" + block + "\n")
for (check, source), pairs in sorted(checks.items()):
    digest = hashlib.sha256("".join(sorted(pairs)).encode()).hexdigest()
    print(check, source, len(pairs), digest, sep="\t", file=records_out)
records_out.flush()

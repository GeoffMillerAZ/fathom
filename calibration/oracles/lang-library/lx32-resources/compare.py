"""Independently compare Kubernetes resource occurrences and authored YAML spans."""
from collections import Counter, defaultdict
import hashlib
import importlib.util
import json
from pathlib import Path
from types import SimpleNamespace
import re
import subprocess
import sys

import yaml

sys.dont_write_bytecode = True
scalar = yaml.ScalarNode
mapping = yaml.MappingNode
sequence = yaml.SequenceNode
expr = re.compile(r"\{\{|\$\{|\$\(")
plain_key = re.compile(r"[a-zA-Z0-9_/-]+").fullmatch


def namespace(node):
    metadata = keys(keys(node).get("metadata"))
    return text(metadata.get("namespace")) or None


def keys(node):
    if not isinstance(node, mapping):
        return {}
    return {k.value: v for k, v in node.value if isinstance(k, scalar)}


def text(node):
    return node.value if isinstance(node, scalar) and not node.tag.endswith(":null") else None


def identity(node):
    root = keys(node)
    return (text(root.get("apiVersion")), text(root.get("kind")),
            text(keys(root.get("metadata")).get("name")) or None, namespace(node))


def native_identity(obj):
    return (obj.get("apiVersion"), obj.get("kind"), (obj.get("metadata") or {}).get("name"),
            (obj.get("metadata") or {}).get("namespace"))


def authored(file):
    for index, node in enumerate(yaml.compose_all(file, Loader=yaml.SafeLoader), 1):
        site = f"document[{index}]"
        root = keys(node)
        if (text(root.get("kind")) or "").endswith("List") and "items" in root:
            if isinstance(root.get("items"), sequence):
                for item, child in enumerate(root["items"].value, 1):
                    yield f"{site}.items[{item}]", child
        elif "apiVersion" in root and "kind" in root:
            yield site, node


def marks(start, end):
    return (start.line+1, start.column+1, end.line+1, end.column+1)


def end_mark(node):
    if isinstance(node, mapping) and node.value and not node.flow_style:
        return end_mark(node.value[-1][1])
    if isinstance(node, sequence) and node.value and not node.flow_style:
        return end_mark(node.value[-1])
    mark = node.end_mark
    if isinstance(node, scalar) and node.style in ("|", ">") and mark.buffer is not None:
        # The public span ends after the final non-blank content line. The
        # scanner's block token also owns the surrounding line separators.
        lines = mark.buffer[:mark.pointer].splitlines()
        while lines and not lines[-1].strip(" \t"):
            lines.pop()
        if lines:
            return SimpleNamespace(line=len(lines)-1,column=len(lines[-1]))
    return mark


def join(path, key):
    if plain_key(key):
        return f"{path}.{key}" if path else key
    return path + "[" + json.dumps(key, ensure_ascii=False) + "]"


image_fields = ("registry", "repository", "tag", "digest", "pin_class", "value_class")
image_cache = {}


def image_parts(value):
    if value not in image_cache:
        raw = subprocess.check_output([image_oracle], input=json.dumps([value]).encode())
        image_cache[value], = json.loads(raw)
    return image_cache[value]


def pod_root(api, kind):
    group = api.rpartition("/")[0] if api else ""
    if (api,kind) == ("v1","Pod"):
        return "spec."
    if (api,kind) == ("v1","PodTemplate"):
        return "template.spec."
    if group == "batch" and kind == "CronJob":
        return "spec.jobTemplate.spec.template.spec."
    if (api,kind) == ("v1","ReplicationController") or (group == "batch" and kind == "Job") or (
        group in ("apps","extensions") and kind in ("Deployment","DaemonSet","StatefulSet","ReplicaSet")
    ):
        return "spec.template.spec."
    return None


def reference_slot(relative):
    container = re.fullmatch(r"(?:containers|initContainers|ephemeralContainers)\[\*\]\.(.+)",relative)
    if container:
        return {
            "env[*].valueFrom.secretKeyRef": ("Secret","name"),
            "env[*].valueFrom.configMapKeyRef": ("ConfigMap","name"),
            "env[*].valueFrom.fieldRef": ("PodField","fieldPath"),
            "env[*].valueFrom.resourceFieldRef": ("ContainerResource","resource"),
            "envFrom[*].secretRef": ("Secret","name"),
            "envFrom[*].configMapRef": ("ConfigMap","name")
        }.get(container.group(1))
    return {
        "volumes[*].secret": ("Secret","secretName"),
        "volumes[*].configMap": ("ConfigMap","name"),
        "volumes[*].projected.sources[*].secret": ("Secret","name"),
        "volumes[*].projected.sources[*].configMap": ("ConfigMap","name"),
        "volumes[*].persistentVolumeClaim": ("PersistentVolumeClaim","claimName"),
        "imagePullSecrets[*]": ("Secret","name")
    }.get(relative)


def expected(node, pod, image_values, path="", start=None):
    start = start or node.start_mark
    extent = marks(start, end_mark(node))
    relative = path.removeprefix(pod) if pod and path.startswith(pod) else ""
    if isinstance(node, mapping):
        folded = Counter(k.value.casefold() for k,v in node.value if isinstance(k, scalar))
        if any(not isinstance(k, scalar) or k.value == "<<" or not k.tag.endswith(":str") for k,v in node.value):
            yield path, "unknown", extent, ()
            return
        ref = reference_slot(relative)
        if ref and all(v==1 for v in folded.values()):
            kind, id_field = ref
            value = text(keys(node).get(id_field))
            if value and not expr.search(value):
                yield path, "reference", extent, (kind+"/"+value,)
        used = set()
        for key, child in node.value:
            named = join(path,key.value)
            if folded[key.value.casefold()] > 1:
                if named not in used:
                    yield named, "unknown", marks(key.start_mark,end_mark(child)), ()
                    used.add(named)
            else:
                yield from expected(child, pod, image_values, named, key.start_mark)
    if isinstance(node, sequence):
        for child in node.value:
            yield from expected(child, pod, image_values, path+"[*]")
    if isinstance(node, (mapping, sequence)) and not node.value:
        yield path, "literal", extent, ()
    if isinstance(node, scalar):
        cls = "expression" if expr.search(node.value) else "literal"
        if re.fullmatch(r"(?:containers|initContainers|ephemeralContainers)\[\*\]\.image",relative) and node.tag.endswith(":str"):
            parts = image_parts(node.value)
            cls = parts["value_class"]
            for field in image_fields:
                projection = path+"."+field
                admitted = parts["pin_class"] != "unknown"
                image_values[projection,extent] = parts[field] if admitted else None
                yield projection, "literal" if admitted else "unknown", extent, ()
        yield path, cls, extent, ()


def span(value):
    return tuple(value[k] for k in ("start_line","start_col","end_line","end_col"))


def key_span(resource):
    return span(resource["span"])[:2]


def without_values(result):
    return {**result, "resources": [
        {**resource, "attrs": [{k:v for k,v in attribute.items() if k!="value"}
                               for attribute in resource["attrs"]]}
        for resource in result["resources"]
    ]}


def classify(readings, differences, label, path):
    readings[label] += 1
    differences[label].append(path)


def authored_occurrences(raw):
    admitted = {}
    dropped = {}
    for site, node in authored(raw):
        bounds = marks(node.start_mark, end_mark(node))
        api, kind, name, _ = identity(node)
        if not all((api, kind, name)) or any(expr.search(text) for text in (api, kind, name)):
            dropped[site] = bounds
            continue
        start = bounds[:2]
        if start in admitted:
            raise ValueError("duplicate authored occurrence start")
        admitted[start] = node
    return admitted, dropped


def take_occurrence(source, start):
    # A repeat at the same position cannot earn a second native occurrence.
    return source.pop(start, None)


def check_outputs(file, bare, values):
    if bare["path"] != file or values["path"] != file:
        raise ValueError(f"misrouted resource file {file}")
    if bare["error"] != values["error"]:
        raise ValueError(f"resource error changed with -values on {file}")
    if bare["error"]:
        no_reader = (f"iac: no reader for {file}: it is not Terraform or OpenTofu "
                     "(.tf, .tofu, .tf.json), CloudFormation (a YAML or JSON template) or Pulumi.yaml")
        if bare["error"] != no_reader:
            raise ValueError(f"expected documented no-reader refusal on {file}")
        if bare.get("result") is not None or values.get("result") is not None:
            raise ValueError(f"refused resource file returned a result on {file}")
        return
    if bare["result"] != without_values(values["result"]):
        raise ValueError(f"mode changed resource provenance or default exposed a value on {file}")
    for resource in values["result"]["resources"]:
        for attr in resource["attrs"]:
            path = attr["path"]
            if "value" in attr and (
                re.match(r"^(data|stringData|binaryData)(?:$|[.\[])", path)
                or ".annotations" in path
                or re.search(r"\.(command|args)\[\*\]|\.env\[\*\]\.value$", path)
            ):
                raise ValueError(f"withheld payload value on {file}:{span(attr['span'])[:2]}")


def check_drops(file, result, dropped):
    if Counter(x["name"] for x in result["dropped"]) != Counter(dropped.keys()):
        raise ValueError(f"typed drop coverage differs on {file}")
    unsupported = Counter(
        span(gap["span"]) for gap in result["evidence"]["unknowns"]
        if gap["code"] == "unsupported-form" and gap["span"]["file"] == file
    )
    if Counter(dropped.values()) - unsupported:
        raise ValueError(f"typed drop lacks authored span evidence on {file}")


def compare_occurrences(scope, file, raw, bare, values, counts, residue, *, partial=False):
    source, dropped = authored_occurrences(raw)
    result = bare["result"]
    check_drops(file, result, dropped)
    counts["dropped"] += len(dropped)
    unknowns = Counter(dropped.values())
    seen = Counter()
    file_agrees = True
    for resource, disclosed in zip(result["resources"], values["result"]["resources"], strict=True):
        at = key_span(resource)
        if resource["span"]["file"] != file:
            raise ValueError(f"resource span belongs to a different file on {scope}:{at}")
        node = take_occurrence(source, at)
        if node is None:
            classify(counts, residue, "occurrence_start_mismatch", f"{scope}:{at}")
            file_agrees = False
            continue
        want = identity(node)
        fields = {a["path"]: a for a in disclosed["attrs"]}
        ns = fields.get("metadata.namespace", {}).get("value")
        if (resource["type"], resource["name"], ns) != (want[0]+"/"+want[1], want[2], want[3]):
            classify(counts, residue, "occurrence_identity_mismatch", f"{scope}:{at}")
            file_agrees = False
        else:
            seen[want] += 1
            counts["occurrence_identity_and_start_match"] += 1
        if marks(node.start_mark, end_mark(node)) != span(resource["span"]):
            classify(counts, residue, "occurrence_end_mismatch", f"{scope}:{at}")
            file_agrees = False
        image_values = {}
        wa = Counter(expected(node, pod_root(want[0], want[1]), image_values))
        for (path, cls, bounds, _), n in wa.items():
            if cls == "unknown" and (path, bounds) not in image_values:
                unknowns[bounds] += n
        ga = Counter()
        for attr, projected in zip(resource["attrs"], disclosed["attrs"], strict=True):
            loc = span(attr["span"])
            if attr["span"]["file"] != file:
                raise ValueError(f"attribute span belongs to a different file on {scope}:{loc[:2]}")
            path, cls = attr["path"], attr["class"]
            if cls == "reference":
                counts["reference_attrs"] += 1
            if (path, loc) in image_values:
                counts["image_parts"] += 1
                expected_part = image_values[path,loc]
                if projected.get("value") != expected_part or ("value" in projected) != (expected_part is not None):
                    classify(counts, residue, "image_part_value_mismatch", f"{scope}:{loc[:2]}")
                    file_agrees = False
            ga[path, cls, loc, tuple(attr["refs"])] += 1
        common = wa & ga
        counts["authored_attr_exact"] += common.total()
        if wa != ga:
            file_agrees = False
        for label, diff in (("authored_attr_missed", wa-common), ("authored_attr_extra", ga-common)):
            for (_, cls, bounds, _), n in diff.items():
                counts[label] += n
                # Arbitrary keys and values can be payloads. Log locations and classes.
                residue[label].append((scope, bounds, cls))
    for at in source:
        classify(counts, residue, "occurrence_missing", f"{scope}:{at}")
        file_agrees = False
    if partial:
        reported = Counter(span(gap["span"]) for gap in result["evidence"]["unknowns"])
        if unknowns != reported:
            raise ValueError(f"partial resource gaps differ from authored spans on {scope}")
    return file_agrees, seen


# Fixed populations for the six pinned subjects, before either reader runs.
subject_populations = {
    "d6b8cd27eacb51e651a1aa6f7c190a28713eff6e": (250, 243, 272),
    "38e7348eb289eb5b87c0c6e8cb19ced0449dc389": (15, 15, 41),
    "190ae921b848ec010b8be4457533837ed8fce258": (46, 46, 122),
    "ca6c2a65454737236fb7a937bd9b17e42b07e9de": (88, 88, 114),
    "0a5901f3c64f11e92e487799b8da3f00cca37515": (33, 32, 53),
    "799f3d73b5adf5758c3119c9201d9f417accb6d0": (95, 95, 131),
}
population_fields = ("files", "native_accepted_files", "native_objects")
expected_counts = {
    "files": 527, "native_accepted_files": 519, "native_objects": 733,
    "occurrence_identity_and_start_match": 731, "dropped": 2,
    "native_rejected_partial": 5, "native_rejected_refused": 3,
    "native_empty_file": 1, "record_agreement_files": 516,
    "partial_occurrence_identity_and_start_match": 3, "partial_dropped": 2,
}
expected_residue = {
    "native_empty_file": ["1/_archived/newrelic/newrelic-config.yaml"],
    "native_object_expression_name": ["1/_archived/storage/vitess/vttablet-pod-template.yaml"],
    "native_object_missing_name": ["2/kubernetes-manifests/kustomization.yaml"],
    "native_rejected_partial": [
        "1/_archived/newrelic-infrastructure/newrelic-config-template.yaml",
        "1/_archived/newrelic/newrelic-config-template.yaml",
        "1/_archived/storage/vitess/etcd-controller-template.yaml",
        "1/_archived/storage/vitess/etcd-service-template.yaml",
        "1/_archived/storage/vitess/vtgate-controller-template.yaml",
    ],
    "native_rejected_refused": [
        "1/databases/cassandra/image/files/cassandra.yaml",
        "1/databases/cassandra/java/src/test/resources/cassandra.yaml",
        "5/docs/examples/customization/custom-errors/custom-default-backend.helm.values.yaml",
    ],
}


# Pinned kubectl 1.36.1 emits exit 1, no stdout and these diagnostics for
# the frozen refused inputs. Digests avoid returning any contents of stderr.
native_refusal_digests = {
    '1/_archived/newrelic-infrastructure/newrelic-config-template.yaml': '3cf733d8eec77ca8f82973e943245c44d525096fe68290f24847e233e2d7cfc7',
    '1/_archived/newrelic/newrelic-config-template.yaml': '3cf733d8eec77ca8f82973e943245c44d525096fe68290f24847e233e2d7cfc7',
    '1/_archived/storage/vitess/etcd-controller-template.yaml': '78afda0c7efcd5fca7b5f6e5a8ad7466ec329ff01e1456e38be500053312d64a',
    '1/_archived/storage/vitess/etcd-service-template.yaml': '7266dbfe66858fa7a2694b6db9572c6ac12afc17d3c1fc51f9fb5707a5ffbdd3',
    '1/_archived/storage/vitess/vtgate-controller-template.yaml': '78afda0c7efcd5fca7b5f6e5a8ad7466ec329ff01e1456e38be500053312d64a',
    '1/databases/cassandra/image/files/cassandra.yaml': '1b0bca4600c3784287560d5b6c1d31cc407bdd4864c4d035dd90f20ac6b1dabb',
    '1/databases/cassandra/java/src/test/resources/cassandra.yaml': '6efeca96990edb8605a70609b7d1a59463e714f5cf7bb40789f58102d4524685',
    '5/docs/examples/customization/custom-errors/custom-default-backend.helm.values.yaml': '40facb57653c0f4f4bf342d05fed1d7814809bedbe062ad6626333624be6332c',
}


def json_document(raw):
    try:
        return isinstance(json.loads(raw.decode("utf-8-sig")), (dict, list))
    except (UnicodeDecodeError, ValueError):
        return False


def native_refusal(scope, run):
    expected = native_refusal_digests.get(scope)
    if expected is None and run.returncode == 0:
        return False
    if expected is not None and run.returncode == 1 and not run.stdout and hashlib.sha256(run.stderr).hexdigest() == expected:
        return True
    raise ValueError(f"unexpected native outcome on {scope} (exit {run.returncode})")


def check_population(counts, subjects, residue):
    rows = [(row["pin"], tuple(row["counts"].get(k, 0) for k in population_fields)) for row in subjects]
    if rows != list(subject_populations.items()) or any(counts[k] != n for k, n in expected_counts.items()):
        raise RuntimeError("fixed resource census population differs")
    if {k: sorted(v) for k, v in residue.items()} != expected_residue:
        raise RuntimeError("unclassified resource comparison residue")


def main():
    global image_oracle
    lane, cli, scratch = [Path(x).resolve() for x in sys.argv[1:4]]
    proof = lane / "lx21"
    spec = importlib.util.spec_from_file_location("lx21_native", proof / "native-g3.py")
    native = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(native)
    binary = proof / "kubectl"
    if hashlib.sha256(binary.read_bytes()).hexdigest() != (proof / "kubectl.sha256").read_text().strip():
        raise ValueError("kubectl checksum mismatch")
    env = {"PATH": "/usr/bin:/bin", "HOME": str(scratch / "home"), "KUBECONFIG": "/dev/null",
           "HTTP_PROXY": "http://127.0.0.1:1", "HTTPS_PROXY": "http://127.0.0.1:1"}
    image_oracle = proof / "native-image-parts"
    all_counts = Counter()
    json_files = 0
    subjects = []
    residue = defaultdict(list)
    pins = json.loads((proof / "pins-with-scopes.json").read_text())
    if [pin["sha"] for pin in pins] != list(subject_populations):
        raise ValueError("fixed resource census subject pins differ")
    for index, pin in enumerate(pins, 1):
        checkout = proof / "corpus" / str(index)
        scopes = [Path(s) for s in pin.get("scopes",[pin.get("subpath",".")])]
        inputs = list(native.pinned_files(checkout, pin["sha"], scopes))
        files = [str(path) for path, _ in inputs]
        root = scratch / str(index)
        root.mkdir(parents=True, exist_ok=True)
        for file, data in inputs:
            json_files += json_document(data)
            target = root / file
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)
        reads = []
        for mode in ([], ["-values"]):
            run = subprocess.run([cli,"resources","-root",root,*mode,*files],
                                 capture_output=True,timeout=180)
            if run.returncode not in (0,1):
                raise ValueError(f"unexpected CLI exit {run.returncode}")
            reads.append(json.loads(run.stdout)["files"])
        counts = Counter()
        for (file, raw), bare, values in zip(inputs, *reads, strict=True):
            file = str(file)
            scope = f"{index}/{file}"
            counts["files"] += 1
            run = subprocess.run([binary,"annotate","--local","--dry-run=client","-o","json","-f","-",
                                  "oracle.example.invalid/read=true"],input=raw,env=env,capture_output=True,timeout=20)
            check_outputs(file, bare, values)
            if native_refusal(scope, run):
                if bare["error"]:
                    state = "native_rejected_refused"
                elif bare["result"]["evidence"]["unread"] == [file] and not bare["result"]["evidence"]["read"]:
                    state = "native_rejected_partial"
                    result = bare["result"]
                    unknowns = result["evidence"]["unknowns"]
                    if result["syntax_errors"] != 0 or not unknowns or not all(
                        gap["code"] == "unsupported-form" and gap["span"]["file"] == file
                        for gap in unknowns
                    ):
                        raise ValueError(f"partial resource result lacks typed unread evidence on {scope}")
                    partial = Counter()
                    agrees, _ = compare_occurrences(scope, file, raw, bare, values, partial, residue, partial=True)
                    if not agrees:
                        raise ValueError(f"partial resource occurrences differ on {scope}")
                    counts.update({"partial_"+k: n for k, n in partial.items()})
                else:
                    state = "native_rejected_authored_read"
                classify(counts, residue, state, scope)
                continue
            counts["native_accepted_files"] += 1
            native_ids = Counter(map(native_identity, native.objects(run.stdout.decode())))
            counts["native_objects"] += native_ids.total()
            if bare["error"]:
                label = "accepted_file_refused" if native_ids else "native_empty_file"
                classify(counts, residue, label, scope)
                continue
            file_agrees, seen = compare_occurrences(scope, file, raw, bare, values, counts, residue)
            if file_agrees and native_ids == seen and not bare["result"]["dropped"]:
                counts["record_agreement_files"] += 1
            for k,n in (native_ids-seen).items():
                if not k[2]:
                    label = "native_object_missing_name"
                elif expr.search(k[2]):
                    label = "native_object_expression_name"
                else:
                    label = "native_object_unmatched"
                counts[label] += n
                residue[label].append(scope)
            for k,n in (seen-native_ids).items():
                counts["product_identity_extra"] += n
                residue["product_identity_extra"].append(scope)
        subjects.append({"pin":pin["sha"],"counts":dict(counts)})
        print(index,dict(counts),flush=True)
        all_counts.update(counts)
    check_population(all_counts, subjects, residue)
    if json_files != 0:
        raise ValueError(f"the frozen YAML replay contains {json_files} JSON files")
    print(f"JSON files {json_files}/{all_counts['files']}", flush=True)
    doc = {"subjects":subjects,"counts":dict(all_counts),"residue":dict(residue)}
    (scratch / "comparison.json").write_text(json.dumps(doc,indent=2,sort_keys=True)+"\n")
    print("total", json.dumps(doc["counts"],sort_keys=True),flush=True)


if __name__ == "__main__":
    main()

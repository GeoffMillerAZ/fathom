"""Project source declarations from pinned Kubernetes objects without cluster access."""

from collections import Counter
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile


def objects(data):
    decoder = json.JSONDecoder()
    rest = data.lstrip()
    while rest:
        obj, end = decoder.raw_decode(rest)
        yield obj
        rest = rest[end:].lstrip()


def selected_fields(obj, names):
    return {field: obj[field] for field in names if field in obj}


def declarations(obj):
    kind = obj.get("kind")
    spec = obj.get("spec") or {}
    if not isinstance(spec, dict):
        return
    if kind == "NetworkPolicy":
        if "podSelector" in spec:
            yield "network-policy-pod-selector", ["spec", "podSelector"], spec["podSelector"]
        for direction, peer in (("ingress", "from"), ("egress", "to")):
            for rule_index, rule in enumerate(spec.get(direction) or ()):
                for index, candidate in enumerate(rule.get(peer) or ()):
                    for field, name in (("podSelector", "pod"), ("namespaceSelector", "namespace")):
                        if field in candidate:
                            path = ["spec", direction, rule_index, peer, index, field]
                            yield f"network-policy-{direction}-{name}-selector", path, candidate[field]
    elif kind == "PodDisruptionBudget" and "selector" in spec:
        yield "disruption-budget-selector", ["spec", "selector"], spec["selector"]
    elif kind == "HorizontalPodAutoscaler" and spec.get("scaleTargetRef"):
        yield "autoscaler-target", ["spec", "scaleTargetRef"], selected_fields(
            spec["scaleTargetRef"], ("apiVersion", "kind", "name"))
    elif kind == "StatefulSet" and spec.get("serviceName"):
        yield "statefulset-service", ["spec", "serviceName"], {"name": spec["serviceName"]}

    if kind in ("RoleBinding", "ClusterRoleBinding"):
        if obj.get("roleRef"):
            yield "role-ref", ["roleRef"], selected_fields(obj["roleRef"], ("apiGroup", "kind", "name"))
        for index, subject in enumerate(obj.get("subjects") or ()):
            subject_kind = (subject.get("kind") or "unknown").lower()
            yield f"subject-{subject_kind}", ["subjects", index], selected_fields(
                subject, ("apiGroup", "kind", "name", "namespace"))

    prefix = ["spec"]
    if kind == "CronJob":
        prefix += ["jobTemplate", "spec", "template", "spec"]
    elif kind != "Pod":
        prefix += ["template", "spec"]
    pod = obj
    for key in prefix:
        pod = pod.get(key) or {}
    for i, volume in enumerate(pod.get("volumes") or ()):
        if pvc := volume.get("persistentVolumeClaim"):
            yield "persistent-volume-claim", prefix + ["volumes", i, "persistentVolumeClaim"], selected_fields(
                pvc, ("claimName",))


def mapping(value):
    return value if isinstance(value, dict) else {}


def mappings(value):
    return [mapping(entry) for entry in value] if isinstance(value, list) else []


def gateway_backends(spec):
    def service(path, backend):
        if (backend.get("kind", "Service") == "Service" and backend.get("group", "") == ""
                and backend.get("name")):
            yield "route-backend", path + ["name"], selected_fields(backend, ("name", "namespace"))

    def mirrors(path, owner):
        for i, entry in enumerate(mappings(owner.get("filters"))):
            mirror = mapping(entry.get("requestMirror"))
            yield from service(path + ["filters", i, "requestMirror", "backendRef"], mapping(mirror.get("backendRef")))

    for i, rule in enumerate(mappings(spec.get("rules"))):
        prefix = ["spec", "rules", i]
        yield from mirrors(prefix, rule)
        for j, backend in enumerate(mappings(rule.get("backendRefs"))):
            path = prefix + ["backendRefs", j]
            yield from service(path, backend)
            yield from mirrors(path, backend)


def pod_specs(obj):
    gvk = obj.get("apiVersion"), obj.get("kind")
    spec = mapping(obj.get("spec"))
    if gvk == ("v1", "Pod"):
        yield ["spec"], spec
    elif gvk in {("apps/v1", "Deployment"), ("apps/v1", "StatefulSet"), ("apps/v1", "DaemonSet"),
                 ("apps/v1", "ReplicaSet"), ("batch/v1", "Job"), ("batch/v1", "CronJob"),
                 ("extensions/v1beta1", "DaemonSet"), ("v1", "ReplicationController")}:
        prefix = ["spec"]
        if gvk == ("batch/v1", "CronJob"):
            prefix += ["jobTemplate", "spec"]
            spec = mapping(mapping(spec.get("jobTemplate")).get("spec"))
        yield prefix + ["template", "spec"], mapping(mapping(spec.get("template")).get("spec"))


def legacy_declarations(obj):
    kind, version = obj.get("kind"), obj.get("apiVersion")
    spec = mapping(obj.get("spec"))
    if ((version == "gateway.networking.k8s.io/v1"
         and kind in {"HTTPRoute", "GRPCRoute", "TCPRoute", "UDPRoute", "TLSRoute"})
            or (kind == "TLSRoute" and version in {"gateway.networking.k8s.io/v1alpha2",
                                                  "gateway.networking.k8s.io/v1alpha3"})):
        yield from gateway_backends(spec)
    if kind == "Service" and isinstance(spec.get("selector"), dict):
        yield "selects", ["spec", "selector"], {"matchLabels": spec["selector"]}
    if kind == "Service" and obj.get("apiVersion") == "v1":
        for i, port in enumerate(mappings(spec.get("ports"))):
            name = port.get("targetPort")
            if isinstance(name, str) and name:
                yield "target-port", ["spec", "ports", i, "targetPort"], {
                    "name": name, "matchLabels": mapping(spec.get("selector"))}
    if kind == "Ingress" and obj.get("apiVersion") == "networking.k8s.io/v1":
        for i, tls in enumerate(mappings(spec.get("tls"))):
            if name := tls.get("secretName"):
                yield "secret_ref", ["spec", "tls", i, "secretName"], {"name": name}
        backends = [(["spec", "defaultBackend"], mapping(spec.get("defaultBackend")))]
        for i, rule in enumerate(mappings(spec.get("rules"))):
            for j, path in enumerate(mappings(mapping(rule.get("http")).get("paths"))):
                backends.append((["spec", "rules", i, "http", "paths", j, "backend"], mapping(path.get("backend"))))
        for path, backend in backends:
            if name := mapping(backend.get("service")).get("name"):
                yield "ingress-backend", path + ["service", "name"], {"name": name}
    # The monitoring resources declare this field on the resource itself.
    # Their spec is not a PodSpec.
    if version == "monitoring.coreos.com/v1" and kind in {"Alertmanager", "Prometheus"}:
        if name := spec.get("serviceAccountName"):
            yield "service_account", ["spec", "serviceAccountName"], {"name": name}
    for prefix, pod in pod_specs(obj):
        # An explicitly empty alias is a written but unreadable reference.
        if name := pod.get("serviceAccountName"):
            yield "service_account", prefix + ["serviceAccountName"], {"name": name}
        elif "serviceAccount" in pod:
            yield "service_account", prefix + ["serviceAccount"], {"name": pod["serviceAccount"]}
        for i, volume in enumerate(mappings(pod.get("volumes"))):
            for source, field, edge in (("configMap", "name", "config_map_ref"), ("secret", "secretName", "secret_ref"),
                                        ("azureFile", "secretName", "secret_ref")):
                if name := mapping(volume.get(source)).get(field):
                    yield edge, prefix + ["volumes", i, source, field], {"name": name}
            for source in ("cephfs", "iscsi", "rbd", "scaleIO"):
                if name := mapping(mapping(volume.get(source)).get("secretRef")).get("name"):
                    yield "secret_ref", prefix + ["volumes", i, source, "secretRef", "name"], {"name": name}
        for group in ("containers", "initContainers"):
            for index, container in enumerate(mappings(pod.get(group))):
                for i, entry in enumerate(mappings(container.get("envFrom"))):
                    for source, edge in (("configMapRef", "config_map_ref"), ("secretRef", "secret_ref")):
                        if name := mapping(entry.get(source)).get("name"):
                            yield edge, prefix + [group, index, "envFrom", i, source, "name"], {"name": name}
                for i, entry in enumerate(mappings(container.get("env"))):
                    owner = mapping(entry.get("valueFrom"))
                    for source, edge in (("configMapKeyRef", "config_map_ref"), ("secretKeyRef", "secret_ref")):
                        if name := mapping(owner.get(source)).get("name"):
                            yield edge, prefix + [group, index, "env", i, "valueFrom", source, "name"], {"name": name}


def object_images(obj):
    prefixes = [
        ["spec"], ["spec", "template", "spec"],
        ["spec", "jobTemplate", "spec", "template", "spec"],
    ]
    images = []
    for prefix in prefixes:
        at = obj
        for key in prefix:
            at = at.get(key) if isinstance(at, dict) else None
        if not isinstance(at, dict):
            continue
        for list_name in ("initContainers", "containers"):
            group = at.get(list_name) or []
            if not isinstance(group, list):
                continue
            for i, container in enumerate(group):
                image = container.get("image") if isinstance(container, dict) else None
                if isinstance(image, str) and image:
                    images.append({"field": ".".join(prefix + [list_name, str(i), "image"]), "image": image})
    return images


def graph_object(index, file, ordinal, obj):
    owner = selected_fields(obj, ("apiVersion", "kind"))
    metadata = obj.get("metadata") or {}
    owner.update(selected_fields(metadata, ("namespace", "name")))
    kind = owner.get("kind")
    spec = obj.get("spec") or {}
    if kind == "CronJob":
        spec = ((spec.get("jobTemplate") or {}).get("spec") or {})
    template = spec.get("template") if isinstance(spec, dict) else None
    labels = metadata.get("labels") if kind in {"Namespace", "Pod"} else None
    if isinstance(template, dict):
        labels = (template.get("metadata") or {}).get("labels")
    # Named targetPort truth comes from the API-decoded pod template, independently
    # of the source field paths and the reader's flattened port facts.
    ports = {port["name"] for _, pod in pod_specs(obj) for container in pod.get("containers") or []
             for port in container.get("ports") or [] if port.get("name")}
    record = {
        "subject": index, "file": file.as_posix(), "ordinal": ordinal, "pod_ports": sorted(ports),
        "owner": owner, "pod_template": isinstance(template, dict),
        "labels": labels, "images": object_images(obj),
    }
    if (kind == "Kustomization" and owner.get("apiVersion") == "kustomize.config.k8s.io/v1beta1"
            and set(obj) <= {"kind", "apiVersion", "metadata", "resources"}):
        record["plain_resources"] = obj.get("resources")
    return record


def pinned_files(repo, sha, scopes):
    revision = subprocess.check_output(["git", "-C", repo, "rev-parse", "HEAD"], text=True).strip()
    if revision != sha or subprocess.check_output(["git", "-C", repo, "status", "--porcelain"]):
        raise RuntimeError("expected a clean pinned Kubernetes subject")
    tree = subprocess.check_output(["git", "-C", repo, "ls-tree", "-r", "-z", sha])
    for entry in filter(None, tree.split(b"\0")):
        info, raw_path = entry.split(b"\t", 1)
        mode, _, blob = info.decode().split()
        file = Path(raw_path.decode())
        if mode not in {"100644", "100755"} or not any(file.is_relative_to(scope) for scope in scopes):
            continue
        if file.suffix.lower() not in {".yaml", ".yml"}:
            continue
        raw = subprocess.check_output(["git", "-C", repo, "cat-file", "blob", blob])
        if raw != (repo / file).read_bytes():
            raise RuntimeError("working bytes differ from the pinned blob")
        yield file, raw


def project(base, output, graph_output=None, legacy_output=None, refusal_output=None):
    binary = base / "kubectl"
    with binary.open("rb") as stream:
        digest = hashlib.file_digest(stream, "sha256").hexdigest()
    if digest != (base / "kubectl.sha256").read_text().strip():
        raise RuntimeError("pinned kubectl binary checksum mismatch")
    home = base / "home"
    home.mkdir(exist_ok=True)
    env = {"PATH": "/usr/bin:/bin", "KUBECONFIG": "/dev/null", "HOME": str(home)}
    total = Counter()
    graph_objects = []
    legacy_sites = []
    refusals = []
    with tempfile.TemporaryDirectory(prefix="lx21-pinned-") as scratch, output.open("w") as records:
        for index, pin in enumerate(json.loads((base / "pins-with-scopes.json").read_text()), 1):
            repo = base / "corpus" / str(index)
            counts = Counter()
            scopes = [Path(scope) for scope in pin.get("scopes", [pin.get("subpath", ".")])]
            for file, raw in pinned_files(repo, pin["sha"], scopes):
                counts["files"] += 1
                snapshot = Path(scratch) / ("input" + file.suffix.lower())
                snapshot.write_bytes(raw)
                run = subprocess.run(
                    [binary, "annotate", "--local", "--dry-run=client", "-o", "json", "-f", snapshot,
                     "oracle.example.invalid/read=true"],
                    env=env, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, timeout=15)
                if run.returncode:
                    counts["native-rejected"] += 1
                    if refusal_output:
                        refusals.append({"subject": index, "file": file.as_posix()})
                    continue
                for ordinal, obj in enumerate(objects(run.stdout.decode()), 1):
                    counts["native-objects"] += 1
                    if graph_output:
                        graph_objects.append(graph_object(index, file, ordinal, obj))
                    owner = selected_fields(obj, ("apiVersion", "kind"))
                    owner.update(selected_fields(obj.get("metadata") or {}, ("namespace", "name")))
                    if legacy_output:
                        for family, field, value in legacy_declarations(obj):
                            legacy_sites.append({"subject": index, "file": file.as_posix(), "ordinal": ordinal,
                                                 "owner": owner, "edge": family, "field": field, "target": value})
                    for family, field, value in declarations(obj):
                        counts[family] += 1
                        entry = {"subject": index, "file": file.as_posix(), "ordinal": ordinal,
                                 "owner": owner, "edge": family, "field": field, "target": value}
                        records.write(json.dumps(entry, sort_keys=True) + "\n")
            total.update(counts)
            print(index, json.dumps(counts, sort_keys=True), flush=True)
    if graph_output:
        graph_output.write_text(json.dumps(graph_objects, sort_keys=True) + "\n")
    if legacy_output:
        legacy_output.write_text(json.dumps(legacy_sites, sort_keys=True) + "\n")
    if refusal_output:
        refusal_output.write_text(json.dumps(refusals, sort_keys=True) + "\n")
    print("pooled", json.dumps(total, sort_keys=True), flush=True)


if __name__ == "__main__":
    project(*(Path(arg).resolve() for arg in sys.argv[1:]))

"""Compare Kubernetes source graph outcomes using local kubectl objects and API selectors."""

from collections import Counter, defaultdict
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import tempfile


def end(path, owner):
    name = "/".join(owner[key] for key in ("kind", "namespace", "name") if owner.get(key))
    stem = path.rsplit("/", 1)[-1].rsplit(".", 1)[0]
    return path, f"{stem}.{name}"


def gv(api_version):
    return tuple(api_version.split("/", 1)) if "/" in api_version else ("", api_version)


def object_targets(site, objects):
    edge, owner, target = site["edge"], site["owner"], site["target"]
    kind, name = target.get("kind"), target.get("name")
    namespace, group, version = owner.get("namespace"), "", ""
    if edge == "autoscaler-target":
        group, version = gv(target["apiVersion"])
    elif edge == "route-backend":
        # A cross-namespace reference requires additional permission evidence.
        if target.get("namespace", namespace) != namespace:
            return [], "needs-render"
        kind, version = "Service", "v1"
    elif edge in {"statefulset-service", "ingress-backend"}:
        kind, version = "Service", "v1"
    elif edge == "persistent-volume-claim":
        kind, name, version = "PersistentVolumeClaim", target["claimName"], "v1"
    elif edge == "role-ref":
        group = target["apiGroup"]
        if kind == "ClusterRole":
            namespace = ""
    elif edge == "subject-serviceaccount":
        namespace = target.get("namespace")
        version = "v1"
    elif edge in {"service_account", "config_map_ref", "secret_ref"}:
        kind = {"service_account": "ServiceAccount", "config_map_ref": "ConfigMap", "secret_ref": "Secret"}[edge]
        version = "v1"
    else:
        return [], "target-not-in-tree"
    if edge == "service_account" and not name:
        return [], "unreadable"
    if not namespace and kind != "ClusterRole":
        return [], "needs-render"
    matches = []
    unplaced = False
    for obj in objects:
        identity = obj["owner"]
        actual_group, actual_version = gv(identity.get("apiVersion", ""))
        if (actual_group == group and (not version or actual_version == version)
                and identity.get("kind") == kind and identity.get("name") == name):
            if identity.get("namespace", "") == namespace:
                matches.append(end(obj["file"], identity))
            elif not identity.get("namespace"):
                unplaced = True
    if not matches and unplaced:
        return [], "needs-render"
    return ([], "ambiguous") if len(matches) > 1 else (matches, "target-not-in-tree")


def labels_match(binary, selector, candidates):
    query = [{"Selector": selector, "Labels": obj["labels"] or {}} for obj in candidates]
    verdicts = json.loads(subprocess.check_output([binary], input=json.dumps(query).encode()))
    if any(v["Invalid"] for v in verdicts):
        return [], "unreadable"
    return [obj for obj, verdict in zip(candidates, verdicts, strict=True) if verdict["Matched"]], ""


def selector_targets(site, objects, selector_bin, peer):
    edge, owner, selector = site["edge"], site["owner"], site["target"]
    namespace = owner.get("namespace")
    port = None
    if edge == "target-port":
        port = selector["name"]
        if not selector["matchLabels"]:
            return [], "target-not-in-tree"
        selector = {"matchLabels": selector["matchLabels"]}
    core_service = edge == "selects"
    if core_service:
        if not selector.get("matchLabels"):
            return [], "target-not-in-tree"
        namespace = namespace or "default"
    namespaces = [o for o in objects if o["owner"].get("kind") == "Namespace" and o["owner"].get("apiVersion") == "v1"]
    if edge.endswith("-namespace-selector"):
        matching, reason = labels_match(selector_bin, selector, namespaces)
        return [end(o["file"], o["owner"]) for o in matching], reason or "target-not-in-tree"
    if not peer and not namespace:
        return [], "needs-render"
    if edge == "disruption-budget-selector" and owner["apiVersion"] == "policy/v1beta1" and not selector:
        return [], "target-not-in-tree"
    workload_set = [o for o in objects if (o["owner"].get("namespace") or core_service) and (
        (o["owner"].get("kind") == "Pod" and o["owner"].get("apiVersion") == "v1") or o["pod_template"])]
    if not peer:
        workload_set = [o for o in workload_set if (o["owner"].get("namespace") or "default") == namespace]
    matching, reason = labels_match(selector_bin, selector, workload_set)
    if reason:
        return [], reason
    if port:
        matching = [obj for obj in matching if port in obj["pod_ports"]]
    if peer and peer["target"]:
        ns_matches, reason = labels_match(selector_bin, peer["target"], namespaces)
        if reason:
            return [], reason
        visible = Counter(o["owner"]["name"] for o in namespaces)
        for obj in matching:
            count = visible[obj["owner"]["namespace"]]
            if count != 1:
                return [], "ambiguous" if count > 1 else "target-not-in-tree"
        wanted_ns = {ns["owner"]["name"] for ns in ns_matches}
        matching = [o for o in matching if o["owner"]["namespace"] in wanted_ns]
    return [end(o["file"], o["owner"]) for o in matching], "target-not-in-tree"


def resource_groups(files, objects):
    """The pinned cohort only needs plain, local resource lists. Refuse a wider scope."""
    roots = {path for path in files if Path(path).name in {"kustomization.yaml", "kustomization.yml"}}
    decoded = [obj for obj in objects if obj["file"] in roots]
    if Counter(obj["file"] for obj in decoded) != Counter(roots):
        raise RuntimeError("missing or duplicate Kustomization decode")
    groups = []
    for obj in decoded:
        path = obj["file"]
        resources = obj.get("plain_resources")
        if not isinstance(resources, list) or not resources:
            raise RuntimeError(f"ungraded Kustomization: {path}")
        group = set()
        for name in resources:
            if not isinstance(name, str) or Path(name).name != name or not name.endswith((".yaml", ".yml")):
                raise RuntimeError(f"ungraded resource path in {path}")
            child = str(Path(path).parent / name)
            if child not in files or child in group or child in roots:
                raise RuntimeError(f"missing, nested or duplicate resource in {path}")
            group.add(child)
        groups.append(group)
    return groups


def placement_outcomes(site, objects, selector_bin, groups):
    """Supplement the original comparison only where LP2-218 or LP2-235 applies."""
    edge, target, source = site["edge"], site["target"], site["file"]
    kinds = {"service_account": "ServiceAccount", "config_map_ref": "ConfigMap", "secret_ref": "Secret"}
    namespace = site["owner"].get("namespace")
    if edge not in kinds and edge not in {"selects", "target-port"}:
        return None
    if namespace and edge != "selects":
        return None

    def unknown(reason):
        return Counter({(("", ""), reason): 1})

    together = {source}
    for group in groups:
        if source in group:
            together.update(group)
    unplaced = [obj for obj in objects if not obj["owner"].get("namespace")
                and (edge == "target-port" or obj["file"] in together)]
    if edge in kinds:
        if not target.get("name"):
            return unknown("unreadable")
        matches = [obj for obj in unplaced if obj["owner"].get("apiVersion") == "v1"
                   and obj["owner"].get("kind") == kinds[edge] and obj["owner"].get("name") == target["name"]]
        if len(matches) > 1:
            return unknown("ambiguous")
    else:
        if not target.get("matchLabels"):
            return unknown("target-not-in-tree")
        # Never infer a namespace for an unplaced workload, even for an
        # explicitly default-namespaced Service.
        pool = objects if namespace else unplaced
        workloads = [obj for obj in pool if obj["pod_template"] or (
            obj["owner"].get("kind") == "Pod" and obj["owner"].get("apiVersion") == "v1")]
        matches, reason = labels_match(selector_bin, {"matchLabels": target["matchLabels"]}, workloads)
        if reason:
            return unknown(reason)
        if namespace:
            placed = [o for o in matches if o["owner"].get("namespace") == namespace]
            if placed:
                return Counter((end(o["file"], o["owner"]), "") for o in placed)
            return unknown("needs-render" if any(not o["owner"].get("namespace") for o in matches)
                           else "target-not-in-tree")
        if edge == "target-port":
            matches = [obj for obj in matches if target["name"] in obj["pod_ports"]]
    strategy = "port-name" if edge == "target-port" else "applied-together"
    return (Counter((end(o["file"], o["owner"]), "candidate:" + strategy) for o in matches)
            or unknown("needs-render"))


def compare_placement(subject, expected, actual):
    counts, residue = Counter(placement_sites=len(expected)), []
    for key in sorted(set(expected) | set(actual)):
        want, found = expected.get(key, Counter()), actual.get(key, Counter())
        if want != found:
            counts["placement_missing_rows"] += (want - found).total()
            counts["placement_extra_rows"] += (found - want).total()
            residue.append({"subject": subject, "site": key, "expected": list(want.elements()),
                            "actual": list(found.elements())})
            continue
        counts["placement_exact_sites"] += 1
        for (_, reason), n in want.items():
            status = "candidate" if reason.startswith("candidate:") else "unknown" if reason else "linked"
            counts[f"placement_{status}_rows"] += n
    return counts, residue


def candidate_strategy(link):
    strategy, target = link.get("strategy"), link.get("to")
    if (not isinstance(strategy, str) or not strategy.strip() or link.get("reason")
            or not isinstance(target, dict) or not target.get("path") or not target.get("key")):
        raise RuntimeError("candidate needs a strategy and a target without an unknown reason")
    return strategy


def normalized_row(link):
    origin = link["from"]
    # The same endpoint under a render assumption is not a resolved
    # declaration, even when its path and name happen to agree.
    reason = ("candidate:" + candidate_strategy(link) if link["status"] == "candidate"
              else link.get("reason", ""))
    target = link["to"]
    endpoint = (target["path"], target["key"]) if target else ("", "")
    return (origin["path"], origin["key"], link["edge"], link["line"]), (endpoint, reason)


def audit_link_rows(links, ledger):
    if set(ledger) != set(range(len(links))):
        raise RuntimeError("graph evidence must classify every emitted link site")
    counts = Counter(emitted=len(links))
    for index, link in enumerate(links):
        disposition, reason = ledger[index]
        if link["status"] == "unknown":
            if disposition != "unknown" or reason != link["reason"]:
                raise RuntimeError("unknown link reason differs from its emitted row")
            counts[f"public_unknown:{link['edge']}:{reason}"] += 1
        elif link["status"] == "candidate":
            if disposition != "candidate" or reason != candidate_strategy(link):
                raise RuntimeError("candidate strategy differs from its emitted row")
            counts[f"public_candidate:{link['edge']}:{reason}"] += 1
        elif link["status"] != "linked" or disposition not in {"resolved", "ungraded", "disagreed"}:
            raise RuntimeError("unexpected link evidence disposition")
        elif reason:
            counts[f"public_{disposition}:{reason}"] += 1
        counts[f"public_{disposition}"] += 1
    return counts


def score_link_rows(response, score_rows, expected, ungraded_keys, refusals, subject):
    # A selector can emit several endpoints. Each public row is counted
    # against its own exact outcome while declaration-level parity is retained.
    ledger = {}
    available = {key: outcomes.copy() for key, outcomes in expected.items()}
    for index, link in score_rows:
        key, outcome = normalized_row(link)
        if link["status"] == "unknown":
            ledger[index] = ("unknown", link["reason"])
        elif link["status"] == "candidate":
            ledger[index] = ("candidate", link["strategy"])
        elif key in ungraded_keys and (subject, outcome[0][0]) in refusals:
            ledger[index] = ("ungraded", "native-refused-target")
        elif key in available and available[key][outcome] > 0:
            available[key][outcome] -= 1
            ledger[index] = ("resolved", "")
        else:
            ledger[index] = ("disagreed", "no-native-endpoint")
    return audit_link_rows(json.loads(response)["links"], ledger)


def run(base, cli, positions, selector):
    spec = importlib.util.spec_from_file_location("native_g3", Path(__file__).with_name("native-g3.py"))
    all_native = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(all_native)
    g3_sites = [json.loads(l) for l in (base / "native-g3-records.jsonl").read_text().splitlines()]
    g3_edges = {site["edge"] for site in g3_sites}
    legacy_sites = json.loads((base / "native-legacy-sites.json").read_bytes())
    sites = g3_sites + legacy_sites
    objects = json.loads((base / "native-tree-objects.json").read_bytes())
    refusals = {(r["subject"], r["file"]) for r in json.loads((base / "native-refusals.json").read_bytes())}
    pooled = Counter()
    residue, placement_residue = [], []
    replay = base / "public-link-rows"
    replay.mkdir(exist_ok=True)
    for i, pin in enumerate(json.loads((base / "pins-with-scopes.json").read_text()), 1):
        native_sites = [s for s in sites if s["subject"] == i]
        native_objects = [o for o in objects if o["subject"] == i]
        site_paths = defaultdict(set)
        for s in native_sites:
            site_paths[s["file"]].add(".".join(map(str, s["field"])))
        with tempfile.TemporaryDirectory(prefix="lx21-graph-") as scratch:
            root = Path(scratch)
            repo = base / "corpus" / str(i)
            prefixes = [Path(scope) for scope in pin.get("scopes", [pin.get("subpath", ".")])]
            files = set()
            for file, raw in all_native.pinned_files(repo, pin["sha"], prefixes):
                files.add(file.as_posix())
                path = root / file
                path.parent.mkdir(exist_ok=True, parents=True)
                path.write_bytes(raw)
            queries = [{"Path": str(root / file), "Fields": sorted(fields)} for file, fields in site_paths.items()]
            locations = dict(zip(site_paths, json.loads(subprocess.check_output([positions], input=json.dumps(queries).encode())), strict=True))
            result = subprocess.run([cli, "links", "-root", root, "-family", "kubernetes"],
                                    stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=45)
            graph = json.loads(result.stdout)
            if graph["schema_version"] != 1:
                raise RuntimeError("unexpected links schema version")
            if result.returncode and b"links tree read incomplete; see skipped paths" not in result.stderr:
                raise RuntimeError("unexpected product graph failure")
            (replay / f"subject-{i}.json").write_bytes(result.stdout)
        actual = defaultdict(Counter)
        for link in graph["links"]:
            key, outcome = normalized_row(link)
            actual[key][outcome] += 1
        expected, current = defaultdict(Counter), defaultdict(Counter)
        groups = resource_groups(files, native_objects)
        paths = {(site["file"], site["ordinal"], tuple(site["field"])): site for site in native_sites}
        counts = Counter(native_sites=len(native_sites), partial_tree=int(bool(result.returncode)))
        for site in native_sites:
            owner = site["owner"]
            field = ".".join(map(str, site["field"]))
            position = []
            for record in locations[site["file"]]:
                if (record["Kind"], record["Name"], record["Namespace"], record["APIVersion"]) == (
                    owner["kind"], owner["name"], owner.get("namespace", ""), owner["apiVersion"]
                ) and field in record["Fields"]:
                    position.append(record["Fields"][field])
            if len(position) != 1:
                raise RuntimeError("missing or ambiguous native declaration line")
            key = (*end(site["file"], owner), site["edge"], position[0])
            if site["edge"].endswith("-selector") or site["edge"] in {"selects", "target-port"}:
                peer = paths.get((site["file"], site["ordinal"], (*site["field"][:-1], "namespaceSelector")))
                bindings, reason = selector_targets(site, native_objects, selector, peer)
            else:
                bindings, reason = object_targets(site, native_objects)
            original = (Counter((binding, "") for binding in bindings) if bindings
                        else Counter({(("", ""), reason): 1}))
            expected[key].update(original)
            placement = placement_outcomes(site, native_objects, selector, groups)
            current[key].update(original if placement is None else placement)
        placement_counts, differences = compare_placement(i, current, actual)
        counts.update(placement_counts)
        placement_residue.extend(differences)
        ungraded_keys = set()
        for key, want in expected.items():
            family = "g3" if key[2] in g3_edges else "legacy"
            found = actual.pop(key, Counter())
            if found == want:
                counts[family + "_sites_exact"] += 1
                if all(target[0] for target, reason in want):
                    counts[family + "_resolved_sites_exact"] += 1
                else:
                    counts[family + "_unknown_sites_exact"] += 1
                    reasons = sorted({reason for _, reason in want})
                    counts["unknown:" + ",".join(reasons)] += 1
            else:
                oracle_outcomes = Counter({outcome: count for outcome, count in found.items()
                                          if (i, outcome[0][0]) not in refusals})
                only_refused_targets = found != oracle_outcomes and (oracle_outcomes == want or
                    (not oracle_outcomes and want == Counter({(("", ""), "target-not-in-tree"): 1})))
                if only_refused_targets:
                    counts[family + "_ungraded_native_refused_target"] += 1
                    ungraded_keys.add(key)
                else:
                    counts[family + "_sites_disagreed"] += 1
                residue.append({"subject": i, "site": key, "expected": list(want.elements()),
                                "actual": list(found.elements()), "native_refused_target": only_refused_targets})
        for key, outcomes in actual.items():
            family = "g3" if key[2] in g3_edges else "legacy"
            counts["unexpected_" + family + "_sites"] += 1
            residue.append({"subject": i, "site": key, "expected": [], "actual": list(outcomes.elements())})
        counts.update(score_link_rows(result.stdout, enumerate(graph["links"]), expected, ungraded_keys, refusals, i))
        pooled.update(counts)
        print(i, json.dumps(counts, sort_keys=True), flush=True)
    (base / "placement-residue.json").write_text(json.dumps(placement_residue, indent=2) + "\n")
    (base / "native-tree-residue.json").write_text(json.dumps(residue, indent=2) + "\n")
    print("pooled", json.dumps(pooled, sort_keys=True), flush=True)


if __name__ == "__main__":
    run(*(Path(arg).resolve() for arg in sys.argv[1:]))

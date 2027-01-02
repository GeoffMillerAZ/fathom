"""Account for the whole projection, including work outside cell-next.

Only the native open facts have rank. A rank is an investigation order,
never an assignment. Links from views are related evidence to inspect,
not a new definition of the view's requirements.
"""

from inventory import check
from priority import prioritize

AXES = {
    "level",
    "cohort",
    "fact",
    "view",
    "join",
    "surface",
    "plan",
    "coverage",
    "contract",
    "client",
    "rules",
    "ecosystem",
}
KEEP = {
    "proven": "retain evidence",
    "inapplicable": "retain exclusion",
    "ceiling": "record deciding input",
    "blocked": "inspect block",
}


def account(rows, jobs, costs):
    states = {r["key"]: r["state"] for r in rows}
    check(len(states) == len(rows), "duplicate work item")
    items = {}
    for r in rows:
        key = r["key"]
        axis, subject, name = key.split("/")
        state = r["state"]
        check(axis in AXES and subject and name, "unknown work axis or missing identifier")
        check(state in KEEP or state in {"unknown", "partial"}, "unknown work state")
        item = items[key] = {"key": key, "state": state}
        if r.get("plan"):
            item["plan"] = r["plan"]
        if axis == "view":
            related = sorted({"fact/" + subject + "/" + n for n in r["needs"]})
            check(related and all(k in states for k in related), "missing fact for " + key)
            item["related"] = [k for k in related if states[k] not in ("proven", "inapplicable")]
        if state in KEEP:
            action = KEEP[state]
        elif axis == "fact":
            action = "run native baseline" if key in jobs else "assign band"
        elif axis == "view":
            action = "check view prerequisites" if item["related"] else "measure view"
        elif axis == "cohort":
            action = "identify version scheme" if name == "*" else "test enrolled constructs"
        elif axis == "join":
            action = "reconcile inventories"
        elif axis == "surface":
            action = "check applicability"
        elif axis == "plan":
            action = "check plan ownership"
        elif not r["target"]:
            action = "confirm target"
        elif axis == "level":
            action = "compare level" if r["registered"] else "check registration"
        else:
            action = "inspect support plan"
        item["next"] = action
    for i, job in enumerate(prioritize(rows, jobs, costs), 1):
        items[job["key"]].update(rank=i, priority=job)
    return [items[k] for k in sorted(items)]

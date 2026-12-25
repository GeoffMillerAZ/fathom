"""The marks TestConfigRangesAgreeWithNativeMarks replays.

python3 -I record.py FIXTURES PROTOC MAKE SCRATCH

Records, for each fixture, every place the native parser names at a path of the
kinds table. The reader under test is not run. SCRATCH is for protoc's output.
"""

import json
import os
import shutil
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
sys.dont_write_bytecode = True
import oracle  # noqa: E402

FIXTURES = {
    "template.yaml": "cloudformation", ".gitlab-ci.yml": "gitlab-ci", "openapi.yaml": "openapi",
    "playbook.yml": "ansible", "kyverno.yaml": "kyverno", "gatekeeper.yaml": "gatekeeper",
    "workflow.yaml": "argo", "flux.yaml": "flux", "composition.yaml": "crossplane",
    "rules.yml": "prometheus", "alertmanager.yml": "alertmanager", "otel-collector.yaml": "otel-collector",
    "envoy.yaml": "envoy", "traefik.yml": "traefik", "thing.proto": "protobuf",
    "nginx.conf": "nginx", "Makefile": "makefile",
}


def main():
    fixtures, protoc, make, scratch = [os.path.abspath(a) for a in sys.argv[1:5]]
    out = []
    for name, dialect in sorted(FIXTURES.items()):
        path = fixtures + "/" + name
        if dialect == "protobuf":
            places = oracle.proto_places(fixtures, name, protoc, scratch)
        elif dialect == "nginx":
            places = oracle.nginx_places(path)
        elif dialect == "makefile":
            # The sandbox of make_places reads nothing under the home directory.
            shutil.copy(path, scratch + "/" + name)
            places = oracle.make_places(scratch, name, make)
        else:
            places = oracle.yaml_places(open(path, encoding="utf-8").read(), oracle.KINDS[dialect])
        marks = sorted({(kind, p[0], p[1] or 0) for kind, found in places.items() for p in found})
        out.append(" " + json.dumps({"file": name, "dialect": dialect, "marks": marks}))
    with open(fixtures + "/marks.json", "w") as f:
        f.write("[\n" + ",\n".join(out) + "\n]\n")


if __name__ == "__main__":
    main()

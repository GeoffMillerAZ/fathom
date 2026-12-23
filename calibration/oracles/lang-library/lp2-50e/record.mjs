// Records the resource impact `cdk diff` reports for every changed property of
// the modified templates in the history of pinned public projects. Names, blob
// ids and verdicts only, never file text. Its output and the schema archive
// (schemas.py) are the oracle cache of the conformance test, which is not
// committed.
//
// Run from an empty directory that holds the pinned packages:
//   npm i --ignore-scripts @aws-cdk/cloudformation-diff@2.188.0 \
//     @aws-cdk/aws-service-spec@0.1.245 @aws-cdk/yaml-cfn@1.97.0
//   node record.mjs CLONES > CACHE/records.jsonl
//   python3 -I schemas.py CACHE
//   FATHOM_LP2_50E_ORACLE=CACHE go test ./pkg/lang/change -run TestForecastReplacements
// CLONES holds one clone of each project, named by its repository name.
import { execFileSync } from "node:child_process";
import { createRequire } from "node:module";
import { join } from "node:path";

const require = createRequire(join(process.cwd(), "x.js"));
const { fullDiff } = require("@aws-cdk/cloudformation-diff");
const { deserialize } = require("@aws-cdk/yaml-cfn");

// Each project is read back from a pinned head.
const projects = [
  ["aws-cloudformation/aws-cloudformation-templates", "a0f43bc6d20813052892546f445037cf84c75b54"],
  ["widdix/aws-cf-templates", "ff835c920eb32d0d2026eb2abbd6be3986f17f15"],
  ["aws-samples/ecs-refarch-cloudformation", "a257e226b33bd9d2a721e5afd9d7e8b66dbacfdc"],
  ["aws-samples/aws-refarch-wordpress", "ad192b9605b988643e8cb381fc7293da05d0ffad"],
  ["aws-samples/startup-kit-templates", "bfcb64fc58b19e47544e38a8c6fec6bb5d39348e"],
];
const clones = process.argv[2];
const git = (dir, args, input) =>
  execFileSync("git", ["-C", dir, ...args], { input, maxBuffer: 1 << 30 });

function parse(text) {
  try {
    const doc = text.trimStart().startsWith("{") ? JSON.parse(text) : deserialize(text);
    return doc && typeof doc.Resources === "object" && doc.Resources ? doc : null;
  } catch {
    return null;
  }
}

for (const [project, head] of projects) {
  const dir = join(clones, project.split("/")[1]);
  const log = git(dir, ["log", "--no-merges", "--diff-filter=M", "--raw", "--no-renames", "--abbrev=40",
    "--format=commit %H", head, "--", "*.yaml", "*.yml", "*.json", "*.template"]).toString();
  const pairs = [];
  let commit = "";
  for (const line of log.split("\n")) {
    if (line.startsWith("commit ")) commit = line.slice(7);
    if (!line.startsWith(":")) continue;
    const [meta, path] = line.split("\t");
    const [, , old, now] = meta.split(" ");
    pairs.push({ project, commit, path, old, new: now });
  }
  const ids = [...new Set(pairs.flatMap((p) => [p.old, p.new]))];
  for (let i = 0; i < ids.length; i += 500) {
    git(dir, ["-c", "fetch.negotiationAlgorithm=noop", "fetch", "--quiet", "--no-tags", "--filter=blob:none",
      "origin", ...ids.slice(i, i + 500)]);
  }
  for (const pair of pairs) {
    const [a, b] = [pair.old, pair.new].map((id) => git(dir, ["cat-file", "blob", id]).toString());
    // A file over 60000 bytes is left out.
    if (a.length > 60000 || b.length > 60000) continue;
    const [before, after] = [parse(a), parse(b)];
    if (!before || !after) continue;
    let diff;
    try {
      diff = fullDiff(before, after);
    } catch {
      continue;
    }
    const changes = [];
    diff.resources.forEachDifference((resource, r) => {
      const was = before.Resources[resource];
      const is = after.Resources[resource];
      if (!was || !is || was.Type !== is.Type) return;
      for (const [property, d] of Object.entries(r.propertyUpdates)) {
        changes.push({ resource, type: is.Type, property, impact: d.changeImpact });
      }
    });
    if (!changes.length) continue;
    changes.sort((x, y) => (x.resource + "\0" + x.property < y.resource + "\0" + y.property ? -1 : 1));
    process.stdout.write(JSON.stringify({ ...pair, changes }) + "\n");
  }
}

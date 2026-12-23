// entries.mjs lists the env and with entries of every workflow and action
// under each given directory, as GitHub's workflow parser reads them.
//
//	node entries.mjs <dir holding node_modules> <checkout>...
import { readFileSync } from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { loadWorkflowParser } from "../../github-actions/workflow_parser_oracle.mjs";

const [tools, ...roots] = process.argv.slice(2);
const P = await loadWorkflowParser(tools);
const trace = new P.NoOperationTraceWriter();

const pairs = (tok) => {
  const out = [];
  if (tok && typeof tok.find === "function") {
    for (let i = 0; i < tok.count; i++) out.push([tok.get(i).key, tok.get(i).value]);
  }
  return out;
};
const get = (tok, key) => pairs(tok).find(([k]) => k.value === key)?.[1];
const list = (tok) => (tok && typeof tok[Symbol.iterator] === "function" ? [...tok] : []);

// The written string: an expression token carries its source, and a literal its value.
function written(tok) {
  if (typeof tok.source === "string") return tok.source;
  if (typeof tok.value === "string") return tok.value;
  if (typeof tok.expression === "string") return `\${{ ${tok.expression} }}`;
  return "";
}

const files = [];
for (const root of roots) {
  const tracked = execFileSync("find", [".", "-type", "f", "(", "-name", "*.yml", "-o", "-name", "*.yaml", ")"], { cwd: root, encoding: "utf8", maxBuffer: 1 << 26 });
  for (const rel of tracked.split("\n").map((p) => p.replace(/^\.\//, "")).sort()) {
    const workflow = path.posix.dirname(rel) === ".github/workflows";
    if (!workflow && !/(^|\/)action\.ya?ml$/.test(rel)) continue;
    const file = { name: rel, content: readFileSync(path.join(root, rel), "utf8") };
    const parsed = workflow ? P.parseWorkflow(file, trace) : P.parseAction(file, trace);
    const entry = { root, path: rel, accepted: parsed.value !== undefined && parsed.context.errors.count === 0, slots: [] };
    files.push(entry);
    if (!entry.accepted) continue;
    const slots = (entity, prefix, map) => {
      for (const [k, v] of pairs(map)) {
        entry.slots.push({ entity, slot: `${prefix}.${k.value}`, source: written(v) });
      }
    };
    const steps = (entity, seq) => list(seq).forEach((step, i) => {
      slots(entity, `gha.step.${i}.env`, get(step, "env"));
      slots(entity, `gha.step.${i}.with`, get(step, "with"));
    });
    const doc = parsed.value;
    if (workflow) {
      slots("", "gha.workflow.env", get(doc, "env"));
      for (const [id, job] of pairs(get(doc, "jobs"))) {
        slots(id.value, "gha.job.env", get(job, "env"));
        steps(id.value, get(job, "steps"));
      }
    } else {
      steps("", get(get(doc, "runs"), "steps"));
    }
  }
}
process.stdout.write(JSON.stringify(files));

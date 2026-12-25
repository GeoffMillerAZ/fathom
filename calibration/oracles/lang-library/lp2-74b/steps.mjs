// Prints the run steps of a tree as GitHub's workflow parser reads them.
//   node steps.mjs <dir holding node_modules> <checkout>
// Expressions are replaced by ${_gha} before the parse, so each run text stays one string.
import { readFileSync, readdirSync } from "node:fs";
import path from "node:path";
import { loadWorkflowParser } from "../../github-actions/workflow_parser_oracle.mjs";

const [tools, subject] = process.argv.slice(2);
const P = await loadWorkflowParser(tools);
const trace = new P.NoOperationTraceWriter();

const files = [];
const rec = (dir) => {
  for (const e of readdirSync(dir, { withFileTypes: true }).sort((a, b) => (a.name < b.name ? -1 : 1))) {
    const abs = path.join(dir, e.name);
    const rel = path.relative(subject, abs).split(path.sep).join("/");
    if (e.isDirectory()) {
      if (e.name !== ".git" && e.name !== "node_modules") rec(abs);
    } else if (!e.isFile()) continue;
    else if (path.posix.dirname(rel) === ".github/workflows" && /\.ya?ml$/.test(e.name)) files.push([rel, false]);
    else if (e.name === "action.yml" || e.name === "action.yaml") files.push([rel, true]);
  }
};
rec(subject);

const find = (map, key) => (map && typeof map.find === "function" ? map.find(key) : undefined);
const items = (tok) => (tok && typeof tok[Symbol.iterator] === "function" ? [...tok] : []);
const text = (tok) => (tok === undefined || tok === null ? null : String(tok.value ?? ""));

const out = { steps: [], rejected: [] };
for (const [file, action] of files) {
  const content = readFileSync(path.join(subject, file), "utf8").replace(
    /\$\{\{[\s\S]*?\}\}/g,
    (m) => "${_gha}" + "\n".repeat(m.split("\n").length - 1),
  );
  const parse = action ? P.parseAction : P.parseWorkflow;
  const root = parse({ name: file, content }, trace).value;
  if (!root) {
    out.rejected.push(file);
    continue;
  }
  const defaults = (node, base) => {
    const run = find(find(node, "defaults"), "run");
    return { dir: text(find(run, "working-directory")) ?? base.dir, shell: text(find(run, "shell")) ?? base.shell };
  };
  const checkouts = (seq) =>
    items(seq)
      .filter((step) => text(find(step, "uses"))?.startsWith("actions/checkout@"))
      .map((step) => {
        const input = find(step, "with");
        return { path: text(find(input, "path")), repository: text(find(input, "repository")) };
      });
  const steps = (seq, base, checkout) => {
    for (const step of items(seq)) {
      steps(find(step, "parallel"), base, checkout);
      const run = find(step, "run");
      if (!run) continue;
      const own = text(find(step, "working-directory"));
      out.steps.push({
        file,
        checkout,
        text: text(run),
        line: run.range.start.line,
        column: run.range.start.column,
        dir: own ?? base.dir,
        own: (own ?? base.dir) !== null,
        shell: text(find(step, "shell")) ?? base.shell,
      });
    }
  };
  const none = { dir: null, shell: null };
  if (action) steps(find(find(root, "runs"), "steps"), none, []);
  else {
    const workflow = defaults(root, none);
    for (const { value: job } of items(find(root, "jobs"))) steps(find(job, "steps"), defaults(job, workflow), checkouts(find(job, "steps")));
  }
}
process.stdout.write(JSON.stringify(out) + "\n");

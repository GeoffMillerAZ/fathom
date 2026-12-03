// Offline independent names from GitHub's pinned native workflow parser.
// Remote workflow and action contents are never opened.
import { readFileSync, readdirSync } from "node:fs";
import { registerHooks } from "node:module";
import { join, relative, resolve, sep } from "node:path";
import { pathToFileURL } from "node:url";

const [tools, root] = process.argv.slice(2).map((arg) => resolve(arg));
const pkg = join(tools, "node_modules/@actions/workflow-parser");
const { version } = JSON.parse(readFileSync(join(pkg, "package.json")));
if (version !== "0.3.61") throw new Error("unexpected workflow parser version");
const dist = pathToFileURL(join(pkg, "dist") + sep).href;
registerHooks({
  load(url, context, next) {
    if (url.startsWith(dist) && url.endsWith(".json")) {
      const schema = readFileSync(new URL(url), "utf8");
      return { format: "module", source: "export default " + schema + ";", shortCircuit: true };
    }
    return next(url, context);
  },
});
const { parseWorkflow, NoOperationTraceWriter } = await import(dist + "index.js");
const { parseAction } = await import(dist + "actions/index.js");
const trace = new NoOperationTraceWriter();
const accepted = [];
const rejected = [];
const names = [];

function record(file, token) {
  const value = token?.value;
  if (typeof value !== "string") return;
  // The native parser owns the YAML token. This matches the written remote
  // locator vocabulary and leaves expressions, images, and local uses out.
  const match = /^([\w.-]+)\/([\w.-]+)(?:\/[^@]+)?@[^@]+$/.exec(value);
  if (match && !value.startsWith("./") && !value.startsWith("../") && !value.includes("$" + "{{")) {
    names.push({ file, line: token.range.start.line, name: (match[1] + "/" + match[2]).toLowerCase() });
  }
}

function steps(file, seq) {
  if (!seq?.[Symbol.iterator]) return;
  for (const step of seq) record(file, step.find?.("uses"));
}

function visit(dir) {
  for (const item of readdirSync(dir, { withFileTypes: true })) {
    const abs = join(dir, item.name);
    const file = relative(root, abs).split(sep).join("/");
    if (item.isDirectory() && item.name !== ".git" && item.name !== "node_modules") {
      visit(abs);
    } else if (item.isFile()) {
      const workflow = /^\.github\/workflows\/[^/]+\.ya?ml$/.test(file);
      if (!workflow && !/^action\.ya?ml$/.test(item.name)) continue;
      const parse = workflow ? parseWorkflow : parseAction;
      const parsed = parse({ name: file, content: readFileSync(abs, "utf8") }, trace);
      if (!parsed.value || parsed.context.errors.count) {
        rejected.push(file);
        continue;
      }
      accepted.push(file);
      if (workflow) {
        const jobs = parsed.value.find("jobs");
        for (const { value } of jobs ?? []) {
          record(file, value.find?.("uses"));
          steps(file, value.find?.("steps"));
        }
      } else {
        const runs = parsed.value.find("runs");
        if (runs?.find?.("using")?.value === "composite") steps(file, runs.find("steps"));
      }
    }
  }
}
visit(root);
names.sort((a, b) => a.file.localeCompare(b.file) || a.line - b.line || a.name.localeCompare(b.name));
console.log(JSON.stringify({ version, accepted: accepted.sort(), rejected: rejected.sort(), names }));

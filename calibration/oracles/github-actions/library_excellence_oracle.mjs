// Read LX-26 fixtures through the pinned GitHub parser, without fetching remotes.
import { readFileSync, readdirSync } from "node:fs";
import path from "node:path";
import { loadWorkflowParser } from "./workflow_parser_oracle.mjs";

const [tools, subject, acceptedList] = process.argv.slice(2);
if (!tools || !subject) {
  throw new Error("usage: node library_excellence_oracle.mjs TOOLS SUBJECT [NATIVE_ACCEPTED_LIST]");
}
const parser = await loadWorkflowParser(path.resolve(tools));
if (parser.version !== "0.3.61") {
  throw new Error(`expected workflow-parser 0.3.61, got ${parser.version}`);
}
const trace = new parser.NoOperationTraceWriter();
const read = (name) => ({ name, content: readFileSync(path.join(subject, name), "utf8") });
const provider = {
  async getFileContent(ref) {
    if ("repository" in ref || !/^\.github\/workflows\/[\w.-]+\.ya?ml$/.test(ref.path)) {
      throw new Error("outside fixture workflows");
    }
    return read(ref.path);
  },
};
const entries = (token) => (typeof token?.[Symbol.iterator] === "function" ? [...token] : []);
const field = (token, name) => token?.find?.(name);
const line = (token) => token.range.start.line;
const names = (token) => entries(token).map(({ key }) => key.value);
const keySites = (token) => entries(token).map(({ key }) => ({ name: key.value, line: line(key) }));
const range = (token) => token ? line(token) : undefined;
const title = (root, file) => field(root, "name")?.value || path.posix.basename(file).split(".")[0];

function permissions(token) {
  const grant = field(token, "permissions");
  if (!grant) return null;
  const records = entries(grant).map(({ key, value }) => ({
    name: key.value, value: value.value, line: line(key),
  }));
  return {
    line: line(grant),
    grants: grant.value ?? Object.fromEntries(records.map(({ name, value }) => [name, value])),
    ...(acceptedList ? { records } : {}),
  };
}

function uses(token) {
  const value = field(token, "uses");
  return value ? [{ line: line(value), value: value.value }] : [];
}

function declarations(event) {
  return {
    inputs: entries(field(event, "inputs")).map(({ key, value }) => ({
      name: key.value,
      line: line(key),
      type: field(value, "type")?.value,
      required: field(value, "required")?.value ?? false,
      has_default: field(value, "default") !== undefined,
      ...(acceptedList ? {
        type_line: range(field(value, "type")),
        required_line: range(field(value, "required")),
        default_line: range(field(value, "default")),
        default_class: field(value, "default")?.toString().includes("${{") ? "expression" : "defaulted",
      } : {}),
    })),
    secrets: entries(field(event, "secrets")).map(({ key, value }) => ({
      name: key.value,
      line: line(key),
      required: field(value, "required")?.value ?? false,
      ...(acceptedList ? { required_line: range(field(value, "required")) } : {}),
    })),
    outputs: names(field(event, "outputs")),
    ...(acceptedList ? { output_sites: keySites(field(event, "outputs")) } : {}),
  };
}

function assertParse(parsed, file) {
  if (!parsed.value || parsed.context.errors.count) {
    throw new Error(`${file}: ${parsed.context.errors.getErrors().map((e) => e.message).join(", ")}`);
  }
}

const workflows = ".github/workflows";
const accepted = acceptedList
  ? readFileSync(acceptedList, "utf8").trimEnd().split("\n").filter(Boolean)
  : [...readdirSync(path.join(subject, workflows)).sort().map((name) => `${workflows}/${name}`),
    ".github/actions/helper/action.yml"];
const files = {};
for (const file of accepted.filter((file) => path.posix.dirname(file) === workflows)) {
  const parsed = parser.parseWorkflow(read(file), trace);
  assertParse(parsed, file);
  const root = parsed.value;
  const model = await parser.convertWorkflowTemplate(parsed.context, root, provider, {
    fetchReusableWorkflowDepth: 1,
    errorPolicy: parser.ErrorPolicy.TryConversion,
  });
  const trigger = field(root, "on");
  const event = field(trigger, "workflow_call") ??
    (trigger?.value === "workflow_call" ? trigger : entries(trigger).find((part) => part.value === "workflow_call"));
  const byID = new Map(entries(field(root, "jobs")).map(({ key, value }) => [key.value, value]));
  files[file] = {
    ...(acceptedList ? { name: title(root, file), declaration_line: range(event) } : {}),
    permissions: permissions(root),
    declaration: event ? declarations(event) : null,
    jobs: model.jobs.map((job) => {
      const token = byID.get(job.id.value);
      const matrix = field(job.strategy, "matrix");
      const reusable = job.type === "reusableWorkflowJob";
      return {
        id: job.id.value,
        ...(acceptedList ? { job_line: line(job.id) } : {}),
        permissions: permissions(token),
        uses: reusable ? [{ line: line(job.ref), value: job.ref.value }] :
          entries(field(token, "steps")).flatMap(uses),
        matrix_line: matrix ? line(matrix) : null,
        images: [
          field(field(token, "container"), "image") ??
            (typeof field(token, "container")?.value === "string" ? field(token, "container") : undefined),
          ...entries(field(token, "services")).map(({ value }) => field(value, "image")),
        ].filter(Boolean).map((image) => ({ line: line(image), value: image.value })),
        contract: reusable ? {
          inputs: names(job["input-values"]),
          secrets: names(job["secret-values"]),
          inherited: job["inherit-secrets"] ?? false,
          declared_inputs: names(job["input-definitions"]),
          declared_secrets: names(job["secret-definitions"]),
          declared_outputs: names(job.outputs),
          ...(acceptedList ? {
            input_sites: keySites(job["input-values"]),
            secret_sites: keySites(job["secret-values"]),
            inherit_line: range(field(token, "secrets")),
          } : {}),
        } : null,
      };
    }),
    diagnostics: parsed.context.errors.getErrors().map((e) => e.message),
  };
}
for (const action of accepted.filter((file) => path.posix.dirname(file) !== workflows)) {
  const metadata = parser.parseAction(read(action), trace);
  assertParse(metadata, action);
  files[action] = {
    ...(acceptedList ? { name: title(metadata.value, action) } : {}),
    uses: entries(field(field(metadata.value, "runs"), "steps")).flatMap(uses),
  };
}
process.stdout.write(JSON.stringify(files, null, 2) + "\n");

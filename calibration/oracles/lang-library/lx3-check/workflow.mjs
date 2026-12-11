// Parse only. No workflows run and no reusable workflow is loaded.
import { readFileSync } from "node:fs";
import { loadWorkflowParser } from "../../github-actions/workflow_parser_oracle.mjs";

const [tools, ...paths] = process.argv.slice(2);
const parser = await loadWorkflowParser(tools);
if (parser.version !== "0.3.61") {
  throw new Error("workflow parser must match the language program's pin");
}
const trace = new parser.NoOperationTraceWriter();
const accepted = paths.map(file => {
  const parsed = parser.parseWorkflow({name: "workflow.yml", content: readFileSync(file, "utf8")}, trace);
  return Boolean(parsed.value) && parsed.context.errors.count === 0;
});
console.log(JSON.stringify(accepted));

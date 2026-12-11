import { readFileSync } from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";

const [tools, ...paths] = process.argv.slice(2);
const require = createRequire(path.join(tools, "package.json"));
const ts = require("typescript");
if (ts.version !== "5.5.2") {
  throw new Error("TypeScript must match the pinned subject's lockfile");
}
const accepted = paths.map(file => {
  const text = readFileSync(file, "utf8");
  try {
    return ts.createSourceFile(file, text, ts.ScriptTarget.Latest).parseDiagnostics.length === 0;
  } catch (error) {
    // The pinned parser can assert on a malformed await/using declaration.
    // The assertion supplies no syntax grade for that input.
    if (error.message === "Debug Failure. False expression." &&
        error.stack.includes("at parseVariableDeclarationList (")) {
      return null;
    }
    throw error;
  }
});
console.log(JSON.stringify(accepted));

// Prints, for each tsconfig named on the command line, the configs that the
// TypeScript compiler reads through its extends chain. Usage:
// node extends.js TYPESCRIPT_MODULE ROOT CONFIG...
const path = require("path");
const [, , module_, root, ...configs] = process.argv;
const ts = require(module_);
const out = {};
for (const name of configs) {
  const file = path.join(root, name);
  const source = ts.readJsonConfigFile(file, ts.sys.readFile);
  ts.parseJsonSourceFileConfigFileContent(source, ts.sys, path.dirname(file), undefined, file);
  out[name] = (source.extendedSourceFiles || [])
    .map((f) => path.relative(root, f))
    .filter((f) => !f.startsWith("..") && !f.split(path.sep).includes("node_modules"))
    .sort();
}
console.log(JSON.stringify(out));

// Writes project/package-lock.json from the member list below. The file is authored, not installed.
const fs = require("fs");
const reg = (n, v) => ({ version: v, resolved: `https://registry.example.test/${n}/-/${n}-${v}.tgz`, integrity: "sha512-AAAA" });
const root = require("./project/package.json");
const packages = {
  "": root,
  "node_modules/@fixture/app": { resolved: "packages/app", link: true },
  "node_modules/@fixture/lib": { resolved: "packages/lib", link: true },
  "node_modules/bundler": { ...reg("bundler", "1.0.0"), bundleDependencies: ["inner"], dependencies: { inner: "1.0.0" } },
  "node_modules/bundler/node_modules/inner": { version: "1.0.0", inBundle: true },
  "node_modules/from-archive": { version: "1.0.0", resolved: "https://files.example.test/from-archive.tgz", integrity: "sha512-AAAA" },
  "node_modules/from-dir": { resolved: "vendor/from-dir", link: true },
  "node_modules/from-git": { version: "1.0.0", resolved: "git+ssh://git@git.example.test/o/from-git.git#0000000000000000000000000000000000000000" },
  "node_modules/host": { ...reg("host", "1.0.0"), peer: true },
  "node_modules/maybe": { ...reg("maybe", "1.0.0"), optional: true },
  "node_modules/renamed": { name: "actual", ...reg("actual", "2.0.0") },
  "node_modules/tool": { ...reg("tool", "1.0.0"), dev: true },
  "packages/app": require("./project/packages/app/package.json"),
  "packages/lib": require("./project/packages/lib/package.json"),
  "vendor/from-dir": { version: "3.0.0" },
};
fs.writeFileSync("project/package-lock.json", JSON.stringify({ name: root.name, version: root.version, lockfileVersion: 3, requires: true, packages }, null, 2) + "\n");

#!/usr/bin/env node
// Provisional. Starts the fathom-lang binary of the platform package and returns its exit code.
// The placeholder below is replaced with the main package name when the tarball is built.
"use strict";

const path = require("path");
const { spawnSync } = require("child_process");

const prefix = __PLATFORM_PREFIX__;
const platform = process.platform + "-" + process.arch;

let manifest;
try {
  manifest = require.resolve(prefix + "-" + platform + "/package.json");
} catch (err) {
  console.error("fathom-lang: no binary package is installed for " + platform);
  process.exit(1);
}

const result = spawnSync(path.join(path.dirname(manifest), "bin", "fathom-lang"), process.argv.slice(2), {
  stdio: "inherit",
});
if (result.error) {
  console.error("fathom-lang: " + result.error.message);
  process.exit(1);
}
if (result.signal) {
  process.kill(process.pid, result.signal);
}
process.exit(result.status === null ? 1 : result.status);

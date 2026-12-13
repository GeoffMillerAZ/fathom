"use strict";
const {spawnSync} = require("node:child_process");
const path = require("node:path");
const RT = process.argv[2]; // the pinned oracle runtime directory
const HO = path.join(__dirname, "..", "lx74d-holdout");
const b64 = (s) => Buffer.from(s, "utf8").toString("base64");
function run(src, p = "a.md") {
  const r = spawnSync(process.execPath, [path.join(__dirname, "lx74f-oracle.cjs"), RT, HO],
    {input: JSON.stringify({path: p, before: "", after: b64(src)}) + "\n", encoding: "utf8"});
  if (r.status !== 0) throw new Error(r.stderr);
  const out = JSON.parse(r.stdout.trim());
  return {side: out.sides[1], strata: out.strata};
}
let fails = 0;
function check(name, cond) { console.log((cond ? "PASS " : "FAIL ") + name); if (!cond) fails++; }
const causes = (r) => r.side.sections.map((s) => s.cause);

let r = run("# T\n\n## A\n\ntext\n\n## B\n\nmore\n");
check("plain: all admitted, causes empty", causes(r).every((c) => c === null) && r.side.file_causes.length === 0);
check("plain: extents", r.side.sections[1].start === 3 && r.side.sections[1].end === 6 && r.side.sections[2].end === 9);
check("plain: strata core", Object.values(r.strata).length === 3 && Object.values(r.strata).every((v) => v === "core"));

r = run("## A\n\n- item\n  ## X\n\n## C\n\nz\n");
check("list heading: A meets-heading-list, X container-heading, C admitted",
  JSON.stringify(causes(r)) === JSON.stringify(["meets-heading-list", "container-heading", null]));
check("list heading: heading_lists recorded", r.side.heading_lists.length === 1 && r.side.heading_lists[0][0] === 3 && r.side.heading_lists[0][1] === 4);
check("list heading: X container with chain", r.side.headings[1].container && r.side.headings[1].chain.join() === "item,list,document");

r = run("## A\n\n- item\n  ## X\n\ntail text\n\n## C\n");
check("text after list: A section spans to X; X section end before C includes tail",
  r.side.sections[0].end === 3 && r.side.sections[1].start === 4 && r.side.sections[1].end === 7 &&
  r.side.sections[1].body.includes("tail text"));

r = run("## A\n\n> ## Q\n\n## B\n");
check("block quote: every section file:block-quote", causes(r).every((c) => c === "file:block-quote") &&
  r.side.file_causes.includes("block-quote"));
check("block quote: no strata", Object.keys(r.strata).length === 0);

r = run("## A\n\n- Setext\n  ------\n\n## B\n");
check("list setext: file:setext", r.side.file_causes.includes("setext") && causes(r).every((c) => c === "file:setext"));

r = run("## A\n\n- ## X\u000bY\n\n## B\n");
check("VT on list heading: file:headingControl", r.side.file_causes.includes("headingControl") &&
  causes(r).every((c) => c === "file:headingControl"));

r = run("- ## P\n\n## A\n\ntext\n\n## B\n");
check("preamble heading list: sections A,B not met, P container",
  JSON.stringify(causes(r)) === JSON.stringify(["container-heading", null, null]));
check("preamble heading list: recorded", r.side.heading_lists.length === 1 && r.side.heading_lists[0][0] === 1);

r = run("## A\n\n- outer\n  - ## X\n\n## B\n");
check("nested list: inner and outer lists both heading lists",
  r.side.heading_lists.length === 2 && causes(r)[0] === "meets-heading-list");

r = run("## X\n\n## X\n\n- ## X\n");
check("duplicate container name: document X sections are candidates",
  r.strata["1:1"] === "candidate" && r.strata["1:3"] === "candidate");

r = run("### Z\n\n- ## L\n\n#### D\n");
const d = r.side.sections.find((s) => s.name === "D");
check("outline vs outline_all differ",
  JSON.stringify(d.outline) === JSON.stringify(["Z", "D"]) && JSON.stringify(d.outline_all) === JSON.stringify(["L", "D"]));
check("outline-differs section is candidate", r.strata["1:5"] === "candidate" || Object.values(r.strata).includes("candidate"));

r = run("## A\n", "a.txt");
check("extension cause", r.side.file_causes.includes("extension"));
console.log(fails ? `${fails} FAILED` : "ALL PASSED");
process.exit(fails ? 1 : 0);

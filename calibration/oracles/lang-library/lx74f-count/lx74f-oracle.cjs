"use strict";
const path = require("node:path");
const readline = require("node:readline");
const oracle = process.argv[2];
const {native, blankFrontMatter} = require(path.join(oracle, "t53-native.cjs"));
const {Parser} = require(require.resolve("commonmark", {paths: [oracle]}));
const goTrim = (t) => t.replace(/^\p{White_Space}+|\p{White_Space}+$/gu, "");

// Walk every heading and list node once, with ancestor chains.
function structure(text) {
  const parser = new Parser();
  const heads = [], lists = [];
  parser.processInlines = (root) => {
    const walker = root.walker();
    for (let ev; (ev = walker.next());) {
      if (!ev.entering) continue;
      const n = ev.node;
      if (n.type === "heading") {
        const chain = [];
        for (let p = n.parent; p; p = p.parent) chain.push(p.type);
        heads.push({node: n, chain});
      } else if (n.type === "list") {
        lists.push(n);
      }
    }
  };
  parser.parse(blankFrontMatter(text).text);
  return {heads, lists};
}

function side(request, buf, pathName) {
  const raw = buf, text = raw.toString("utf8");
  const parsed = native(raw);
  const lines = text.split(/\r\n|\r|\n/);
  if (lines.at(-1) === "") lines.pop();
  const lineStarts = [], lineEnds = [];
  let ls = 0;
  for (let i = 0; i < raw.length; i++) if (raw[i] === 10) { lineStarts.push(ls); lineEnds.push(i); ls = i + 1; }
  lineStarts.push(ls); lineEnds.push(raw.length);

  const causes = new Set(parsed.withheld.filter((c) => c !== "container"));
  if (!pathName.endsWith(".md")) causes.add("extension");
  const {heads, lists} = structure(text);
  if (heads.some((h) => h.chain.includes("block_quote"))) causes.add("block-quote");
  const file_causes = [...causes].sort();

  // Headings: native builds them in the same document order as the walker.
  const headings = parsed.headings.map((h) => {
    const m = heads.find((x) => x.node.sourcepos[0][0] !== undefined && sameHeading(x.node, h));
    return {line: h.line, last: h.last, name: h.name, level: h.level, container: h.container,
      chain: m ? m.chain : []};
  });
  // Preferred exact pairing: ordered non-empty headings.
  const nonEmpty = heads.filter((x) => {
    const segs = x.node._string_content.replace(/\n$/, "").split("\n");
    return goTrim(segs.map(goTrim).join(" ")) !== "";
  });
  if (nonEmpty.length === headings.length) nonEmpty.forEach((x, i) => { headings[i].chain = x.chain; });

  const heading_lists = [];
  for (const l of lists) {
    const w = l.walker();
    let has = false;
    for (let ev; (ev = w.next());) if (ev.entering && ev.node.type === "heading") { has = true; break; }
    if (has) heading_lists.push([l.sourcepos[0][0], l.sourcepos[1][0]]);
  }

  const firstCause = file_causes.length ? "file:" + file_causes[0] : null;
  const sections = headings.map((h, i) => {
    const end = headings[i + 1] ? headings[i + 1].line - 1 : lines.length;
    const start = h.line;
    let cause = firstCause;
    if (!cause && h.container) cause = "container-heading";
    if (!cause && heading_lists.some(([f]) => f >= start && f <= end)) cause = "meets-heading-list";
    const heading = lines.slice(h.line - 1, h.last);
    const body = lines.slice(h.last, end), rawBody = body.slice();
    while (body.length && /^[ \t]*$/.test(body[0])) body.shift();
    while (body.length && /^[ \t]*$/.test(body.at(-1))) body.pop();
    return {start, end, cause, name: h.name, level: h.level, container: h.container, heading, body, rawBody,
      spanStart: lineStarts[h.line - 1], spanEnd: lineEnds[end - 1]};
  });
  const build = (filter) => {
    const stack = [];
    sections.forEach((s) => {
      if (!filter(s)) return;
      while (stack.length && stack.at(-1).level >= s.level) stack.pop();
      s._o = [...stack.map((p) => p.name), s.name];
      s._a = stack.map((p) => ({name: p.name, level: p.level, admitted: p.cause === null}));
      stack.push(s);
    });
  };
  build((s) => !s.container);
  sections.forEach((s) => { if (!s.container) { s.outline = s._o; s.ancestors = s._a; } });
  build(() => true);
  sections.forEach((s) => {
    if (!s.container) { s.outline_all = s._o; s.ancestors_all = s._a; }
    delete s._o; delete s._a;
  });
  return {present: raw.length !== 0, file_causes, headings, heading_lists, sections};
}
function sameHeading() { return false; }

function handle(req) {
  const bufs = [Buffer.from(req.before || "", "base64"), Buffer.from(req.after || "", "base64")];
  const sides = bufs.map((b) => side(req, b, req.path));
  const containerNames = new Set();
  sides.forEach((s) => s.sections.forEach((x) => { if (x.container) containerNames.add(x.name); }));
  const strata = {};
  sides.forEach((s, k) => s.sections.forEach((x) => {
    if (x.cause !== null || x.container) return;
    const same = (a, b) => a.length === b.length && a.every((v, i) => v === b[i]);
    const anc = same(x.ancestors.map((a) => a.name + "\0" + a.level), x.ancestors_all.map((a) => a.name + "\0" + a.level));
    const core = !containerNames.has(x.name) && same(x.outline, x.outline_all) && anc;
    strata[k + ":" + x.start] = core ? "core" : "candidate";
  }));
  return {sides, strata};
}

if (require.main === module) {
  const rl = readline.createInterface({input: process.stdin, crlfDelay: Infinity});
  rl.on("line", (line) => { if (line.trim()) process.stdout.write(JSON.stringify(handle(JSON.parse(line))) + "\n"); });
}
module.exports = {handle};

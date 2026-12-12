"use strict";
const path = require("node:path");
const readline = require("node:readline");
const oracle = process.argv[2];
const {native, blankFrontMatter} = require(path.join(oracle, "t53-native.cjs"));
const {predictedSkip} = require(path.join(oracle, "skip.cjs"));
const {Parser} = require(require.resolve("commonmark", {paths: [oracle]}));
function emptyHeadingForms(text) {
  const forms = new Set();
  const parser = new Parser();
  parser.processInlines = root => {
    const walk = root.walker();
    for (let event; (event = walk.next());) {
      if (!event.entering || event.node.type !== "heading") continue;
      const written = event.node._string_content;
      if (/^[ \t\r\n]*$/.test(written)) forms.add("empty-commonmark");
      else if (/^\p{White_Space}*$/u.test(written)) forms.add("empty-unicode-space");
    }
  };
  parser.parse(blankFrontMatter(text).text);
  return [...forms];
}
function nativeSide(request) {
  const raw = Buffer.from(request.source, "base64"), text = raw.toString("utf8"), parsed = native(raw);
  const lines = text.split(/\r\n|\r|\n/);
  if (lines.at(-1) === "") lines.pop();
  const lineStarts=[], lineEnds=[];
  let lineStart=0;
  for (let i=0;i<raw.length;i++) if (raw[i]===10) { lineStarts.push(lineStart); lineEnds.push(i); lineStart=i+1; }
  lineStarts.push(lineStart); lineEnds.push(raw.length);
  const evidence = new Set(parsed.withheld);
  if (evidence.delete("emptyHeading")) {
    const forms = emptyHeadingForms(text);
    if (!forms.length) evidence.add("open: empty heading has no classified native form");
    for (const form of forms) evidence.add(form);
  }
  if (evidence.delete("setext")) {
    const fence = lines[0]?.trim(), unrecognized = !parsed.frontMatter && (fence === "---" || fence === "+++");
    evidence.add(unrecognized ? "setext-after-unrecognized-front-matter" : "setext");
  }
  if (!request.path.endsWith(".md")) evidence.add("extension");
  const stack = [];
  const sections = parsed.headings.map((h, i) => {
    while (stack.length && stack.at(-1).level >= h.level) stack.pop();
    const ancestors = stack.map(p => ({name:p.name, level:p.level, heading:p.heading}));
    const heading = lines.slice(h.line-1, h.last);
    const end = parsed.headings[i+1] ? parsed.headings[i+1].line-1 : lines.length;
    const spanStart=lineStarts[h.line-1], spanEnd=lineEnds[end-1];
    const body = lines.slice(h.last, end), rawBody = body.slice();
    while (body.length && /^[ \t]*$/.test(body[0])) body.shift();
    while (body.length && /^[ \t]*$/.test(body.at(-1))) body.pop();
    const row = {name:h.name, level:h.level, start:h.line, end, spanStart, spanEnd, body, rawBody, heading,
      outline:[...stack.map(p=>p.name),h.name], ancestors};
    stack.push({name:h.name, level:h.level, heading});
    return row;
  });
  const skip = predictedSkip(raw);
  // P1: a preamble or front matter may precede the first heading; from it on the
  // spans must tile to the end of the source.
  const tiled=sections.length>0 && sections.every((s,i)=>{
    if (i+1<sections.length) return raw[s.spanEnd]===10 && sections[i+1].spanStart===s.spanEnd+1;
    return s.spanEnd===raw.length || (s.spanEnd+1===raw.length && raw[s.spanEnd]===10);
  });
  let headingless = null;
  if (raw.length && !sections.length) {
    if (parsed.empty) headingless = "empty-text-headings-only";
    else if (parsed.frontMatter && lines.slice(parsed.frontMatterLast).every(line => /^\p{White_Space}*$/u.test(line))) headingless = "front-matter-only";
    else headingless = "prose-only";
  }
  const usable=!raw.length || Boolean(sections.length && !evidence.size && !skip);
  return {sections, withholds:[...evidence].sort(), headingless, skip, crlf:parsed.crlf,
    frontMatter:parsed.frontMatter, present:raw.length!==0, tiled, usable, pathUsable:usable && tiled};
}
const rl=readline.createInterface({input:process.stdin,crlfDelay:Infinity});
rl.on("line",line=>process.stdout.write(JSON.stringify(nativeSide(JSON.parse(line)))+"\n"));

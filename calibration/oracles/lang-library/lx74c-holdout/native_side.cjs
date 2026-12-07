"use strict";

// The runtime directory is populated only from the verified landed LX-74a commit.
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
    const raw = Buffer.from(request.source, "base64");
    const text = raw.toString("utf8");
    const parsed = native(raw);
    const lines = text.split(/\r\n|\r|\n/);
    if (lines.at(-1) === "") lines.pop();
    const evidence = new Set(parsed.withheld);
    if (evidence.delete("emptyHeading")) {
        const forms = emptyHeadingForms(text);
        if (!forms.length) evidence.add("open: empty heading has no classified native form");
        for (const form of forms) evidence.add(form);
    }
    if (evidence.delete("setext")) {
        const fence = lines[0]?.trim();
        const unrecognized = !parsed.frontMatter && (fence === "---" || fence === "+++");
        evidence.add(unrecognized ? "setext-after-unrecognized-front-matter" : "setext");
    }
    if (!request.path.endsWith(".md")) evidence.add("extension");
    const scope = [];
    const sections = parsed.headings.map((h, i) => {
        while (scope.length && scope.at(-1).level >= h.level) scope.pop();
        scope.push(h);
        const end = parsed.headings[i+1] ? parsed.headings[i+1].line - 1 : lines.length;
        const body = lines.slice(h.last, end);
        const rawBody = body.slice();
        while (body.length && /^[ \t]*$/.test(body[0])) body.shift();
        while (body.length && /^[ \t]*$/.test(body.at(-1))) body.pop();
        return {name:h.name, level:h.level, start:h.line, end, body, rawBody,
            heading:lines.slice(h.line-1,h.last), outline:scope.map(p => p.name)};
    });
    const skip = predictedSkip(raw);
    // No-heading is a document-level condition for delta, independent of the
    // fingerprint reader's withheld reasons.
    let headingless = null;
    if (raw.length && !sections.length) {
        if (parsed.empty) headingless = "empty-text-headings-only";
        else if (parsed.frontMatter && lines.slice(parsed.frontMatterLast).every(line => /^\p{White_Space}*$/u.test(line))) {
            headingless = "front-matter-only";
        } else headingless = "prose-only";
    }
    return {sections, withholds:[...evidence].sort(), headingless, skip, crlf:parsed.crlf,
        frontMatter:parsed.frontMatter, prefix:lines.slice(0, sections.length ? sections[0].start-1 : lines.length),
        present:raw.length!==0, usable:!raw.length || Boolean(sections.length && !evidence.size && !skip)};
}

const requests = readline.createInterface({input:process.stdin, crlfDelay:Infinity});
requests.on("line", line => {
    process.stdout.write(JSON.stringify(nativeSide(JSON.parse(line)))+"\n");
});

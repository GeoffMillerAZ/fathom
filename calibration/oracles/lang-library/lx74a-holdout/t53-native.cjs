"use strict";

const {Parser} = require("commonmark");

const whiteSpaceEdges = /^\p{White_Space}+|\p{White_Space}+$/gu;
const goTrim = (text) => text.replace(whiteSpaceEdges, "");
const headingLooking = /^\s*(?:#{1,6}(?=\s|$)|[=-]+\s*$)/u;

function blankFrontMatter(text) {
    if (!text.startsWith("---") && !text.startsWith("+++")) {
        return {text, last: 0};
    }
    const lines = text.split("\n");
    const fence = goTrim(lines[0]);
    if (fence !== "---" && fence !== "+++") {
        return {text, last: 0};
    }
    let key = false;
    for (let i = 1; i < lines.length && i <= 200; i++) {
        const value = goTrim(lines[i]);
        if (value === fence || (fence === "---" && value === "...")) {
            if (!key) {
                break;
            }
            for (let j = 0; j <= i; j++) {
                lines[j] = lines[j].replace(/[^\r]/gu, " ");
            }
            return {text: lines.join("\n"), last: i + 1};
        }
        key ||= /^[A-Za-z0-9_.-]+[\t\n\f\r ]*[:=]/.test(value);
    }
    return {text, last: 0};
}

function native(raw) {
    const bom = raw.subarray(0, 3).equals(Buffer.from([0xef, 0xbb, 0xbf]));
    let invalid = false;
    let text;
    try {
        text = new TextDecoder("utf-8", {fatal: true, ignoreBOM: true}).decode(raw);
    } catch {
        text = raw.toString("utf8");
        invalid = true;
    }
    const crlf = text.includes("\r\n");
    const bareCR = /\r(?!\n)/.test(text);
    const stripped = blankFrontMatter(text);
    const lines = stripped.text.split(/\r\n|\r|\n/);
    const parser = new Parser();
    const headings = [];
    const blocks = [];
    let empty = 0;
    let containerHeading = false;
    let controlOnHeading = false;
    let fenceLooking = false;
    let htmlLooking = false;
    // Capture the native block parser's unrendered content before the pinned
    // parser's inline pass drops it. Its setext rule already removed refs.
    parser.processInlines = (root) => {
        const walker = root.walker();
        for (let event; (event = walker.next());) {
            const {node, entering} = event;
            if (!entering) {
                continue;
            }
            if (node.type === "heading") {
                const [[start], [last]] = node.sourcepos;
                const setext = last !== start;
                const segments = node._string_content.replace(/\n$/, "").split("\n");
                const first = setext ? last - segments.length : start;
                const name = segments.map(goTrim).join(" ");
                const container = node.parent.type !== "document";
                containerHeading ||= container;
                controlOnHeading ||= lines.slice(first - 1, last).some((line) => /[\v\f]/.test(line));
                if (goTrim(name) !== "") {
                    headings.push({line: first, last, name, level: node.level, shape: setext ? "setext" : "atx",
                        container});
                } else {
                    empty++;
                }
            }
            // CommonMark can leave a Goldmark-only VT/FF ATX marker in a
            // paragraph. Retain this M7 cause without scanning code or HTML.
            if (node.type === "paragraph") {
                const [[first], [last]] = node.sourcepos;
                blocks.push({kind:"paragraph", first, last});
                controlOnHeading ||= lines.slice(first - 1, last).some((line) => /^ {0,3}#{1,6}[\v\f]/.test(line));
            }
            if (node.type === "code_block" && node._isFenced) {
                const [[first], [last]] = node.sourcepos;
                blocks.push({kind:"fenced", first, last});
                fenceLooking ||= node.literal.split("\n").some((line) => headingLooking.test(line));
            }
            if (node.type === "html_block") {
                htmlLooking ||= node.literal.split("\n").some((line) => headingLooking.test(line));
            }
        }
    };
    parser.parse(stripped.text);
    const reasons = {
        container: containerHeading,
        setext: headings.some((heading) => heading.shape === "setext"),
        emptyHeading: empty > 0,
        bareCR, headingControl: controlOnHeading, bom, invalid,
    };
    const withheld = Object.keys(reasons).filter((key) => reasons[key]);
    const outside = lines.slice(stripped.last, headings.length ? headings[0].line - 1 : undefined)
        .some((line) => goTrim(line) !== "");
    return {headings, blocks, empty, frontMatter: stripped.last > 0, frontMatterLast: stripped.last, crlf,
        fenceLooking, htmlLooking, outside, withheld};
}

module.exports = {native, blankFrontMatter};

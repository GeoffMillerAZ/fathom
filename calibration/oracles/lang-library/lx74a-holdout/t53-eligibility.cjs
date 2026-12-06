"use strict";

const fs = require("node:fs");
const path = require("node:path");
const {createHash} = require("node:crypto");
const {native} = require("./t53-native.cjs");
const {predictedSkip} = require("./skip.cjs");
const {stratify} = require("./selection-quota.cjs");

const linesOf = (text) => text.match(/[^\n]*\n|[^\n]+$/g) || [];
const clean = (line) => line.replace(/\r?\n$/, "");
const blank = (line) => /^[ \t]*$/.test(clean(line));
const nl = (line) => line.endsWith("\r\n") ? "\r\n" : "\n";
const sha = (buf) => createHash("sha256").update(buf).digest("hex");
const same = (a,b) => JSON.stringify(a) === JSON.stringify(b);
const read = (file) => fs.readFileSync(file,"utf8").trim().split("\n").map(JSON.parse);
const fileKey = (file) => JSON.stringify([file.subject,file.path,file.blob]);

function snapshot(raw) {
    const text = raw.toString("utf8");
    const lines = linesOf(text);
    const got = native(raw);
    const sections = got.headings.map((h,i) => {
        const end = got.headings[i+1] ? got.headings[i+1].line - 1 : lines.length;
        let begin = h.line;
        let last = end;
        while (begin < last && blank(lines[begin])) begin++;
        while (last > begin && blank(lines[last-1])) last--;
        return {line:h.line, end, begin, last, sig:[h.level,h.name],
            body:lines.slice(begin,last).map(clean), raw:lines.slice(h.line-1,end).join("")};
    });
    return {...got, lines, text, sections};
}

function changedByte(line) {
    const column = line.search(/[A-Za-z]/);
    if (column === -1) return null;
    return line.slice(0,column) + (line[column] === "A" ? "Z" : "A") + line.slice(column+1);
}
const insert = (index, line, site) => ({index, remove:0, text:line, site});
const replace = (index, line, site) => ({index, remove:1, text:line, site});

function* candidates(mode, src, i) {
    const s = src.sections[i], lines = src.lines;
    const heading = s.line - 1;
    const sep = nl(lines[heading]);
    if (mode === "crlf-copy") {
        if (/\n/.test(s.raw) && !/\r\n/.test(s.raw)) yield {rewrite:src.text.replace(/\r?\n/g,"\r\n"),site:"crlf"};
        return;
    }
    if (mode === "above-section") {
        yield insert(heading, sep, `${heading}:above`);
        return;
    }
    if (mode === "add-edge-blank") {
        if (lines[heading].endsWith("\n")) yield insert(s.line, sep, `${s.line}:edge`);
        return;
    }
    if (mode === "remove-edge-blank") {
        if (s.line < s.begin) yield {index:s.line,remove:1,text:"",site:`${s.line}:remove-edge`};
        return;
    }
    if (mode === "level") {
        const adjusted = lines[heading].replace(/^( {0,3})(#{1,6})(?=[ \t])/, (_,space,mark) =>
            space + (mark.length === 6 ? "#####" : mark + "#"));
        if (adjusted !== lines[heading]) yield replace(heading,adjusted,`${heading}:level`);
        return;
    }
    if (mode === "paragraph-break" || mode === "joined-lines" || mode === "insert-section") {
        for (const block of src.blocks) {
            const first = block.first-1;
            if (block.kind !== "paragraph" || first < s.begin || block.last > s.last) continue;
            if (mode === "insert-section") {
                if (first > s.begin) yield insert(first, "# LX 74a synthetic section" + sep + sep,`${first}:section`);
                continue;
            }
            for (let j = first; j+1 < block.last; j++) {
                const a = clean(lines[j]), b = clean(lines[j+1]);
                const term = lines[j+1].slice(b.length);
                if (mode === "joined-lines") {
                    yield {index:j,remove:2,text:a + " " + b.trimStart() + term,site:`${j}:join`};
                } else {
                    const m = a.match(/^(.*\S)[ \t]+([^ \t]+)[ \t]*$/);
                    if (m) yield {index:j,remove:2,text:m[1]+nl(lines[j])+m[2]+" "+b.trimStart()+term,site:`${j}:move-break`};
                }
            }
        }
        return;
    }
    if (mode === "fenced-byte" || mode === "fenced-heading") {
        for (const block of src.blocks) {
            if (block.kind !== "fenced" || block.first-1 < s.begin || block.last > s.last) continue;
            if (mode === "fenced-heading") {
                yield insert(block.first, "# x" + sep, `${block.first}:fenced-heading`);
                continue;
            }
            for (let j = block.first; j < block.last-1; j++) {
                const text = changedByte(lines[j]);
                if (text) yield replace(j,text,`${j}:fenced-byte`);
            }
        }
        return;
    }
    for (let j = s.begin; j < s.last; j++) {
        if (mode === "trailing-space" && !blank(lines[j])) {
            const body = clean(lines[j]);
            yield replace(j,body+" "+lines[j].slice(body.length),`${j}:trailer`);
        } else if (mode === "interior-blank" && j > s.begin && !blank(lines[j]) && !blank(lines[j-1])) {
            yield insert(j,nl(lines[j]),`${j}:interior`);
        } else if (mode === "tab-spaces") {
            for (const m of lines[j].matchAll(/\t/g)) {
                const at = m.index;
                yield replace(j,lines[j].slice(0,at)+"    "+lines[j].slice(at+1),`${j}:${at}:tab`);
            }
        } else if (mode === "body-line") {
            const text = changedByte(lines[j]);
            if (text) yield replace(j,text,`${j}:body`);
        }
    }
}

function outcome(mode, src, after, i) {
    if (after.withheld.length) return false;
    const before = src.sections;
    const next = after.sections;
    if (mode === "insert-section") {
        if (next.length !== before.length+1 || next[i+1].sig[1] !== "LX 74a synthetic section") return false;
        const transferred = next[i+1].body;
        if (!transferred.length || next[i].body.length >= before[i].body.length ||
            !same(before[i].body.slice(-transferred.length),transferred)) return false;
        return before.every((x,j) => {
            const y = next[j + Number(j>i)];
            return same(x.sig,y.sig) && (j===i || same(x.body,y.body));
        });
    }
    if (next.length !== before.length) return false;
    const expected = {
        "crlf-copy": [false,false], "add-edge-blank": [false,false], "remove-edge-blank": [false,false],
        "above-section": [false,false], "level": [true,false],
    }[mode] ?? [false,true];
    if (mode === "above-section" && !(next[i].line > before[i].line)) return false;
    if (mode === "crlf-copy" && next[i].raw === before[i].raw) return false;
    return before.every((x,j) => {
        const y = next[j], want = i===j ? expected : [false,false];
        return (!same(x.sig,y.sig)) === want[0] && (!same(x.body,y.body)) === want[1];
    });
}

function apply(src, edit) {
    if ("rewrite" in edit) return Buffer.from(edit.rewrite,"utf8");
    const {index, remove, text} = edit;
    return Buffer.from(src.lines.slice(0,index).join("") + text + src.lines.slice(index+remove).join(""),"utf8");
}

function* eligible(mode, pool, seed, rejectSkip) {
    const files = pool.map((entry) => ({entry, salt:sha(`${seed}:${mode}:${fileKey(entry.file)}`)}))
        .sort((a,b) => a.salt.localeCompare(b.salt));
    for (const {entry:{file, src}} of files) {
        const order = src.sections.map((_,i) => i).sort((i,j) =>
            sha(`${seed}:${i}`).localeCompare(sha(`${seed}:${j}`)));
        for (const i of order) {
            for (const edit of candidates(mode,src,i)) {
                const after = apply(src,edit);
                const skip = predictedSkip(after);
                if (skip) {
                    rejectSkip(mode,skip);
                    continue;
                }
                if (!outcome(mode,src,snapshot(after),i)) continue;
                const section = `${fileKey(file)}:${i}`;
                yield {section, mode, i, file:fileKey(file), edit, afterSHA:sha(after)};
            }
        }
    }
}

function draw(iter, total, distinct, prefer = distinct) {
    const picked = [], waiting = [], witnessed = new Set();
    let inspected = 0;
    for (const row of iter) {
        inspected++;
        if (witnessed.size < prefer && witnessed.has(row.section)) {
            waiting.push(row);
        } else {
            picked.push(row);
            witnessed.add(row.section);
        }
        if (witnessed.size >= prefer) {
            while (picked.length < total && waiting.length) picked.push(waiting.shift());
        }
        if (picked.length === total) break;
    }
    while (picked.length < total && waiting.length) picked.push(waiting.shift());
    return {kept:picked.length, sections:witnessed.size, inspected, shortage:picked.length<total || witnessed.size<distinct, picked};
}

function main(input, register, output, prepared) {
    const plan = JSON.parse(fs.readFileSync(register,"utf8"));
    if (!Number.isInteger(plan.seed)) throw new Error("missing frozen seed");
    const variantSkips = {};
    const rejectSkip = (mode,reason) => {
        const totals = variantSkips[mode] ||= {};
        totals[reason] = (totals[reason] || 0) + 1;
    };
    const bySubject = {};
    const cohort = read(path.join(input,"frozen/sources.jsonl"))
        .map(file => ({file, src:snapshot(Buffer.from(file.src,"base64"))}));
    const pool = cohort.filter(({file,src}) => {
        const stat = bySubject[file.subject] ||= {files:0,headings:0,admitted:0,skipped:{},withheld:{}};
        stat.files++;
        stat.headings += src.sections.length;
        const why = predictedSkip(Buffer.from(file.src,"base64"));
        if (why) {
            stat.skipped[why] = (stat.skipped[why] || 0) + 1;
        } else if (src.withheld.length) {
            for (const cause of src.withheld) stat.withheld[cause] = (stat.withheld[cause] || 0) + 1;
        } else if (src.sections.length) {
            stat.admitted += src.sections.length;
            return true;
        }
        return false;
    });
    const tallies = {};
    const witnesses = {};
    for (const [mode, [minimum,distinct]] of Object.entries({...plan.near,...plan.seeded})) {
        const {picked,...stat} = draw(eligible(mode,pool,plan.seed,rejectSkip),minimum,distinct,mode in plan.seeded ? minimum : distinct);
        tallies[mode] = stat;
        witnesses[mode] = picked;
    }
    const options = {};
    for (const [mode,quota] of Object.entries(plan.equal_modes)) {
        options[mode] = draw(eligible(mode,pool,plan.seed,rejectSkip),quota*3,quota).picked;
    }
    const equal = stratify(options,plan.equal_modes,300);
    Object.assign(witnesses,equal.selected);
    const sections = pool.reduce((n,c)=>n+c.src.sections.length,0);
    const allHeadings = Object.values(bySubject).reduce((n,row) => n+row.headings,0);
    const a1Floor = pool.length >= 300 && sections >= 2000;
    const admissionFloor = allHeadings > 0 && 100*sections >= 70*allHeadings;
    const receipt = {seed:plan.seed,files:pool.length,sections,allHeadings,a1Floor,admissionFloor,bySubject,
        tallies,variantSkips,equal:{modes:Object.fromEntries(Object.entries(equal.selected).map(([name,rows])=>[name,rows.length])),
            pooledShort:equal.pooledShort,shapeShort:equal.shapeShort}};
    fs.writeFileSync(output,JSON.stringify(receipt,null,2)+"\n");
    fs.writeFileSync(prepared,JSON.stringify(witnesses)+"\n");
    return !a1Floor || !admissionFloor || Object.values(tallies).some(row=>row.shortage) || equal.pooledShort;
}

if (require.main === module) process.exitCode = main(...process.argv.slice(2)) ? 1 : 0;
module.exports = {snapshot, outcome, apply, draw};

"use strict";

const fs = require("node:fs");
const path = require("node:path");
const {once} = require("node:events");
const {createHash} = require("node:crypto");
const {predictedSkip} = require("./skip.cjs");
const {snapshot, outcome, apply} = require("./t53-eligibility.cjs");

const identity = ({subject,path,blob}) => JSON.stringify([subject,path,blob]);
const sha = (bytes) => createHash("sha256").update(bytes).digest("hex");
const same = (a,b) => JSON.stringify(a) === JSON.stringify(b);
const read = (name) => fs.readFileSync(name,"utf8").split("\n").filter(Boolean).map(JSON.parse);
const word = (symbol) => JSON.stringify([symbol.line,symbol.signature,symbol.name]);
const source = (file) => Buffer.from(file.src,"base64");

function uvarint(size) {
    const bytes = [];
    for (; size >= 128; size = Math.floor(size/128)) bytes.push(size % 128 + 128);
    return Buffer.from([...bytes,size]);
}

function fingerprint(tokens) {
    const hash = createHash("sha256");
    for (const token of tokens) {
        for (const part of token) {
            const bytes = Buffer.from(part,"utf8");
            hash.update(uvarint(bytes.length));
            hash.update(bytes);
        }
    }
    return "v1:sha256:" + hash.digest("hex");
}

function oracleRows(native) {
    const offsets = [0];
    for (const raw of native.lines) offsets.push(offsets.at(-1) + Buffer.byteLength(raw));
    return native.sections.map((section) => {
        const body = section.body.map((line) => ["line",line]);
        const [level,name] = section.sig;
        const width = offsets[section.end] - offsets[section.end-1] -
            Number(native.lines[section.end-1].endsWith("\n"));
        return {name,line:section.line, signature:`h${level}`, end_line:section.end,
            node:{start_byte:offsets[section.line-1], end_byte:offsets[section.end-1]+width,
                line:section.line,col:1,end_line:section.end,end_col:width+1},
            signature_fingerprint:fingerprint([["level",`h${level}`],["text",name]]),
            body_fingerprint:body.length ? fingerprint(body) : "", body};
    });
}

function skipEvidence(result = {}) {
  const fields = ['symbols','facts','references','unresolved','notes'].filter(key => {
    const value = result[key];
    return value != null && (!Array.isArray(value) || value.length > 0);
  });
  if (result.dialect !== undefined && result.dialect !== '') fields.push('dialect');
  if (result.level !== undefined && result.level !== '') fields.push('level');
  if (result.incomplete !== undefined && result.incomplete !== false) fields.push('incomplete');
  return fields;
}

function inspect(native, result, expectedSkip) {
    const issues = [];
    const rows = result.symbols || [];
    if (expectedSkip) {
        if (!result.skipped && result.dialect === "markdown" && !result.incomplete) {
            return ["predicted-skip-was-read"];
        }
        if (result.skipped !== expectedSkip || skipEvidence(result).length) return ["wrong-skip-outcome"];
        return [];
    }
    if (result.skipped) return ["unexpected-product-skip"];
    if (result.incomplete || result.dialect !== "markdown") return ["incomplete-reader-outcome"];
    if (native.withheld.length) {
        if (native.sections.length && !rows.length) issues.push("unobserved-withhold");
        for (const row of rows) {
            if (row.node || row.body_fingerprint || row.signature_fingerprint || row.context || row.fingerprint_withheld !== "no-exact-node") {
                issues.push("admitted-in-withheld-file");
            }
        }
        return issues;
    }
    const expected = new Map(oracleRows(native).map((row) => [word(row),row]));
    for (const row of rows) {
        const want = expected.get(word(row));
        if (!want) {
            issues.push("extra-or-wrong-heading");
            continue;
        }
        expected.delete(word(row));
        if (row.kind !== "DocChunk" || row.end_line !== want.end_line || !same(row.node,want.node)) issues.push("wrong-range");
        if (row.signature_fingerprint !== want.signature_fingerprint) issues.push("wrong-signature");
        if ((row.body_fingerprint || "") !== want.body_fingerprint) issues.push("wrong-body");
        if (row.context || row.fingerprint_withheld) issues.push("unexpected-fingerprint-field");
    }
    for (const row of expected.values()) issues.push("missing-heading");
    return issues;
}

function withholdMutations(raw, native, mode) {
    const add = (text) => Buffer.concat([raw,Buffer.from(text)]);
    switch (mode) {
    case "container": return add("\n\n> # LX 74a nested heading\n");
    case "setext": return add("\n\nLX 74a alternate heading\n===\n");
    case "emptyHeading": return add("\n\n##\n");
    case "bareCR": return add("\nPhysical\rcarriage\n");
    case "headingControl": {
        const index = native.sections[0].line-1;
        const lines = [...native.lines];
        lines[index] = lines[index].replace(/(\r?\n)?$/, (_,term="") => "\v" + term);
        return Buffer.from(lines.join(""),"utf8");
    }
    case "bom": return Buffer.concat([Buffer.from([0xef,0xbb,0xbf]),raw]);
    case "invalid": return Buffer.concat([raw,Buffer.from([0x0a,0xff,0x0a])]);
    default: throw new Error(`unknown M7 control ${mode}`);
    }
}

async function prepare(census, registration, draws, out) {
    const plan = JSON.parse(fs.readFileSync(registration,"utf8"));
    const witnesses = JSON.parse(fs.readFileSync(draws,"utf8"));
    const files = new Map(read(path.join(census,"frozen/sources.jsonl")).map((file) => [identity(file),file]));
    const blocked = new Set([...files].filter(([,file]) => predictedSkip(source(file))).map(([id]) => id));
    const variantSkips = {};
    const skipVariant = (raw,mode) => {
        const skip = predictedSkip(raw);
        if (!skip) return false;
        const counts = variantSkips[mode] ||= {};
        counts[skip] = (counts[skip] || 0) + 1;
        return true;
    };
    const stream = fs.createWriteStream(out,{flags:"wx"});
    const sent = [];
    async function record(file,raw,caseID,mode) {
        const {subject,path,blob} = file;
        const line = JSON.stringify({subject,path,blob,case:caseID,mode,src:raw.toString("base64")});
        if (!stream.write(line+"\n")) await once(stream,"drain");
        sent.push([caseID,sha(raw)]);
    }
    const original = new Set();
    for (const [mode,cases] of Object.entries(witnesses)) {
        let n = 0;
        for (const row of cases) {
            const file = files.get(row.file);
            if (blocked.has(row.file)) throw new Error("mutation selected a generated file");
            const before = snapshot(source(file));
            const after = apply(before,row.edit);
            if (sha(after) !== row.afterSHA || !outcome(mode,before,snapshot(after),row.i)) {
                throw new Error(`mutation witness drift ${mode} ${n}`);
            }
            if (skipVariant(after,mode)) throw new Error("skipped mutation was offered to a bar");
            await record(file,after,`${mode}/${n++}`,mode);
            original.add(row.file);
        }
    }
    const natural = [...files].filter(([id]) => !blocked.has(id))
        .map(([id,file]) => [id,snapshot(source(file))]);
    const containerFiles = natural.filter(([,file]) => file.withheld.includes("container")).length;
    const frontMatterFiles = natural.filter(([,file]) => file.frontMatter && file.sections.length).length;
    const a4 = {};
    for (const [mode,quota] of Object.entries({
        container:Math.max(0,30-containerFiles),
        setext:10,emptyHeading:10,bareCR:10,headingControl:10,bom:10,invalid:10,
    })) {
        if (!quota) {
            a4[mode] = 0;
            continue;
        }
        const order = [...files].sort(([a],[b]) => sha(`${plan.seed}:${mode}:${a}`).localeCompare(sha(`${plan.seed}:${mode}:${b}`)));
        let count = 0;
        for (const [id,file] of order) {
            if (blocked.has(id)) continue;
            const raw = source(file);
            const first = snapshot(raw);
            if (first.withheld.length || first.sections.length === 0) continue;
            const after = withholdMutations(raw,first,mode);
            if (skipVariant(after,mode)) continue;
            const state = snapshot(after).withheld;
            if (!same(state,[mode])) continue;
            await record(file,after,`withhold-${mode}/${count++}`,`withhold-${mode}`);
            if (count === quota) break;
        }
        a4[mode] = count;
        if (count < quota) throw new Error(`A4 ${mode} native supply ${count}/${quota}`);
    }
    const frontFloor = Math.max(0,30-frontMatterFiles);
    let seededFrontMatter = 0;
    for (const [id,first] of natural) {
        if (seededFrontMatter >= frontFloor) break;
        if (first.frontMatter || first.sections.length === 0 || first.withheld.length) continue;
        const file = files.get(id);
        const after = Buffer.concat([Buffer.from("---\ntitle: LX 74a synthetic\n---\n"),source(file)]);
        if (skipVariant(after,"front-matter")) continue;
        const next = snapshot(after);
        if (!next.frontMatter || next.withheld.length || next.sections.length !== first.sections.length ||
            first.sections.some((section,i) => !same(section.sig,next.sections[i].sig) || section.line+3 !== next.sections[i].line)) continue;
        await record(file,after,`front-matter/${seededFrontMatter++}`,"front-matter");
    }
    if (seededFrontMatter < frontFloor) throw new Error(`A5 native supply ${seededFrontMatter}/${frontFloor}`);
    stream.end();
    await once(stream,"finish");
    console.log(JSON.stringify({records:sent.length,baseFiles:original.size,containerFiles,frontMatterFiles,
        seededWithholds:a4,seededFrontMatter,variantSkips,inputDigests:sent},null,2));
}

function project(result) {
    return {...result,symbols:(result.symbols || []).map((record) => {
        const {node,body_fingerprint,signature_fingerprint,fingerprint_withheld,...incumbent} = record;
        return incumbent;
    })};
}

function grade(census, originalName, productName, variantsName, variantProductName, privateName) {
    if (!privateName) throw new Error("grade requires a private case destination");
    const base = read(path.join(census,"frozen/sources.jsonl"));
    const legacy = originalName === "-" ? null : read(originalName);
    const changed = read(productName);
    const variants = read(variantsName);
    const variantResults = read(variantProductName);
    if (base.length !== changed.length || legacy && base.length !== legacy.length || variants.length !== variantResults.length) {
        throw new Error("incomplete comparison input");
    }
    const issues = {};
    const details = [];
    const tally = {files:base.length,headings:0,skipped:{},withheld:{},withheldSymbols:0,bySubject:{},
        admittedFiles:0,admittedSections:0,emptyBodies:0,frontMatter:0,legacy:0,mutations:{},seededWithholds:{},
        signatureClasses:0,bodyClasses:0};
    const signatures = new Map(), bodies = new Map();
    const hit = (failed,item,status) => {
        issues[failed] = (issues[failed] || 0) + 1;
        details.push({path:item.path,subject:item.subject,case:item.case || "",failed,...status});
    };
    const compare = (item,wire,expectedSkip) => {
        if (identity(item) !== identity(wire) || (item.case || "") !== wire.case) throw new Error("wire ordering drift");
        const native = snapshot(source(item));
        const problems = wire.read_error ? ["incomplete-reader-outcome"] : inspect(native,wire.result,expectedSkip);
        const knownSkips = ["binary","oversize","generated","ambiguous","unclassified","no-extractor","deadline","not-linked"];
        const skip = wire.result.skipped;
        const observed = wire.read_error ? "error" : skip ? (knownSkips.includes(skip) ? skip : "other-skip") :
            wire.result.incomplete ? "incomplete" : wire.result.dialect === "markdown" ? "read" : "wrong-dialect";
        for (const failed of problems) {
            const evidence = failed === "wrong-skip-outcome" ? skipEvidence(wire.result) : undefined;
            hit(failed,item,{expected:expectedSkip || "read",observed,evidence});
        }
        return native;
    };
    for (let i = 0; i < base.length; i++) {
        const [item,old,wire] = [base[i],legacy?.[i],changed[i]];
        if (old && identity(item) !== identity(old)) throw new Error("legacy ordering drift");
        const known = predictedSkip(source(item));
        const native = compare(item,wire,known);
        tally.headings += native.sections.length;
        const subject = tally.bySubject[item.subject] ||= {files:0,headings:0,admitted:0,skipped:{},withheld:{},mutations:{}};
        subject.files++;
        subject.headings += native.sections.length;
        if (known) {
            subject.skipped[known] = (subject.skipped[known] || 0) + 1;
            const record = tally.skipped[known] ||= {files:0,headings:0};
            record.files++;
            record.headings += native.sections.length;
        } else if (native.withheld.length) {
            for (const name of native.withheld) {
                tally.withheld[name] = (tally.withheld[name]||0)+1;
                subject.withheld[name] = (subject.withheld[name]||0)+1;
            }
            tally.withheldSymbols += (wire.result.symbols || []).length;
        } else if (native.sections.length) {
            tally.admittedFiles++;
            tally.admittedSections += native.sections.length;
            subject.admitted += native.sections.length;
            for (const row of oracleRows(native)) {
                const signature = JSON.stringify([row.signature,row.name]);
                if (signatures.has(row.signature_fingerprint) && signatures.get(row.signature_fingerprint) !== signature) hit("signature-collision",item);
                signatures.set(row.signature_fingerprint,signature);
                if (row.body_fingerprint) {
                    const body = JSON.stringify(row.body);
                    if (bodies.has(row.body_fingerprint) && bodies.get(row.body_fingerprint) !== body) hit("body-collision",item);
                    bodies.set(row.body_fingerprint,body);
                } else {
                    tally.emptyBodies++;
                }
            }
        }
        if (!known && native.frontMatter && native.sections.length) {
            const want = native.sections.map((row) => JSON.stringify([row.line,`h${row.sig[0]}`,row.sig[1]])).sort();
            const observed = (wire.result.symbols || []).map(word).sort();
            if (!same(want,observed)) hit("front-matter-heading-set",item);
            tally.frontMatter++;
        }
        if (old) {
            if (same(old.daemon,wire.daemon) && same(old.result,project(wire.result))) {
                tally.legacy++;
            } else {
                hit("legacy-drift",item);
            }
        }
    }
    for (let i = 0; i < variants.length; i++) {
        const item = variants[i];
        const expectedSkip = predictedSkip(source(item));
        const native = compare(item,variantResults[i],expectedSkip);
        if (expectedSkip) continue;
        tally.mutations[item.mode] = (tally.mutations[item.mode]||0)+1;
        const modes = tally.bySubject[item.subject].mutations;
        modes[item.mode] = (modes[item.mode] || 0) + 1;
        for (const cause of native.withheld) {
            tally.seededWithholds[cause] = (tally.seededWithholds[cause]||0)+1;
        }
    }
    tally.signatureClasses = signatures.size;
    tally.bodyClasses = bodies.size;
    const privateBytes = Buffer.from(JSON.stringify(details) + "\n");
    fs.writeFileSync(privateName,privateBytes,{flag:"wx",mode:0o600});
    console.log(JSON.stringify({tally,issues,privateCases:details.length,privateSHA256:sha(privateBytes)},null,2));
    return Object.keys(issues).length ? 1 : 0;
}

async function main(args) {
    const [mode,...rest] = args;
    if (mode === "prepare") await prepare(...rest);
    else if (mode === "grade") process.exitCode = grade(...rest);
    else throw new Error("choose prepare or grade");
}

if (require.main === module) main(process.argv.slice(2)).catch((error) => {
    console.error(error);
    process.exitCode = 1;
});
module.exports = {fingerprint,oracleRows,inspect};

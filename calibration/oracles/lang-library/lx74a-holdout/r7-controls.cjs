"use strict";
const assert = require("node:assert/strict");
const {inspect} = require("./t53-proof.cjs");
const native = {withheld:[],sections:[]};
const read = {dialect:"markdown",symbols:[]};
const skipped = {skipped:"generated",symbols:[]};
assert.deepEqual(inspect(native,read,"generated"),["predicted-skip-was-read"]);
assert.deepEqual(inspect(native,skipped,""),["unexpected-product-skip"]);
assert.deepEqual(inspect(native,skipped,"generated"),[]);
for (const reason of ["generated","binary","oversize"]) {
    const valid = {skipped:reason,language:"md",dialect:"",level:"",incomplete:false,
        symbols:[],facts:[],references:[],unresolved:[],notes:[]};
    assert.deepEqual(inspect(native,valid,reason),[]);
    for (const [field,value] of [["dialect","markdown"],["level","L1"],["incomplete",true]]) {
        assert.deepEqual(inspect(native,{...valid,[field]:value},reason),["wrong-skip-outcome"]);
    }
}

assert.deepEqual(inspect(native,{...read,incomplete:true},""),["incomplete-reader-outcome"]);
const {predictedSkip} = require("./skip.cjs");
assert.equal(predictedSkip(Buffer.from("<!-- @generated -->\n# Title\n")),"generated");
assert.equal(predictedSkip(Buffer.from("// @generated\n# Title\n")),null);
assert.equal(predictedSkip(Buffer.from("text <!-- @generated -->\n# Title\n")),null);
console.log("Markdown native skip and both transport-discrepancy directions");
const cp = require("node:child_process");
const fs = require("node:fs");
const path = require("node:path");
const workspace = process.argv[2];
fs.mkdirSync(workspace);
fs.mkdirSync(path.join(workspace,"frozen"));
function authored(file, bytes) {
    return {subject:"synthetic",path:file,blob:file,case:"",src:Buffer.from(bytes).toString("base64")};
}
const authoredRows = [authored("predicted.md","<!-- @generated -->\n"), authored("unexpected.md",""), authored("incomplete.md",""), authored("contradictory.md","<!-- @generated -->\n")];
const wires = [
    {...authoredRows[0],result:read},
    {...authoredRows[1],result:skipped},
    {...authoredRows[2],result:read,read_error:true},
    {...authoredRows[3],result:{...skipped,dialect:"markdown",level:"L1",incomplete:true}},
];
const write = (name, rows) => fs.writeFileSync(path.join(workspace,name),rows.map(row => JSON.stringify(row)+"\n").join(""));
write("frozen/sources.jsonl",authoredRows);
write("wires.jsonl",wires);
write("variants.jsonl",[]);
const privatePath = path.join(workspace,"private.json");
const replay = cp.spawnSync(process.execPath,[path.join(__dirname,"t53-proof.cjs"),"grade",workspace,"-",path.join(workspace,"wires.jsonl"),
    path.join(workspace,"variants.jsonl"),path.join(workspace,"variants.jsonl"),privatePath],{encoding:"utf8"});
assert.equal(replay.status,1,replay.stderr);
const report = JSON.parse(replay.stdout);
const bytes = fs.readFileSync(privatePath);
const details = JSON.parse(bytes);
assert.equal(fs.statSync(privatePath).mode & 0o777,0o600);
assert.equal(report.privateSHA256,require("node:crypto").createHash("sha256").update(bytes).digest("hex"));
assert.deepEqual(report.issues,{"predicted-skip-was-read":1,"unexpected-product-skip":1,"incomplete-reader-outcome":1,"wrong-skip-outcome":1});
assert.equal(report.privateCases,4);
assert.equal(details.length,4);
assert.equal(replay.stdout.includes("predicted.md"),false);
assert.equal(replay.stdout.includes("unexpected.md"),false);
assert.equal(replay.stdout.includes("incomplete.md"),false);
assert.equal(replay.stdout.includes("contradictory.md"),false);
assert.deepEqual(details[3].evidence,["dialect","level","incomplete"]);
console.log("Each aggregate disagreement is sealed to its private case without a filename in the aggregate");

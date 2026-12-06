"use strict";
const assert = require("node:assert/strict");
const {snapshot} = require("./t53-eligibility.cjs");
const {fingerprint,oracleRows,inspect} = require("./t53-proof.cjs");

const source = snapshot(Buffer.from("# **Raw**\r\n\r\nParagraph\r\n\r\n~~~\r\n# Fenced\r\n~~~\r\n## Empty\r\n"));
const publish = (native) => ({dialect:"markdown",skipped:"",symbols:oracleRows(native).map(row => ({kind:"DocChunk",...row}))});
const gold = publish(source);
assert.deepEqual(inspect(source,gold,""),[]);
const foul = (name,native,mutate,reason,skip="") => {
    const specimen = structuredClone(gold);
    mutate(specimen);
    assert(inspect(native,specimen,skip).includes(reason),name);
    console.log(`A7 rejects ${name}`);
};
foul("shifted span",source,w => w.symbols[0].node.start_byte++,"wrong-range");
foul("missing section",source,w => w.symbols.pop(),"missing-heading");
foul("fenced extra section",source,w => w.symbols.push({...w.symbols[0],name:"Fenced",line:6}),"extra-or-wrong-heading");
foul("wrong body value",source,w => w.symbols[0].body_fingerprint = "v1:sha256:"+"0".repeat(64),"wrong-body");
const setext = snapshot(Buffer.from("# First\n\nAlternate\n===\n"));
foul("admitted setext file",setext,() => {},"admitted-in-withheld-file");
foul("kept line terminator",source,w => w.symbols[0].body_fingerprint = fingerprint([["line","Paragraph\r\n"]]),"wrong-body");
foul("valued empty body",source,w => w.symbols[1].body_fingerprint = fingerprint([]),"wrong-body");
foul("rendered name",source,w => w.symbols[0].name = "Raw","extra-or-wrong-heading");
const container = snapshot(Buffer.from("# First\n\n> # Nested\n"));
foul("admitted container file",container,() => {},"admitted-in-withheld-file");
foul("generated symbol",source,w => w.skipped = "generated","wrong-skip-outcome","generated");

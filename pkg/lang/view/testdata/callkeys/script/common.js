const process = require("node:process");
const a = process.env.REQUIRED;
const { env } = require("process");
const b = env.PULLED;
const { SECOND } = env;
module.exports = { ...process.env, name: process.env[a] };
function f({ DEFAULTED } = process.env) {}

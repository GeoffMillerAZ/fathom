const req = require("path");
const { join: pulled } = require("node:path");

req.join(__dirname, "req");
pulled(__dirname, "pulled");
pulled(__dirname, __filename);

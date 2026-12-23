const plain = process.env.HOME;
const quoted = process.env["DATABASE_URL"];
const template = process.env[`LOG_LEVEL`];
const chained = process.env?.PORT;
const both = process?.env?.["HOST"];
const asserted = process.env.REGION!;
const wrapped = (process.env as Record<string, string>).ZONE;

declare const name: string;
const dynamic = process.env[name];
const built = process.env[`APP_${name}`];
const joined = process.env["APP_" + name];
const notAName = process.env["not a name"];

const all = process.env;
const spread = { ...process.env };
const keys = Object.keys(process.env);
for (const key in process.env) console.log(key);
const has = process.env.hasOwnProperty("HOME");
const kind = typeof process.env;
const item = typeof process.env.SHELL;
const guard = typeof process !== "undefined";
type Env = typeof process.env;
const flag = "CI" in process.env;

const { USER, LANG: locale, EDITOR = "vi", ["TERM"]: term, [name]: other, ...rest } = process.env;
const {
  env: { COLUMNS },
} = process;
let target: string | undefined;
({ TZ: target } = process.env);
function defaults({ PAGER, ...more }: NodeJS.ProcessEnv = process.env) {}
function whole(env = process.env) {}

process.env.SET = "1";
process.env["SET_TOO"] = process.env.SOURCE;
delete process.env.GONE;
process.env = {};
[process.env.ARRAY_TARGET] = ["a"];
({ a: process.env.OBJECT_TARGET } = { a: "b" });
process.env.APPEND += "x";
process.env.FALLBACK ||= "y";
process.env[process.env.INNER!] = "z";
const length = process.env.PATH!.length;
const meta = import.meta.env.VITE_KEY;

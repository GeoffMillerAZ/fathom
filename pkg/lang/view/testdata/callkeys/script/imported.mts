import proc from "node:process";
import { env, env as renamed } from "process";
import * as space from "node:process";

const a = proc.env.FROM_DEFAULT;
const b = env.FROM_NAMED;
const c = renamed["FROM_ALIAS"];
const d = space.env.FROM_NAMESPACE;
const e = env;
const f = { env };
const { FROM_PULL } = env;

export function local(env: Record<string, string>) {
  return env.NOT_THE_ENVIRONMENT;
}

import { env } from "node:process";

interface Runner {
  run(process: string): void;
  (env: string): void;
  new (process: string): Runner;
}
type Callback = (env: string, process: string) => void;
type Maker = new (env: string) => Runner;
let hook: (process: number) => void;
const cast = hook as (env: string) => void;
abstract class Base {
  abstract stop(env: string): void;
  start(process: string): void;
  start(process: any) {}
}
function over(process: string): void;
export function over() {}

export const a = process.env.AFTER_SIGNATURES;
export const b = env.IMPORTED_AFTER_SIGNATURES;

export class Service {
  constructor(private a: string, b: number) {}
  run(a: string) {}
  static make(a: string) {}
  handle = (a: string, b: string) => {};
  #hidden(a: string) {}
  get size() { return 1; }
  set size(v: number) {}
  get turns() { return 1; }
  @Bound() wrapped(a: string) {}
  over(a: string): void;
  over(a: any) {}
  twice(a: string) {}
  static kept(a: string) {}
}
@Injectable()
export class Decorated {
  run(a: string) {}
}
export abstract class Base {
  abstract load(a: string): void;
}
export const Inline = class {
  run(a: string) {}
};
export function over(a: string): void;
export function over(a: any) {}
export const memo = wrap((a: string) => a);
export const api = { get(a: string) {} };
declare function ambient(a: string): void;

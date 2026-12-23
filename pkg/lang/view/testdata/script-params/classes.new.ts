export class Service {
  constructor(private a: string) {}
  run(a: string, b: number) {}
  make(a: string) {}
  handle = (b: string, a: string) => {};
  #hidden() {}
  get size() { return 2; }
  set size(v: number) {}
  turns() { return 1; }
  @Bound() wrapped() {}
  over(a: string): void;
  over() {}
  twice(a: string) {}
  twice(b: string) {}
  static kept(a: string) {}
}
@Injectable()
export class Decorated {
  run() {}
}
export abstract class Base {
  abstract load(a: string, b: string): void;
}
export const Inline = class {
  run() {}
};
export function over(a: string): void;
export function over() {}
export const memo = wrap(() => 1);
export const api = { get() {} };
declare function ambient(): void;

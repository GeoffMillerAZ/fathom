export function child(process: { env: Record<string, string> }) {
  return process.env.FROM_PARAMETER;
}

export function later() {
  const value = process.env.BEFORE_DECLARATION;
  const process = { env: {} as Record<string, string> };
  return value;
}

export const global1 = globalThis.process.env.FROM_GLOBAL_THIS;
export const outside = process.env.STILL_GLOBAL;

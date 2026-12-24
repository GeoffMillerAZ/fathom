import { registerHooks } from "node:module";
registerHooks({ load: (url, ctx, next) => url.endsWith(".json")
  ? next(url, { ...ctx, importAttributes: { type: "json" } }) : next(url, ctx) });

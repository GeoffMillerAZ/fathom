export const View = () => <div title={process.env.TITLE}>{process.env["BODY"]}</div>;
const { env } = process;
export const v = env.FROM_PROCESS_PATTERN;

import { createClient } from "./index.ts";
export type { Options, RequestResult } from "./index.ts";
export const client = createClient("/api/v9");

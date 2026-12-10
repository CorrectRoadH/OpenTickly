import { sanitizeReturnPath } from "../lib/return-path.ts";

export type LoginSearch = {
  redirect?: unknown;
};

export function parseLoginSearch(search: LoginSearch | undefined): { redirect?: string } {
  const redirect = sanitizeReturnPath(search?.redirect);
  return redirect ? { redirect } : {};
}

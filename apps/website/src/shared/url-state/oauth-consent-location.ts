import { z } from "zod";

const requestIdSchema = z.preprocess(
  (value) => (typeof value === "string" ? value.trim() : undefined),
  z.string().min(1).optional(),
);

export type OAuthConsentSearch = {
  request?: unknown;
};

export function parseOAuthConsentSearch(search: OAuthConsentSearch | undefined): {
  request?: string;
} {
  const parsed = requestIdSchema.safeParse(search?.request);
  return parsed.success && parsed.data ? { request: parsed.data } : {};
}

import { z } from "zod";
import { useGetInstanceHealth } from "../api/generated/admin/queries.gen.ts";
import { getInstanceHealthResponseSchema } from "../api/generated/admin/schemas.gen.ts";

// Go time.Now() can include an RFC 3339 offset on self-hosted instances.
const healthSchema = getInstanceHealthResponseSchema.extend({
  checked_at: z.iso.datetime({ offset: true }),
});

export function useInstanceHealthQuery() {
  return useGetInstanceHealth({
    query: {
      select: (value) => healthSchema.parse(value),
      refetchInterval: 30_000,
      retry: false,
    },
  });
}

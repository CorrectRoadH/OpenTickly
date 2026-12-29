import type { ModelsRate } from "../../shared/api/generated/public-track/types.gen.ts";

export function findActiveRate(rates: Array<ModelsRate> | undefined): ModelsRate | undefined {
  const now = Date.now();
  return rates?.find(
    (rate) =>
      !rate.deleted_at &&
      (!rate.start || Date.parse(rate.start) <= now) &&
      (!rate.end || Date.parse(rate.end) > now),
  );
}

/**
 * Format rate amount in currency units to a 2-decimal display value.
 */
export function formatRateAmount(amount: number | undefined): string {
  if (amount === undefined || amount === 0) return "0.00";
  return amount.toFixed(2);
}

import i18n from "../../app/i18n.ts";

export function normalizeCurrencyCode(currency?: string | null): string {
  return currency && /^[a-z]{3}$/i.test(currency) ? currency.toUpperCase() : "USD";
}

export function formatCurrencyAmount(amount: number, currency?: string | null): string {
  return new Intl.NumberFormat(i18n.language, {
    style: "currency",
    currency: normalizeCurrencyCode(currency),
  }).format(amount);
}

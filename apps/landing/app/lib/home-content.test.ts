import { describe, expect, it } from "vite-plus/test";
import { resolveHomeLinks } from "./home-content";
import { i18n } from "./i18n";
import { homeContentEn } from "./home-content.en";
import { homeUseCaseItems } from "./home-use-cases";

function collectText(value: unknown): string[] {
  if (typeof value === "string") return [value];
  if (Array.isArray(value)) return value.flatMap(collectText);
  if (value && typeof value === "object") return Object.values(value).flatMap(collectText);
  return [];
}

function countEnglishWords(values: string[]) {
  return values.join(" ").match(/[A-Za-z0-9]+(?:[-'][A-Za-z0-9]+)*/g)?.length ?? 0;
}

describe("home page content", () => {
  it("keeps the English homepage above the thin-content floor", () => {
    const words = countEnglishWords([
      ...collectText(homeContentEn),
      ...collectText(homeUseCaseItems),
    ]);
    expect(words).toBeGreaterThanOrEqual(300);
  });
});

describe("hosted demo links", () => {
  it.each(i18n.languages)(
    "sends %s hero and proof CTAs to registration with their own UTM",
    (locale) => {
      const { demoHref, proofItems } = resolveHomeLinks(locale);
      const proofDemoLinks = proofItems
        .map(({ href }) => new URL(href, "https://opentoggl.com"))
        .filter(({ hostname }) => hostname === "track.opentoggl.com");
      expect(proofDemoLinks).toHaveLength(1);
      for (const [url, medium, campaign] of [
        [new URL(demoHref), "hero_cta", "try_demo"],
        ...proofDemoLinks.map((url) => [url, "proof_card", "home"] as const),
      ] as const) {
        expect(url.origin).toBe("https://track.opentoggl.com");
        expect(url.pathname).toBe("/register");
        expect(Object.fromEntries(url.searchParams)).toEqual({
          utm_source: "opentickly_landing",
          utm_medium: medium,
          utm_campaign: campaign,
          utm_content: locale,
        });
      }
    },
  );
});

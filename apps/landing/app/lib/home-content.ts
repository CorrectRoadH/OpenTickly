import { homeContentEn } from "./home-content.en";
import { homeContentZh } from "./home-content.zh";
import { homeContentEs } from "./home-content.es";
import { homeContentJa } from "./home-content.ja";
import { homeContentFr } from "./home-content.fr";
import { homeContentKo } from "./home-content.ko";
import { homeContentPl } from "./home-content.pl";
import { homeContentPt } from "./home-content.pt";

import { demoUrl } from "./seo";
import { appendSlot, appendUtm } from "./utm";

export const homeContent = {
  en: homeContentEn,
  zh: homeContentZh,
  es: homeContentEs,
  ja: homeContentJa,
  fr: homeContentFr,
  ko: homeContentKo,
  pl: homeContentPl,
  pt: homeContentPt,
} as const;

export function resolveHomeLinks(locale: keyof typeof homeContent) {
  const demoHref = appendUtm(demoUrl, {
    source: "opentickly_landing",
    medium: "hero_cta",
    campaign: "try_demo",
    content: locale,
  });

  const proofItems = homeContent[locale].proof.items.map((item) => {
    if (!item.href.startsWith("http")) return item;
    // GitHub ignores UTM; use ?s=<slot> so Ahrefs outbound report splits by slot.
    if (item.href.includes("github.com")) {
      return { ...item, href: appendSlot(item.href, "proof_card") };
    }
    // demo (track.opentoggl.com) keeps UTM so the future landing→demo
    // attribution work (GOALS.md deferred) has an initial signal to read.
    return {
      ...item,
      href: appendUtm(item.href, {
        source: "opentickly_landing",
        medium: "proof_card",
        campaign: "home",
        content: locale,
      }),
    };
  });

  return { demoHref, proofItems };
}

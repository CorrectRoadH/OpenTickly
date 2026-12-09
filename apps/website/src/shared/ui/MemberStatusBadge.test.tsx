/* @vitest-environment jsdom */

import { render, screen } from "@testing-library/react";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vite-plus/test";

import { MemberStatusBadge } from "./MemberStatusBadge.tsx";

const tokens = readFileSync(
  resolve(import.meta.dirname, "../../../../../packages/web-ui/src/tokens.css"),
  "utf8",
);

function colorValue(theme: "dark" | "light", token: string): string {
  const section =
    theme === "dark"
      ? tokens.split('[data-theme="light"]')[0]!
      : tokens.split('[data-theme="light"]')[1]!;
  const match = section.match(new RegExp(`--${token}:\\s*(#[0-9a-f]{6})`, "i"));
  if (!match) throw new Error(`Missing ${token} for ${theme} theme`);
  return match[1]!;
}

function luminance(hex: string): number {
  const channels = [1, 3, 5].map((offset) => {
    const channel = Number.parseInt(hex.slice(offset, offset + 2), 16) / 255;
    return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * channels[0]! + 0.7152 * channels[1]! + 0.0722 * channels[2]!;
}

function contrast(first: string, second: string): number {
  const values = [luminance(first), luminance(second)].sort((a, b) => b - a);
  return (values[0]! + 0.05) / (values[1]! + 0.05);
}

describe("MemberStatusBadge", () => {
  it.each(["success", "danger", "warning"] as const)(
    "%s is readable in dark and light themes",
    (tone) => {
      render(<MemberStatusBadge tone={tone}>Status</MemberStatusBadge>);
      const badge = screen.getByText("Status");
      const backgroundToken = badge.className.match(/bg-\[var\(--(track-[\w-]+)\)\]/)?.[1];
      const textToken = badge.className.match(/text-\[var\(--(track-[\w-]+)\)\]/)?.[1];
      expect(backgroundToken).toBeTruthy();
      expect(textToken).toBeTruthy();

      for (const theme of ["dark", "light"] as const) {
        expect(
          contrast(colorValue(theme, backgroundToken!), colorValue(theme, textToken!)),
        ).toBeGreaterThanOrEqual(4.5);
      }
    },
  );
});

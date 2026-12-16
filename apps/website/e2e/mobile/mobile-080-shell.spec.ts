import { test, expect } from "@playwright/test";
import { mobileChromeDevice } from "../fixtures/mobile-device.ts";
import { pollCurrentRunningEntry } from "../fixtures/e2e-api.ts";
import { registerMobileUxUser, snap } from "./mobile-ux-helpers.ts";
test.use({ ...mobileChromeDevice, viewport: { width: 393, height: 852 } });
test.beforeEach(async ({ page }) => {
  await registerMobileUxUser(page, test.info());
  await page.goto("/m/me");
});
test("minimize by dragging, restore both modes and discard", async ({ page }) => {
  const input = page.getByPlaceholder("What are you working on?");
  const sheet = page.getByTestId("mobile-timer-draft");
  await input.fill("Restore me");
  await sheet.getByText("Billable", { exact: true }).click();
  const duration = sheet.getByTestId("mobile-duration-input");
  await duration.fill("10m");
  await duration.press("Enter");
  await sheet.getByText("Add time entry").click();
  await duration.fill("45m");
  await duration.press("Enter");
  const grip = sheet.getByRole("button", { name: "Minimize draft" });
  const box = await grip.boundingBox();
  if (!box) throw Error("Missing grip");
  await page.mouse.move(box.x + 20, box.y + 8);
  await page.mouse.down();
  await page.mouse.move(box.x + 20, box.y + 112, { steps: 5 });
  await page.mouse.up();
  await expect(sheet).toBeHidden();
  await page.reload();
  await expect(input).toHaveValue("Restore me");
  await input.tap();
  await expect(duration).toHaveValue("0:45:00");
  await expect(sheet.getByRole("button", { name: "Billable" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await snap(page, "restored");
  await sheet.getByText("Timer", { exact: true }).click();
  await expect(duration).toHaveValue(/^0:10:/);
  await sheet.getByRole("button", { name: "Discard draft" }).click();
  await page.reload();
  await expect(input).toHaveValue("");
});
test("scan an exported image locally and confirm before starting", async ({ page }) => {
  const input = page.getByPlaceholder("What are you working on?");
  await input.fill("Local QR");
  await page.getByRole("button", { name: "QR code", exact: true }).click();
  const buffer = await page.getByTestId("start-link-qr").locator("svg").last().screenshot();
  await page.keyboard.press("Escape");
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Scan QR code" }).click();
  const scanner = page.getByTestId("timer-scanner");
  await scanner
    .locator("input[type=file]")
    .setInputFiles({ name: "link.png", mimeType: "image/png", buffer });
  await expect(scanner.getByText("Local QR")).toBeVisible();
  await expect(page.getByRole("button", { name: "Stop timer" })).toHaveCount(0);
  await snap(page, "scan-confirm");
  await scanner.getByRole("button", { name: "Start timer" }).click();
  await expect(page.getByRole("button", { name: "Stop timer" })).toBeVisible();
  expect((await pollCurrentRunningEntry(page)).body.description).toBe("Local QR");
});
test("camera stops even if permission arrives after closing", async ({ page }) => {
  await page.evaluate(() => {
    Object.defineProperty(navigator, "mediaDevices", {
      configurable: true,
      value: {
        getUserMedia: () =>
          new Promise((resolve) => {
            document.body.dataset.requested = "yes";
            window.addEventListener(
              "allow-camera",
              () =>
                resolve({
                  getTracks: () => [
                    {
                      stop: () => {
                        document.body.dataset.stopped = "yes";
                      },
                    },
                  ],
                }),
              { once: true },
            );
          }),
      },
    });
  });
  await page.getByRole("button", { name: "Scan QR code" }).click();
  await expect(page.locator("body")).toHaveAttribute("data-requested", "yes");
  await page.keyboard.press("Escape");
  await page.evaluate(() => window.dispatchEvent(new Event("allow-camera")));
  await expect(page.locator("body")).toHaveAttribute("data-stopped", "yes");
});

test("a camera frame decodes locally, releases the camera and keeps the draft on cancel", async ({
  page,
}) => {
  const input = page.getByPlaceholder("What are you working on?");
  await input.fill("Live frame");
  await page.getByRole("button", { name: "QR code", exact: true }).click();
  await page
    .getByTestId("start-link-qr")
    .locator("svg")
    .last()
    .evaluate(async (svg) => {
      const image = new Image();
      image.src =
        "data:image/svg+xml;charset=utf-8," +
        encodeURIComponent(new XMLSerializer().serializeToString(svg));
      await image.decode();
      const canvas = document.createElement("canvas");
      canvas.width = canvas.height = 400;
      const ctx = canvas.getContext("2d")!;
      Object.defineProperty(navigator, "mediaDevices", {
        configurable: true,
        value: {
          getUserMedia: async () => {
            const stream = canvas.captureStream(12);
            const track = stream.getVideoTracks()[0];
            function paint() {
              if (track.readyState === "ended") {
                document.body.dataset.released = "yes";
                return;
              }
              ctx.drawImage(image, 0, 0, 400, 400);
              requestAnimationFrame(paint);
            }
            paint();
            return stream;
          },
        },
      });
    });
  await page.keyboard.press("Escape");
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Scan QR code" }).click();
  await expect(page.getByTestId("timer-scanner").getByText("Live frame")).toBeVisible();
  await expect(page.locator("body")).toHaveAttribute("data-released", "yes");
  await page.keyboard.press("Escape");
  await expect(input).toHaveValue("Live frame");
  await page.getByRole("button", { name: "Log out" }).click();
  await expect(page.getByRole("button", { name: "Log in" })).toBeVisible();
  expect(
    await page.evaluate(() =>
      Object.keys(localStorage).filter((k) => k.startsWith("opentickly:mobile-draft:")),
    ),
  ).toEqual([]);
});

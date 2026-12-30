import { test, expect } from "@playwright/test";
import { execFileSync } from "node:child_process";
test("server finishes a ZIP64 job after closing the tab", async ({
  page,
  context,
}) => {
  await page.goto("/");
  await page.locator("input").fill(process.env.ADMIN_PASSWORD!);
  await page.getByText("Sign in", { exact: true }).click();
  await page.getByText("Browse files").click();
  await page.getByText("/games", { exact: true }).click();
  await page.getByText("Studio Sessions.zip", { exact: true }).waitFor();
  await page.screenshot({ path: "test-results/browser.png" });
  await page.getByText("Studio Sessions.zip", { exact: true }).click();
  await page.getByText("Add to queue").click();
  const jobs = async () =>
    (
      (await (
        await context.request.post("/api/jobs", {
          headers: { "X-Extractarr": "1" },
          data: {},
        })
      ).json()) || []
    )
      .reverse()
      .find((j: any) => j.Name === "Studio Sessions.zip");
  await expect
    .poll(async () => (await jobs())?.State, { intervals: [20] })
    .toBe("Extracting");
  await page.close();
  const after = await jobs();
  expect(after.Done).toBeLessThan(after.Total);
  await expect
    .poll(async () => (await jobs()).State, { timeout: 90000 })
    .toBe("Completed");
  expect(
    Number(
      execFileSync("docker", [
        "compose",
        "exec",
        "-T",
        "extractarr",
        "stat",
        "-c",
        "%s",
        "/games/Studio Sessions/session.dat",
      ]),
    ),
  ).toBe(512 * 1024 ** 2);
  const again = await context.newPage();
  await again.goto("/");
  await again
    .getByText("Studio Sessions.zip", { exact: true })
    .first()
    .waitFor();
  await again.screenshot({ path: "test-results/dashboard.png" });
});

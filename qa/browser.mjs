import { chromium } from "playwright";
import assert from "node:assert/strict";
import jsQR from "jsqr";
import { mkdir } from "node:fs/promises";
import { createHash } from "node:crypto";

const base = process.argv[2] || "http://127.0.0.1:19323";
assert.match(
  base,
  /^https?:\/\/(?:127\.0\.0\.1|localhost|192\.168\.10\.44):[0-9]+$/,
);
const browser = await chromium.launch({
  channel: "chrome",
  headless: true,
  chromiumSandbox: true,
});
const report = {};
try {
  const errors = [];
  await mkdir("out/screens", { recursive: true });
  const page = async (width, height) => {
    const p = await browser.newPage({ viewport: { width, height } });
    p.setDefaultTimeout(6500);
    p.on("pageerror", (e) => errors.push(e.message));
    return p;
  };
  const snap = async (p, n) => {
    await p.evaluate(() => document.fonts.ready);
    assert.ok(
      await p.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth + 1,
      ),
      n + " overflow",
    );
    await p.screenshot({ path: "out/screens/" + n + ".png" });
  };
  const tv = await page(1280, 720);
  await tv.goto(base + "/demo/");
  await tv.waitForSelector("#remote");
  const code = await tv.locator("#code").textContent();
  assert.match(code, /^[0-9]{6}$/);
  const pixels = await tv.locator("#qr").evaluate(async (img) => {
    await img.decode();
    const c = document.createElement("canvas");
    c.width = c.height = 256;
    const g = c.getContext("2d");
    g.drawImage(img, 0, 0, 256, 256);
    return Array.from(g.getImageData(0, 0, 256, 256).data);
  });
  const decoded = jsQR(Uint8ClampedArray.from(pixels), 256, 256);
  assert.ok(decoded && decoded.data === base + "/#join=" + code, "pairing QR mismatch");
  report.qr = "decoded, expected origin and code";
  const pc = await page(1440, 900),
    phone = await page(390, 844),
    mini = await page(320, 640);
  await pc.goto(base + "/");
  await snap(pc, "desktop-pair");
  await pc.fill("#code", code);
  await pc.click("#join");
  for (const p of [phone, mini]) await p.goto(decoded.data);
  for (const p of [pc, phone, mini]) {
    await p.waitForSelector("[data-add=aurora]");
    assert.equal(await p.locator("#mode").textContent(), "静音演示");
    assert.equal(await p.locator("[data-add=postcard]").isDisabled(), true);
  }
  await phone.fill("#query", "jgfys");
  await phone.waitForFunction(
    () => document.querySelectorAll("[data-add]").length === 1,
  );
  await phone.click("[data-add=aurora]");
  await tv.waitForFunction(
    () => document.getElementById("title").textContent === "极光放映室",
  );
  await pc.click("[data-add=ferry]");
  await pc.click("[data-add=orbit]");
  await phone.waitForFunction(
    () => document.querySelector("#count").textContent === "2",
  );
  await phone.click("#clear");
  await phone.waitForFunction(
    () => document.querySelectorAll("[data-add]").length === 8,
  );
  await snap(phone, "phone-search");
  await snap(mini, "mini-search");
  await phone.click("[data-tab=queue]");
  await phone.click("[data-action=top]");
  await pc.click("[data-tab=queue]");
  await pc.waitForFunction(
    () => document.querySelector("#queued .title").textContent === "月球慢车",
  );
  await phone.click("[data-tab=remote]");
  await phone.click("#pause");
  await tv.waitForFunction(() =>
    document.querySelector("#status").textContent.includes("暂停"),
  );
  await pc.click("#vocal");
  await tv.waitForFunction(
    () => document.getElementById("variant").textContent === "原唱",
  );
  await pc.click("#pause");
  await phone.waitForSelector("#pause[data-action=pause]");
  await pc.click("[data-tab=search]");
  await pc.reload();
  await pc.waitForSelector("[data-add=aurora]");
  await snap(pc, "desktop");
  await snap(phone, "phone-remote");
  await tv.waitForFunction(
    () => document.getElementById("line").textContent.length > 0,
  );
  await snap(tv, "web-stage");
  await pc.click("#next");
  await tv.waitForFunction(
    () => document.querySelector("#title").textContent === "月球慢车",
  );
  await phone.waitForFunction(
    () => document.querySelector("#currentTitle").textContent === "月球慢车",
  );
  await phone.click("#disconnect");
  await phone.click("#leave");
  await phone.waitForSelector("#code");
  const apk = await pc.request.get(base + "/download/StarMic-TV.apk");
  if (apk.ok())
    report.apkHash = createHash("sha256")
      .update(await apk.body())
      .digest("hex");
  assert.deepEqual(errors, []);
  report.ui =
    "pair, search, queue, priority, pause, vocal, resume, next, reconnect, disconnect: OK";
  console.log(report);
} finally {
  await browser.close();
}

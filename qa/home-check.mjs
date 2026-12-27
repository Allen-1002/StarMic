// End to end on a dedicated, idle, pre-authorization installation. Does not
// invoke any account setup, logout, search, or playback command.
import { chromium } from "playwright";
import jsQR from "jsqr";
import { strict as assert } from "node:assert";
import { createHash } from "node:crypto";
import { readFile } from "node:fs/promises";
const base = process.env.STARMIC_TEST_ORIGIN;
assert.ok(base && new URL(base).origin === base, "Set STARMIC_TEST_ORIGIN to an isolated test server");
const wait = (n) => new Promise((resolve) => setTimeout(resolve, n));
async function api(path, body, token) {
  const res = await fetch(base + "/api/" + path, {
    method: body ? "POST" : "GET",
    redirect: "error",
    signal: AbortSignal.timeout(7000),
    headers: {
      "Content-Type": "application/json",
      ...(token ? { Authorization: "Bearer " + token } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  assert.equal(res.status, 200, path);
  return res.json();
}
const h = await api("health");
assert.ok(h.lanJoin && !h.requiresEnrollment && !h.demo);
assert.equal(
  (await api("rooms")).rooms.length,
  0,
  "Use only an idle NAS before connecting a real TV",
);
const tv = await api("tv", { demo: false }),
  ctl = new AbortController();
assert.equal(tv.state.mode, "library");
const rx = await fetch(base + "/api/tv/audio", {
  headers: { Authorization: "Bearer " + tv.token },
  signal: ctl.signal,
});
assert.equal(rx.status, 200);
const rd = rx.body.getReader();
assert.equal(
  Buffer.from((await rd.read()).value)
    .subarray(0, 4)
    .toString(),
  "SM01",
);
const b = await chromium.launch({
  channel: "chrome",
  headless: true,
  chromiumSandbox: true,
});
try {
  const room = (await api("rooms")).rooms;
  assert.equal(room.length, 1);
  const desktop = await b.newPage({ viewport: { width: 1360, height: 840 } });
  const phoneSession = await b.newContext({
    viewport: { width: 390, height: 844 },
  });
  const phone = await phoneSession.newPage();
  for (const page of [desktop, phone]) page.setDefaultTimeout(9000);
  await desktop.goto(base + "/");
  await desktop.waitForSelector("#invite");
  assert.equal(
    await desktop.locator("#roomName").textContent(),
    tv.state.roomName,
  );
  await desktop.click("#invite");
  await desktop.waitForSelector("#inviteQR");
  const pixels = await desktop.locator("#inviteQR").evaluate(async (img) => {
    await img.decode();
    const c = document.createElement("canvas");
    c.width = c.height = 320;
    const g = c.getContext("2d");
    g.drawImage(img, 0, 0, 320, 320);
    return Array.from(g.getImageData(0, 0, 320, 320).data);
  });
  const qr = jsQR(Uint8ClampedArray.from(pixels), 320, 320);
  assert.ok(qr && qr.data === tv.joinUrl);
  await phone.goto(qr.data);
  await phone.waitForSelector("#invite");
  assert.ok(!phone.url().includes("#"));
  assert.equal(
    await phone.locator("#roomName").textContent(),
    tv.state.roomName,
  );
  await phone.reload();
  await phone.waitForSelector("#invite");
  await phone.click("#invite");
  await phone.waitForSelector("#inviteQR");
  assert.ok(
    await phone.locator("#inviteQR").evaluate((i) => i.naturalWidth > 0),
  );
  const next = await phone.context().newPage();
  await next.goto(base + "/");
  await next.waitForSelector("#invite", { timeout: 6500 });
  const apk = await fetch(base + "/download/StarMic-TV.apk");
  const hash = (bytes) => createHash("sha256").update(bytes).digest("hex");
  assert.equal(
    hash(new Uint8Array(await apk.arrayBuffer())),
    hash(await readFile("android/build/StarMic-TV.apk")),
  );
  console.log(
    "NAS: no PIN, desktop auto-join, QR decode to same room, phone reload, invite, new tab, signed APK all OK",
  );
} finally {
  ctl.abort();
  await b.close();
}
for (let n = 0; n < 25; n++) {
  if (!(await api("rooms")).rooms.some((r) => r.name === tv.state.roomName)) {
    console.log("test TV gone");
    process.exit(0);
  }
  await wait(250);
}
throw Error("test TV not released");

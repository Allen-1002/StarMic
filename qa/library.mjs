// Exercise an isolated StarMic test server that points to an offline synthetic
// Music Assistant collection. Never invoke this test against a user's library.
import { strict as assert } from "node:assert";
import { readFile } from "node:fs/promises";
import { randomUUID } from "node:crypto";
import { chromium } from "playwright";
const port = Number(process.env.STARMIC_TEST_PORT || 19331);
assert.ok(Number.isSafeInteger(port) && port > 1023 && port < 65536);
const base = "http://127.0.0.1:" + port;
const pin = (await readFile(process.env.STARMIC_TV_PIN_FILE, "utf8")).trim();
const api = async (name, token, data) => {
  const r = await fetch(base + "/api/" + name, {
    redirect: "error",
    method: data ? "POST" : "GET",
    headers: {
      "Content-Type": "application/json",
      ...(token ? { Authorization: "Bearer " + token } : {}),
    },
    body: data ? JSON.stringify(data) : undefined,
    signal: AbortSignal.timeout(13000),
  });
  assert.equal(r.status, 200, name);
  return r.json();
};
const tv = await api("tv", null, { pin, demo: false });
assert.equal(tv.state.mode, "library");
assert.equal(tv.state.providerLabel, "音乐资料库");
const controller = new AbortController();
const rx = await fetch(base + "/api/tv/audio", {
  headers: { Authorization: "Bearer " + tv.token },
  signal: controller.signal,
  redirect: "error",
});
assert.equal(rx.status, 200);
let audibleFrames = 0,
  configurationCount = 0,
  rate = 0,
  stops = 0;
async function receive() {
  let b = Buffer.alloc(0),
    magic = false;
  for await (const block of rx.body) {
    b = Buffer.concat([b, block]);
    if (!magic && b.length >= 4) {
      assert.equal(b.toString("ascii", 0, 4), "SM01");
      magic = true;
      b = b.subarray(4);
    }
    while (magic && b.length >= 5) {
      const kind = b[0],
        n = b.readUInt32BE(1);
      assert.ok(n <= 65536);
      if (b.length < 5 + n) break;
      if (kind === 1) {
        rate = b.readUInt32BE(5);
        assert.ok([44100, 48000].includes(rate));
        configurationCount++;
      }
      if (kind === 2) {
        assert.ok(rate > 0 && n % 4 === 0);
        if (b.subarray(5, 5 + n).some((v) => v !== 0)) audibleFrames += n / 4;
      }
      if (kind === 3 || kind === 4) {
        stops++;
        if (kind === 4) rate = 0;
      }
      b = b.subarray(n + 5);
    }
  }
}
const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
async function until(test, label, ms = 12000) {
  const end = Date.now() + ms;
  do {
    if (await test()) return;
    await wait(80);
  } while (Date.now() < end);
  throw Error(label + " timed out");
}
let streamError;
const received = receive().catch((e) => {
  if (!controller.signal.aborted) streamError = e;
});
const b = await chromium.launch({
  headless: true,
  channel: "chrome",
  chromiumSandbox: true,
});
try {
  await until(
    async () => (await api("state", tv.token)).outputReady,
    "library player",
  );
  const phones = [];
  for (const [width, height] of [
    [390, 844],
    [1440, 900],
  ]) {
    const page = await b.newPage({ viewport: { width, height } });
    page.setDefaultTimeout(6500);
    await page.goto(base + "/#join=" + tv.code);
    await page.waitForSelector("#query");
    phones.push(page);
  }
  const [mobile, pc] = phones;
  await mobile.fill("#query", "Calibration");
  await mobile.press("#query", "Enter");
  await mobile.waitForFunction(
    () => document.querySelectorAll("[data-add]:enabled").length === 3,
  );
  const buttons = mobile.locator("[data-add]");
  for (const idx of [0, 1, 2]) {
    await buttons.nth(idx).click();
    await until(
      async () =>
        (await api("state", tv.token)).queue.length === idx &&
        !!(await api("state", tv.token)).current,
      "enqueued",
    );
  }
  await until(() => audibleFrames > 48000, "audio frames");
  const state = await api("state", tv.token);
  assert.equal(state.lyrics.length, 3);
  await mobile.click("[data-tab=remote]");
  await mobile.click("#pause");
  await pc.waitForSelector("#pause[data-action=resume]");
  await until(() => stops > 0, "audio flush");
  const mark = audibleFrames;
  await wait(500);
  assert.equal(audibleFrames, mark);
  await pc.click("#pause");
  await until(() => audibleFrames > mark + 48000, "resume");
  await pc.click("#next");
  await until(
    async () =>
      (await api("state", tv.token)).current?.entryId ===
      state.queue[0].entryId,
    "next",
  );
  await until(() => configurationCount >= 3, "stream transition");
  assert.equal(streamError, undefined);
  const tail = await api("state", tv.token);
  assert.equal(tail.queue.length, 1);
  const q = await api("join", null, { code: tv.code });
  const send = (entryId) =>
    api("control", q.token, {
      action: "next",
      requestId: randomUUID(),
      entryId,
    });
  await send(tail.current.entryId);
  await until(
    async () =>
      (await api("state", tv.token)).current?.entryId === tail.queue[0].entryId,
    "last",
  );
  await send(tail.queue[0].entryId);
  await until(async () => !(await api("state", tv.token)).current, "empty");
  console.log({ audibleFrames, configurationCount, stops, result: "OK" });
} finally {
  controller.abort();
  await received;
  await b.close();
}

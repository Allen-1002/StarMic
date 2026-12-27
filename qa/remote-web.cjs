// Offline controller regression. All network and WebSocket calls use test fixtures.
const { chromium } = require("playwright");
const assert = require("node:assert/strict");
const path = require("node:path");
const fs = require("node:fs/promises");
const root = path.resolve(__dirname, "../web");
const origin = "http://127.0.0.1:54731";
const screens = process.env.STARMIC_SCREENSHOTS;
const track = {
  id: "aurora",
  entryId: "one",
  title: "极光放映室（现场版）",
  artist: "林原野",
  durationMs: 240000,
  backing: false,
  playable: true,
};
const next = {
  ...track,
  id: "valley",
  entryId: "two",
  title: "山间信号",
  artist: "南岸来信",
};
const snap = async (p, name) => {
  assert.ok(
    await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
    name + " overflow",
  );
  if (screens) await p.screenshot({ path: path.join(screens, name + ".png") });
};
const previewLines = [
  { atMs: 61000, text: "把灯光调暗一点" },
  { atMs: 66850, text: "让屋顶变成夜空" },
  { atMs: 73500, text: "一颗星照亮另一颗" },
];
const retimed = (offset) =>
  previewLines.map((line) => ({ ...line, atMs: line.atMs - offset }));
async function fixture(browser, width, height, empty = false) {
  const ctx = await browser.newContext({ viewport: { width, height } });
  const page = await ctx.newPage();
  page.setDefaultTimeout(4000);
  const failures = [],
    commands = [],
    searches = [];
  let ws,
    delay = 0,
    rejectOffset = false;
  const state = {
    mode: "library",
    providerLabel: "音乐资料库",
    version: 1,
    roomName: "客厅",
    outputReady: true,
    connected: true,
    sourceStatus: "就绪",
    positionMs: 66500,
    current: empty ? null : track,
    instance: "initial",
    queue: empty ? [] : [next],
    paused: true,
    vocal: true,
    canReduce: true,
    canSeek: true,
    hasPrevious: false,
    volume: 68,
    lyrics: [],
  };
  function update(patch) {
    Object.assign(state, patch);
    state.version++;
    ws.send(JSON.stringify(state));
  }
  page.on("pageerror", (e) => failures.push(e.message));
  await ctx.routeWebSocket(/.*/, (socket) => {
    ws = socket;
    ws.onMessage((message) => {
      if (JSON.parse(message).token !== "fixture")
        failures.push("missing room token");
      ws.send(JSON.stringify(state));
    });
  });
  await ctx.route("**/*", async (route) => {
    const request = route.request(),
      url = new URL(request.url()),
      api = url.pathname;
    if (url.origin !== origin) {
      failures.push("external request");
      return route.abort();
    }
    if (!api.startsWith("/api/"))
      return route.fulfill({
        path: path.join(root, api === "/" ? "index.html" : api.slice(1)),
      });
    if (api === "/api/health")
      return route.fulfill({ json: { demo: false, apk: false } });
    if (api === "/api/join")
      return route.fulfill({ json: { state, token: "fixture" } });
    if (request.headers().authorization !== "Bearer fixture")
      failures.push("missing HTTP token");
    if (api === "/api/state") return route.fulfill({ json: state });
    if (api === "/api/search") {
      searches.push(url.searchParams.get("q"));
      return route.fulfill({
        json: {
          songs: [
            track,
            next,
            { ...next, id: "other", title: "极光放映室（伴奏）" },
          ],
          hasMore: false,
        },
      });
    }
    if (api !== "/api/control") {
      failures.push("unexpected " + api);
      return route.abort();
    }
    const body = request.postDataJSON();
    commands.push(body);
    if (body.entryId !== (state.current?.entryId || ""))
      failures.push("stale track ID");
    const { action } = body;
    if (action === "lyricOffset") {
      const value = body.lyricOffsetMs;
      if (
        !Number.isInteger(value) ||
        value % 100 !== 0 ||
        Math.abs(value) > 3000
      )
        failures.push("bad offset");
      if (rejectOffset)
        return route.fulfill({ status: 409, json: { error: "模拟调整失败" } });
      state.lyricOffsetMs = value;
      state.lyrics = retimed(value);
    } else if (action === "volume") state.volume = body.volume;
    else if (action === "vocal") state.vocal = body.vocal;
    else if (action === "restart" || action === "seek") {
      state.positionMs = body.positionMs || 0;
      state.paused = false;
    } else if (action === "pause" || action === "resume")
      state.paused = action === "pause";
    else if (action === "previous" || action === "next") {
      state.current = action === "previous" ? track : next;
      state.instance = state.current.id;
      state.positionMs = 0;
      state.hasPrevious = action === "next";
    } else failures.push("unexpected action");
    state.version++;
    const snapshot = JSON.stringify(state);
    if (delay) await page.waitForTimeout(delay);
    return route.fulfill({ contentType: "application/json", body: snapshot });
  });
  await page.goto(origin + "/#join=111111");
  await page.waitForSelector("#online.ok");
  if (width <= 760) await page.click("[data-tab=remote]");
  return {
    page,
    commands,
    searches,
    update,
    state,
    setDelay: (ms) => (delay = ms),
    rejectOffset: (v) => (rejectOffset = v),
    done: async () => {
      await ctx.close();
      assert.deepEqual(failures, []);
      assert.equal(
        commands.length,
        new Set(commands.map((o) => o.requestId)).size,
      );
      for (const op of commands) assert.match(op.requestId, /^[a-f0-9]{32}$/);
    },
  };
}
async function button(p, sel, disabled) {
  await p.waitForFunction(
    ([s, d]) => document.querySelector(s)?.disabled === d,
    [sel, disabled],
  );
}
async function text(p, sel, value) {
  await p.waitForFunction(
    ([s, v]) => document.querySelector(s)?.textContent === v,
    [sel, value],
  );
}
async function drag(p, sel, portion) {
  const slider = p.locator(sel);
  await slider.scrollIntoViewIfNeeded();
  const b = await slider.boundingBox();
  await p.mouse.move(b.x + 10, b.y + b.height / 2);
  await p.mouse.down();
  await p.mouse.move(b.x + b.width * portion, b.y + b.height / 2, { steps: 8 });
}
async function layouts(browser) {
  for (const [w, h] of [
    [1440, 900],
    [1024, 768],
    [768, 1024],
    [390, 844],
    [320, 640],
    [667, 375],
    [844, 390],
  ]) {
    const { page: p, done, update } = await fixture(browser, w, h);
    assert.equal(await p.isVisible("#lyricSync"), false);
    await snap(p, "remote-" + w);
    update({ lyrics: retimed(200), lyricOffsetMs: 200 });
    await p.waitForSelector("#lyricSync:enabled");
    await snap(p, "lyrics-" + w);
    await p.click("#lyricSync");
    await text(p, "#lyricValue", "提前 0.2 秒");
    await text(p, "#lyricPreview", previewLines[0].text);
    await snap(p, "lyric-dialog-" + w);
    assert.ok(
      await p.evaluate(() => {
        const dialog = document.getElementById("lyricDialog");
        return (
          dialog.scrollWidth <= dialog.clientWidth + 1 &&
          dialog.getBoundingClientRect().bottom <= innerHeight + 1
        );
      }),
      w + ": dialog overflow",
    );
    await p.click("#lyricClose");
    for (const id of [
      "volume",
      "seek",
      "findBacking",
      "next",
      "previous",
      "pause",
      "restart",
      "mute",
      "vocal",
    ]) {
      const box = await p.locator("#" + id).boundingBox();
      assert.ok(
        box && box.x >= 0 && box.x + box.width <= w + 1,
        w + ": " + id + " not visible",
      );
      if (w <= 760)
        assert.ok(
          box.y + box.height <= (await p.locator("nav").boundingBox()).y + 1,
          w + ": " + id + " overlaps nav",
        );
    }
    const time = await p.locator("#time").boundingBox(),
      dur = await p.locator("#duration").boundingBox();
    assert.ok(
      time.x + time.width + 60 < dur.x,
      "seek timestamps must remain visually separate",
    );
    assert.ok(
      (await p.locator("#songTools").boundingBox()).y + 44 <= h + 1,
      "remote tools fit",
    );
    await button(p, "#previous", true);
    await text(p, "#track", "原唱");
    await text(p, "#time", "1:06");
    await p.click("#findBacking");
    await p.waitForSelector("[data-add=other]:enabled");
    assert.equal(await p.inputValue("#query"), "极光放映室 伴奏");
    assert.ok(await p.locator("[data-add=aurora]").isDisabled());
    assert.ok(await p.locator("[data-add=valley]").isDisabled());
    await p.click("[data-tab=queue]");
    await p.waitForSelector("[data-action=remove]:enabled");
    await done();
  }
}
async function controls(browser) {
  const {
    page: p,
    commands,
    searches,
    update,
    state,
    setDelay,
    done,
  } = await fixture(browser, 390, 844);
  await p.click("#vocal");
  await text(p, "#track", "消人声");
  assert.equal(commands.at(-1).vocal, false);
  await p.click("#vocal");
  await text(p, "#track", "原唱");
  assert.equal(commands.at(-1).vocal, true);
  await p.click("#next");
  await text(p, "#currentTitle", next.title);
  await button(p, "#previous", false);
  await p.click("#previous");
  await text(p, "#currentTitle", track.title);
  await p.click("#restart");
  await p.waitForSelector("#pause[data-action=pause]");
  await p.click("#pause");
  await p.waitForSelector("#pause[data-action=resume]");
  await drag(p, "#seek", 0.72);
  const preview = await p.textContent("#time");
  assert.match(preview, /^2:5\d$/);
  update({ positionMs: 1122 });
  await p.waitForTimeout(270);
  assert.equal(await p.textContent("#time"), preview);
  assert.ok(!commands.some((c) => c.action === "seek"));
  await p.mouse.up();
  await p.waitForSelector("#pause[data-action=pause]");
  const seeks = commands.filter((c) => c.action === "seek");
  assert.equal(seeks.length, 1);
  assert.ok(seeks[0].positionMs > 170000 && seeks[0].positionMs < 180000);
  await drag(p, "#seek", 0.9);
  update({
    current: next,
    instance: "replacement",
    positionMs: 15000,
    paused: true,
  });
  await text(p, "#currentTitle", next.title);
  await p.mouse.up();
  await p.waitForTimeout(150);
  assert.equal(commands.filter((c) => c.action === "seek").length, 1);
  await text(p, "#time", "0:15");
  setDelay(220);
  await p.locator("#volume").evaluate((el) => {
    for (let i = 5; i <= 62; i++) {
      el.value = i;
      el.dispatchEvent(new Event("input", { bubbles: true }));
    }
    el.dispatchEvent(new Event("change", { bubbles: true }));
  });
  await p.waitForTimeout(55);
  await p.locator("#volume").evaluate((el) => {
    for (let i = 40; i >= 33; i--) {
      el.value = i;
      el.dispatchEvent(new Event("input", { bubbles: true }));
    }
    el.dispatchEvent(new Event("change", { bubbles: true }));
  });
  await p.waitForTimeout(510);
  assert.deepEqual(
    commands.filter((c) => c.action === "volume").map((c) => c.volume),
    [62, 33],
  );
  setDelay(0);
  await text(p, "#volumeText", "33%");
  await p.click("#mute");
  await p.waitForFunction(
    () =>
      document.querySelector("#mute").getAttribute("aria-pressed") === "true",
  );
  await p.click("#mute");
  await text(p, "#volumeText", "33%");
  await p.waitForTimeout(80);
  assert.deepEqual(
    commands.slice(-2).map((c) => c.volume),
    [0, 33],
  );
  await p.reload();
  await p.waitForSelector("#online.ok");
  await p.waitForSelector("#mute");
  await text(p, "#volumeText", "33%");
  update({ outputReady: false, sourceStatus: "音源未连接" });
  await button(p, "#mute", true);
  await button(p, "#seek", true);
  await button(p, "#next", true);
  update({
    canSeek: false,
    canReduce: false,
    outputReady: true,
    current: { ...next, durationMs: 0 },
    sourceStatus: "就绪",
  });
  await button(p, "#mute", false);
  assert.equal(await p.locator("#vocal").isVisible(), false);
  assert.equal(await p.locator("#seek").isVisible(), false);
  await button(p, "#restart", false);
  await button(p, "#previous", true);
  update({
    mode: "demo",
    canSeek: true,
    vocal: false,
    current: { ...track, backing: true },
  });
  await text(p, "#mode", "静音演示");
  await text(p, "#track", "伴奏");
  assert.equal(await p.locator("#volume").isVisible(), false);
  assert.equal(await p.locator("#findBacking").isVisible(), false);
  await p.click("#vocal");
  await text(p, "#track", "原唱");
  assert.equal(state.vocal, true);
  await done();
}
async function idle(browser) {
  const {
    page: p,
    update,
    commands,
    done,
  } = await fixture(browser, 320, 640, true);
  await button(p, "#volume", false);
  await button(p, "#pause", true);
  await button(p, "#previous", true);
  assert.equal(await p.locator("#seek").isVisible(), false);
  assert.equal(await p.locator("#findBacking").isVisible(), false);
  await p.click("#mute");
  await p.waitForTimeout(90);
  assert.equal(commands.at(-1).volume, 0);
  assert.equal(commands.at(-1).entryId, "");
  update({ volume: undefined });
  await text(p, "#volumeText", "100%");
  await snap(p, "remote-idle");
  update({ mode: "catalog", current: null, volume: undefined });
  await text(p, "#mode", "QQ 音乐 · 仅搜索");
  assert.equal(await p.locator("#mute").isVisible(), false);
  await done();
}
async function lyricTiming(browser) {
  const {
    page: p,
    commands,
    state,
    update,
    setDelay,
    rejectOffset,
    done,
  } = await fixture(browser, 390, 844);
  update({ lyrics: retimed(0) });
  await p.click("#lyricSync");
  await text(p, "#lyricValue", "0.0 秒");
  await button(p, "#lyricReset", true);
  const taps = (id, n) =>
    p.evaluate(
      ([id, n]) => {
        for (let i = 0; i < n; i++) document.getElementById(id).click();
      },
      [id, n],
    );
  setDelay(120);
  await taps("lyricEarlier", 2);
  await text(p, "#lyricValue", "提前 0.2 秒");
  await p.waitForTimeout(350);
  assert.deepEqual(
    commands.map((c) => c.lyricOffsetMs),
    [100, 200],
  );
  await text(p, "#line", previewLines[0].text); // applying the adjustment twice would select the next line
  await text(p, "#lyricPreview", previewLines[0].text);
  await taps("lyricEarlier", 3);
  await text(p, "#lyricValue", "提前 0.5 秒");
  await text(p, "#lyricPreview", previewLines[1].text);
  await taps("lyricLater", 8);
  await text(p, "#lyricValue", "延后 0.3 秒");
  await p.waitForTimeout(350);
  assert.equal(state.lyricOffsetMs, -300);
  await text(p, "#lyricPreview", previewLines[0].text);
  await p.click("#lyricReset");
  await text(p, "#lyricValue", "0.0 秒");
  await p.waitForTimeout(180);
  assert.equal(state.lyricOffsetMs, 0);
  setDelay(0);
  update({ lyricOffsetMs: 2900, lyrics: retimed(2900) });
  await text(p, "#lyricValue", "提前 2.9 秒");
  await taps("lyricEarlier", 4);
  await button(p, "#lyricEarlier", true);
  await text(p, "#lyricValue", "提前 3.0 秒");
  await p.waitForTimeout(100);
  update({ lyricOffsetMs: -2900, lyrics: retimed(-2900) });
  await text(p, "#lyricValue", "延后 2.9 秒");
  await taps("lyricLater", 5);
  await button(p, "#lyricLater", true);
  await text(p, "#lyricValue", "延后 3.0 秒");
  await p.waitForTimeout(100);
  assert.equal(state.lyricOffsetMs, -3000);
  rejectOffset(true);
  await p.click("#lyricReset");
  await p.waitForSelector("#lyricError");
  await text(p, "#lyricValue", "延后 3.0 秒");
  rejectOffset(false);
  setDelay(230);
  const before = commands.length;
  await taps("lyricEarlier", 8);
  await p.waitForTimeout(50);
  update({
    instance: "different",
    current: next,
    lyrics: retimed(400),
    lyricOffsetMs: 400,
  });
  await p.waitForSelector("#lyricDialog", { state: "hidden" });
  await p.waitForTimeout(280);
  assert.equal(
    commands.length,
    before + 1,
    "no follow-up taps on a different track",
  );
  assert.equal(commands.at(-1).entryId, track.entryId);
  await p.click("#lyricSync");
  await text(p, "#lyricValue", "提前 0.4 秒");
  update({ lyrics: [] });
  await p.waitForSelector("#lyricDialog", { state: "hidden" });
  assert.equal(await p.isVisible("#lyricSync"), false);
  update({ mode: "demo", lyrics: retimed(0) });
  await text(p, "#mode", "静音演示");
  assert.equal(await p.isVisible("#lyricSync"), false);
  await done();
}
(async () => {
  if (screens) await fs.mkdir(screens, { recursive: true });
  const browser = await chromium.launch({
    channel: "chrome",
    chromiumSandbox: true,
    headless: true,
  });
  try {
    await layouts(browser);
    console.log("7 responsive layouts and accompaniment search passed");
    await lyricTiming(browser);
    console.log(
      "Lyric timing, rapid taps, bounds, failure recovery, server timing and stale-entry isolation passed",
    );
    await controls(browser);
    console.log(
      "Playback, seek/volume coalescing, stale-entry isolation and restore passed",
    );
    await idle(browser);
    console.log("Idle volume, disabled and unknown capability handling passed");
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});

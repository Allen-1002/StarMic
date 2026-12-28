// Simulated movie capability only: no real sources or streams.
const assert = require("node:assert/strict");
const { chromium } = require("playwright");
const path = require("node:path");
const fs = require("node:fs/promises");
const root = path.resolve(__dirname, "../web"),
  base = "http://127.0.0.1:54781";
const folder = path.resolve(__dirname, "../out/mv-web");
const item = (id, title, mvAvailable) => ({
  id,
  title,
  artist: "山海乐队",
  durationMs: 193000,
  playable: true,
  mvAvailable,
});
const clips = [
  item("one", "蓝色星球", true),
  {
    ...item("two", "山间日落（官方 MV）", false),
    playable: false,
    mvReason: "暂无片源",
  },
  item("three", "午后电台", true),
  {
    ...item("disabled", "微光", false),
    playable: false,
    mvReason: "在线 MV 已关闭",
  },
  {
    ...item("upgrade", "风的脚印", false),
    playable: false,
    mvReason: "请升级电视版",
  },
];
const text = (page, id, v) =>
  page.waitForFunction(
    ([id, v]) => document.getElementById(id).textContent === v,
    [id, v],
  );
async function snap(p, name) {
  assert(
    await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
    name + " overflow",
  );
  await p.screenshot({ path: path.join(folder, name + ".png") });
}
async function flow(browser, width, height) {
  const context = await browser.newContext({ viewport: { width, height } });
  const p = await context.newPage(),
    errors = [],
    commands = [],
    queries = [],
    checks = [];
  let delay = 0,
    failOffset = false,
    checkFails = true;
  p.setDefaultTimeout(5000);
  p.on("pageerror", (e) => errors.push(e.message));
  const state = {
    mode: "library",
    version: 1,
    providerLabel: "QQ 音乐",
    roomName: "客厅",
    outputReady: true,
    connected: true,
    sourceStatus: "就绪",
    paused: true,
    positionMs: 51200,
    current: null,
    queue: [],
    volume: 68,
    canSeek: true,
    canReduce: true,
    vocal: true,
    lyrics: [],
    mv: "",
  };
  let ws;
  await context.routeWebSocket(/.*/, (socket) => {
    ws = socket;
    ws.onMessage(() => socket.send(JSON.stringify(state)));
  });
  const update = (patch) => {
    Object.assign(state, patch);
    state.version++;
    ws.send(JSON.stringify(state));
  };
  await context.route("**/*", async (route) => {
    const req = route.request(),
      url = new URL(req.url()),
      u = url.pathname;
    if (url.origin !== base) {
      errors.push("external request");
      return route.abort();
    }
    if (!u.startsWith("/api/"))
      return route.fulfill({
        path: path.join(root, u === "/" ? "index.html" : u.slice(1)),
      });
    const json = (data) => route.fulfill({ json: data });
    if (u === "/api/health") return json({ demo: false, apk: false });
    if (u === "/api/join") return json({ token: "mock", state });
    if (req.headers().authorization !== "Bearer mock")
      errors.push("invalid authorization");
    if (u === "/api/state") return json(state);
    if (u === "/api/mv/check") {
      const body = req.postDataJSON();
      checks.push(body);
      if (
        req.method() !== "POST" ||
        !body.requestId ||
        Object.keys(body).sort().join() !== "id,requestId"
      )
        errors.push("bad probe");
      if (body.id === "seven")
        return json({ available: false, reason: "请升级电视版" });
      if (body.id === "error" && checkFails)
        return route.fulfill({ status: 503, json: { error: "片源检查失败" } });
      await p.waitForTimeout(60);
      if (body.id === state.current?.id) {
        state.current.mvAvailable = true;
        state.version++;
      }
      return json({ available: true });
    }
    if (u === "/api/playlists") {
      if (!url.searchParams.has("id"))
        return json({
          playlists: [{ id: "grp", title: "我喜欢" }],
          hasMore: false,
        });
      return json({
        songs: [{ ...item("eight", "缓慢的晨光", false), mvProbe: true }],
        hasMore: false,
      });
    }
    if (u === "/api/search") {
      const params = Object.fromEntries(url.searchParams);
      queries.push(params);
      if (params.kind === "mv")
        return json({
          songs: params.page === "0" ? clips.slice(0, 2) : clips.slice(2),
          hasMore: params.page === "0",
        });
      if (params.kind) errors.push("unexpected kind");
      return json({
        songs: [
          clips[0],
          item("four", "野火边界", true),
          item("five", "星光里的问候", false),
          { ...item("six", "晚风来信", false), mvProbe: true },
          { ...item("seven", "沿途", false), mvProbe: true },
          { ...item("error", "落日", false), mvProbe: true },
        ],
        hasMore: false,
      });
    }
    if (u === "/api/queue" || u === "/api/control") {
      const op = req.postDataJSON();
      commands.push(op);
      if (!op.requestId) errors.push("missing id");
      if (op.id) {
        if (op.id === "two") errors.push("unplayable");
        const song = {
          ...item(op.id, "蓝色星球", true),
          entryId: "entry-" + op.id,
        };
        if (!state.current) {
          state.current = song;
          state.mv = op.mv ? "selected" : "";
          state.mvOnline = !!op.mv;
          state.lyrics = [
            { atMs: 0, text: "同步预览" },
            { atMs: 90000, text: "下一行显示" },
          ];
        } else state.queue.push(song);
        if (op.id === "four") state.mvStatus = "片源已变更，保留音频";
      } else if (op.action === "mv" && op.entryId === state.current.entryId) {
        state.mv = state.mv ? "" : "selected";
        state.mvStatus = "";
      } else if (op.action === "mvOffset") {
        if (op.entryId !== state.current.entryId || !state.mv)
          errors.push("stale timing target");
        const n = op.mvOffsetMs;
        if (
          !Number.isInteger(n) ||
          (n !== (state.mvBaseOffsetMs ?? 0) &&
            (Math.abs(n) > 30000 || n % 100))
        )
          errors.push("invalid offset");
        if (failOffset)
          return route.fulfill({ status: 409, json: { error: "调整失败" } });
        state.mvOffsetMs = n;
        state.version++;
        const snapshot = JSON.stringify(state);
        if (delay) await p.waitForTimeout(delay);
        return route.fulfill({
          contentType: "application/json",
          body: snapshot,
        });
      } else errors.push("unexpected control");
      state.version++;
      return json(state);
    }
    errors.push(u);
    return route.abort();
  });
  await p.goto(base + "/#join=123456");
  await p.waitForSelector("#mvSearch");
  await p.click("#mvSearch");
  await p.fill("#query", "山海乐队");
  await p.press("#query", "Enter");
  await p.waitForSelector("[data-add=one][data-mv=true]:enabled");
  assert.equal(await p.isDisabled("[data-add=two]"), true);
  assert.equal(await p.locator(".missing").textContent(), "仅有资料");
  // A metadata title isn't a recording. It should only initiate a separate search.
  await p.click("[data-song-match=two]");
  await p.waitForSelector("[data-mv-probe=six]");
  assert.equal(queries.at(-1).q, "山间日落");
  assert.equal(queries.at(-1).kind, undefined);
  assert.equal(commands.length, 0);
  assert.equal(checks.length, 0);
  await p.fill("#query", "山海乐队");
  await p.click("#mvSearch");
  await p.waitForSelector("[data-add=one][data-mv=true]:enabled");
  await p.click("#more");
  await p.waitForSelector("[data-add=three]");
  assert.equal(queries.at(-1).kind, "mv");
  assert.equal(queries.at(-1).page, "1");
  assert.equal(await p.isDisabled("[data-add=upgrade]"), true);
  assert.equal(await p.isDisabled("[data-add=disabled]"), true);
  assert.equal(
    await p.locator("[data-add=disabled]").textContent(),
    "在线 MV 已关闭",
  );
  assert.equal(
    await p.locator(".missing").last().textContent(),
    "请升级电视版",
  );
  await snap(p, "matches-" + width);
  await p.click("[data-add=one]");
  await text(p, "currentTitle", "蓝色星球");
  assert.equal(commands.at(-1).mv, true);
  if (width <= 760) await p.click("[data-tab=remote]");
  await p.waitForSelector("#toggleMV[aria-pressed=true]");
  await text(p, "mvLabel", "在线 MV"); // Legacy servers omit readiness.
  update({ mvReady: false });
  await text(p, "mvLabel", "连接中");
  update({ mvReady: true });
  await text(p, "mvLabel", "在线 MV");
  await p.waitForSelector("#mvSync:enabled");
  await p.waitForSelector("#lyricSync:enabled");
  await snap(p, "active-" + width);
  await p.click("#mvSync");
  await text(p, "mvValue", "0.0 秒");
  await p.click("#mvEarlierSecond");
  await text(p, "mvValue", "提前 1.0 秒");
  await p.click("#mvLater");
  await text(p, "mvValue", "提前 0.9 秒");
  await snap(p, "sync-" + width);
  assert(
    await p.evaluate(() => {
      const d = document.getElementById("mvDialog");
      return (
        d.scrollWidth <= d.clientWidth + 1 &&
        d.getBoundingClientRect().bottom <= innerHeight + 1
      );
    }),
  );
  if (width === 390) {
    const taps = (id, n) =>
      p.evaluate(
        ([id, n]) => {
          for (let i = 0; i < n; i++) document.getElementById(id).click();
        },
        [id, n],
      );
    await p.waitForTimeout(90);
    delay = 130;
    const before = commands.length;
    await taps("mvLaterSecond", 4);
    await text(p, "mvValue", "延后 3.1 秒");
    await p.waitForTimeout(360);
    assert.equal(state.mvOffsetMs, -3100);
    assert.equal(commands.length, before + 2);
    assert.equal(state.positionMs, 51200);
    assert.equal(state.lyricOffsetMs, undefined);
    delay = 0;
    update({ mvOffsetMs: 29900 });
    await text(p, "mvValue", "提前 29.9 秒");
    await p.click("#mvEarlierSecond");
    await p.waitForSelector("#mvEarlier:disabled");
    await text(p, "mvValue", "提前 30.0 秒");
    await p.waitForTimeout(100);
    update({ mvOffsetMs: -29900 });
    await text(p, "mvValue", "延后 29.9 秒");
    await p.click("#mvLaterSecond");
    await p.waitForSelector("#mvLater:disabled");
    await text(p, "mvValue", "延后 30.0 秒");
    await p.waitForTimeout(100);
    failOffset = true;
    await p.click("#mvReset");
    await p.waitForSelector("#mvError");
    await text(p, "mvValue", "延后 30.0 秒");
    failOffset = false;
    update({
      mv: "local1",
      mvOnline: false,
      mvOffsetMs: 200,
      mvBaseOffsetMs: 87,
    });
    await p.waitForSelector("#mvDialog", { state: "hidden" });
    await p.click("#mvSync");
    await p.click("#mvReset");
    await text(p, "mvValue", "提前 0.087 秒");
    await p.waitForTimeout(100);
    assert.equal(commands.at(-1).mvOffsetMs, 87);
    delay = 225;
    const mark = commands.length;
    await taps("mvEarlier", 5);
    await p.waitForTimeout(45);
    update({
      mv: "selected",
      mvOnline: true,
      mvOffsetMs: 0,
      mvBaseOffsetMs: 0,
    });
    await p.waitForSelector("#mvDialog", { state: "hidden" });
    await p.waitForTimeout(260);
    assert.equal(commands.length, mark + 1);
    assert.equal(state.mvOffsetMs, 0);
    delay = 0;
    await p.click("#mvSync");
  }
  if (await p.isEnabled("#mvReset")) await p.click("#mvReset");
  await p.click("#mvClose");
  await p.click("#toggleMV");
  await p.waitForSelector("#toggleMV[aria-pressed=false]");
  assert.equal(commands.at(-1).action, "mv");
  assert.equal(await p.isVisible("#mvSync"), false);
  await p.click("#toggleMV");
  await p.waitForSelector("#toggleMV[aria-pressed=true]");
  await p.click("#findBacking");
  await p.waitForSelector("[data-add=four][data-mv]");
  assert.equal(queries.at(-1).kind, undefined);
  assert.equal(queries.at(-1).q, "蓝色星球 伴奏");
  await p.fill("#query", "山海乐队");
  await p.press("#query", "Enter");
  await p.waitForTimeout(130);
  await snap(p, "songs-" + width);
  // An already-playing recording must use the current-entry toggle, never enqueue.
  const activeButton = "#results [data-mv-id=one]";
  await p.waitForSelector(activeButton + "[data-mode=toggle]:enabled");
  await p.click(activeButton);
  await p.waitForSelector(activeButton + "[data-label='开 MV']:enabled");
  assert.equal(commands.at(-1).action, "mv");
  assert.equal(commands.at(-1).entryId, "entry-one");
  await p.click(activeButton);
  await p.waitForSelector(activeButton + "[data-label='关 MV']:enabled");
  assert.equal(state.queue.length, 0);
  const commandCount = commands.length;
  await p.click("[data-mv-probe=seven]");
  await text(p, "toast", "请升级电视版");
  assert.equal(await p.locator("[data-add=seven][data-mv]").count(), 0);
  await p.click("[data-mv-probe=error]");
  await text(p, "toast", "片源检查失败");
  await p.click("[data-mv-probe=six]");
  await p.waitForSelector("[data-add=six][data-mv]:enabled");
  assert.equal(commandCount, commands.length);
  assert.equal(checks.length, 3);
  assert.equal(await p.locator("[data-mv-probe=error]").innerText(), "重试");
  checkFails = false;
  await p.click("[data-mv-probe=error]");
  await p.waitForSelector("[data-add=error][data-mv]:enabled");
  assert.equal(
    await p.locator("[data-add=error][data-mv]").innerText(),
    "点 MV",
  );
  assert.equal(commands.length, commandCount);
  await p.click("[data-add=six][data-mv]");
  await text(p, "count", "1");
  assert.equal(commands.at(-1).mv, true);
  assert.equal(await p.isVisible("[data-add=six][data-mv]"), false);
  assert(await p.isDisabled("[data-add=six]:not([data-mv])"));
  await p.click("#playlistTab");
  await p.click("[data-playlist=grp]");
  await p.click("[data-mv-probe=eight]");
  await p.waitForSelector(
    "#playlistSongs [data-add=eight][data-mv=true]:enabled",
  );
  assert.equal(commands.length, commandCount + 1);
  await p.click("[data-tab=search]");
  await p.click("[data-add=four][data-mv]");
  await text(p, "count", "2");
  await text(p, "mvProblemText", "蓝色星球 · 片源已变更，保留音频");
  assert.equal(commands.at(-1).mv, true);
  await p.click("[data-add=five]");
  await text(p, "count", "3");
  assert.equal(commands.at(-1).mv, undefined);
  // A later MV enqueue must not replay a previous track's error.
  await p.click("[data-add=error][data-mv]");
  await text(p, "count", "4");
  await text(p, "toast", "已点歌");
  update({ mvStatus: "画面授权暂不可用", mvReady: false });
  await p.waitForSelector("#mvProblem");
  await text(p, "mvProblemText", "蓝色星球 · 画面授权暂不可用");
  await text(p, "mvLabel", "关闭 MV");
  assert(await p.evaluate(() => {
    const rect = document.getElementById("mvProblem").getBoundingClientRect();
    return rect.bottom <= 0 || rect.top >= innerHeight || document.getElementById("toast").hidden;
  }), "duplicate picture error");
  await snap(p, "failure-" + width);
  await p.click("#mvReturn");
  await p.waitForSelector("#mvProblem", { state: "hidden" });
  assert.equal(state.mv, "");
  assert.equal(commands.at(-1).action, "mv");
  assert.equal(state.queue.length, 4);
  // A failed background check is recoverable without duplicating the song.
  update({
    current: { ...item("seven", "沿途", false), entryId: "entry-seven" },
    mv: "",
    mvStatus: "",
  });
  await p.waitForSelector("[data-mv-id=seven][data-mode=probe]:enabled");
  await p.click("[data-mv-id=seven]");
  await text(p, "toast", "请升级电视版");
  assert.equal(state.queue.length, 4);
  update({
    current: { ...item("six", "晚风来信", false), entryId: "entry-six" },
    queue: state.queue.filter((q) => q.id !== "six"),
  });
  await p.waitForSelector("[data-mv-id=six][data-mode=probe]:enabled");
  const before = commands.length;
  await p.click("[data-mv-id=six]");
  await p.waitForSelector("[data-mv-id=six][data-mode=toggle]:enabled");
  assert.equal(commands.length, before);
  await p.click("[data-mv-id=six]");
  await p.waitForSelector("[data-mv-id=six][data-label='关 MV']:enabled");
  assert.equal(commands.at(-1).entryId, "entry-six");
  assert.equal(state.queue.length, 3);
  update({
    current: item("six", "无片源", false),
    mv: "",
    mvStatus: "暂时无法播放画面",
  });
  await text(p, "mvProblemText", "无片源 · 暂时无法播放画面");
  await text(p, "currentTitle", "无片源");
  assert.equal(await p.locator("#toggleMV").isVisible(), false);
  update({ mode: "catalog", current: null, queue: [] });
  await text(p, "mode", "QQ 音乐 · 仅搜索");
  assert.equal(await p.isVisible("#mvSearch"), false);
  assert.deepEqual(errors, []);
  assert.equal(commands.length, new Set(commands.map((x) => x.requestId)).size);
  await context.close();
  console.log(
    width,
    "MV metadata fallback, candidate recheck, current/queued selection, TV errors and timing ok",
  );
}
(async () => {
  await fs.mkdir(folder, { recursive: true });
  const browser = await chromium.launch({
    channel: "chrome",
    headless: true,
    chromiumSandbox: true,
  });
  try {
    for (const [w, h] of [
      [1440, 900],
      [768, 1024],
      [390, 844],
      [320, 640],
      [667, 375],
      [844, 390],
    ])
      await flow(browser, w, h);
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});

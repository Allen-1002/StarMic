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
  { ...item("two", "山间日落", false), playable: false },
  item("three", "午后电台", true),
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
    queries = [];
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
        } else state.queue.push(song);
      } else if (op.action === "mv" && op.entryId === state.current.entryId) {
        state.mv = state.mv ? "" : "selected";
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
  assert.equal(await p.locator(".missing").textContent(), "暂无片源");
  await p.click("#more");
  await p.waitForSelector("[data-add=three]");
  assert.equal(queries.at(-1).kind, "mv");
  assert.equal(queries.at(-1).page, "1");
  await snap(p, "matches-" + width);
  await p.click("[data-add=one]");
  await text(p, "currentTitle", "蓝色星球");
  assert.equal(commands.at(-1).mv, true);
  if (width <= 760) await p.click("[data-tab=remote]");
  await p.waitForSelector("#toggleMV[aria-pressed=true]");
  await snap(p, "active-" + width);
  await p.click("#toggleMV");
  await p.waitForSelector("#toggleMV[aria-pressed=false]");
  assert.equal(commands.at(-1).action, "mv");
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
  await p.click("[data-add=four][data-mv]");
  await text(p, "count", "1");
  assert.equal(commands.at(-1).mv, true);
  await p.click("[data-add=five]");
  await text(p, "count", "2");
  assert.equal(commands.at(-1).mv, undefined);
  update({ current: item("six", "无片源", false), mv: "" });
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
    "MV filter, no source, paging, queue, toggle and restore ok",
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

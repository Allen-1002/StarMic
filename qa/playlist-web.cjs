// All traffic stays inside route mocks, including WebSockets.
const assert = require("node:assert/strict");
const { chromium } = require("playwright");
const path = require("node:path");
const fs = require("node:fs/promises");
const root = path.resolve(__dirname, "../web");
const origin = "http://127.0.0.1:54739";
const folder = path.resolve(__dirname, "../out/playlist-web");
const make = (n, title = "测试曲目 " + n) => ({
  id: "s" + n,
  entryId: "e" + n,
  title,
  artist: ["青空乐队", "林原野", "木星旅人", "白昼电台"][n % 4],
  durationMs: 136000 + 14000 * (n % 6),
  playable: true,
  backing: false,
});
const songs = [
  "山海返程",
  "极光放映室",
  "月球慢车",
  "风的明信片",
  "晚风渡口",
  "潮汐手记",
  "蓝色星期九",
  "落雨之前",
].map((v, i) => make(i, v));
const resources = [
  { id: "fav /+", title: "我喜欢" },
  { id: "two", title: "听见夏天" },
  { id: "three", title: "家人一起唱" },
  { id: "many", title: "通勤歌单" },
  { id: "long", title: "旧时光的声音 · 很长很长的名字" },
];
const visible = (page, selector) =>
  page.locator(selector).first().waitFor({ state: "visible" });
const waitCount = (page, selector, n) =>
  page.waitForFunction(
    ([s, n]) => document.querySelectorAll(s).length === n,
    [selector, n],
  );
const waitText = (page, selector, text) =>
  page.waitForFunction(
    ([s, t]) => document.querySelector(s)?.textContent === t,
    [selector, text],
  );
async function fixture(
  browser,
  width,
  height,
  touch = false,
  mode = "library",
) {
  const ctx = await browser.newContext({
    viewport: { width, height },
    hasTouch: touch,
  });
  const page = await ctx.newPage();
  page.setDefaultTimeout(5000);
  const state = {
    version: 1,
    mode,
    providerLabel: "QQ 音乐",
    roomName: "客厅",
    connected: true,
    outputReady: true,
    sourceStatus: "就绪",
    current: songs[0],
    queue: [songs[1], songs[2], songs[3], songs[4]],
    paused: true,
    positionMs: 33000,
    volume: 70,
    canReduce: true,
    canSeek: true,
    instance: "test",
    vocal: true,
    lyrics: [],
  };
  let ws;
  const mock = {
    page,
    state,
    commands: [],
    requests: [],
    errors: [],
    sync: 0,
    detailRefresh: false,
    failPage: false,
    change(patch) {
      Object.assign(state, patch);
      state.version++;
      ws.send(JSON.stringify(state));
    },
    async done() {
      await ctx.close();
      assert.deepEqual(this.errors, []);
      assert.equal(
        this.commands.length,
        new Set(this.commands.map((c) => c.requestId)).size,
      );
    },
  };
  page.on("pageerror", (e) => mock.errors.push(e.message));
  await ctx.routeWebSocket(/.*/, (socket) => {
    ws = socket;
    socket.onMessage(() => socket.send(JSON.stringify(state)));
  });
  await ctx.route("**/*", async (route) => {
    const req = route.request(),
      url = new URL(req.url()),
      api = url.pathname;
    if (url.origin !== origin) {
      mock.errors.push("external request");
      return route.abort();
    }
    if (!api.startsWith("/api/"))
      return route.fulfill({
        path: path.join(root, api === "/" ? "index.html" : api.slice(1)),
      });
    const json = (data) => route.fulfill({ json: data });
    if (api === "/api/health") return json({ demo: false, apk: false });
    if (api === "/api/join") return json({ token: "mock", state });
    if (req.headers().authorization !== "Bearer mock") mock.errors.push("auth");
    if (api === "/api/state") return json(state);
    if (api === "/api/search") return json({ songs, hasMore: false });
    if (api === "/api/playlists") {
      const params = url.searchParams,
        id = params.get("id"),
        pageNumber = Number(params.get("page") || 0);
      mock.requests.push(req.method() + " " + api + url.search);
      if (req.method() === "POST") {
        const { action, requestId } = req.postDataJSON();
        if (action !== "sync" || !requestId) mock.errors.push("sync");
        mock.sync = 2;
        return json({ syncing: true });
      }
      if (!id) {
        if (mock.sync === 2) {
          mock.sync--;
          return json({ syncing: true });
        }
        if (mock.sync === 1) {
          mock.sync--;
          mock.synced = true;
        }
        const playlists =
          pageNumber === 0 ? resources.slice(0, 3) : resources.slice(3);
        if (mock.synced && pageNumber === 0)
          playlists.push({ id: "new", title: "周末新歌单" });
        return json({ playlists, hasMore: pageNumber === 0, syncing: false });
      }
      if (id === "many")
        return json({
          songs: Array.from({ length: 40 }, (_, i) =>
            make(10 + pageNumber * 40 + i),
          ),
          hasMore: pageNumber < 3,
        });
      if (id === "two") return json({ songs: [], hasMore: false });
      if (id === "three")
        return json({
          songs: [{ ...make(202), title: "<img src=x onerror=alert(1)>" }],
          hasMore: false,
        });
      if (id !== "fav /+") mock.errors.push("playlist ID");
      if (params.get("refresh") === "1") mock.detailRefresh = true;
      if (pageNumber === 0)
        return json({
          songs: [
            songs[0],
            songs[1],
            songs[5],
            { ...make(9), playable: false },
            ...(mock.detailRefresh ? [make(111, "新加入的歌")] : []),
          ],
          hasMore: true,
        });
      if (mock.failPage)
        return route.fulfill({ status: 503, json: { error: "模拟连接中断" } });
      return json({ songs: [songs[5], songs[6], songs[7]], hasMore: false });
    }
    if (api === "/api/control" || api === "/api/queue") {
      const op = req.postDataJSON();
      mock.commands.push(op);
      if (!op.requestId) mock.errors.push("missing request id");
      const q = state.queue,
        find = (id) => q.findIndex((t) => t.entryId === id);
      if (op.action === "move") {
        const from = find(op.entryId),
          to = find(op.targetId);
        if (from < 0 || to < 0 || from === to) mock.errors.push("invalid move");
        q.splice(to, 0, q.splice(from, 1)[0]);
      } else if (op.action === "remove") q.splice(find(op.entryId), 1);
      else if (op.action === "top") q.unshift(...q.splice(find(op.entryId), 1));
      else if (op.action === "addMany" || op.id) {
        for (const id of op.ids || [op.id])
          q.push(songs.find((t) => t.id === id) || make(Number(id.slice(1))));
      } else mock.errors.push("unexpected control " + op.action);
      state.version++;
      return json(state);
    }
    mock.errors.push(api);
    return route.abort();
  });
  await page.goto(origin + "/#join=111111");
  await visible(page, "#online.ok");
  return mock;
}
async function shot(p, name) {
  assert.ok(
    await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
    name + " overflow",
  );
  await p.evaluate(() =>
    Promise.all(
      document
        .getAnimations()
        .filter(
          (a) =>
            a.playState === "running" &&
            Number.isFinite(a.effect?.getTiming().iterations),
        )
        .map((a) => a.finished.catch(() => {})),
    ),
  );
  await p.screenshot({ path: path.join(folder, name + ".png") });
}
async function layouts(browser) {
  for (const [width, height] of [
    [1440, 900],
    [768, 1024],
    [390, 844],
    [320, 640],
    [667, 375],
  ]) {
    const f = await fixture(browser, width, height),
      p = f.page;
    assert.equal(f.requests.length, 0);
    await p.click("#playlistTab");
    await waitCount(p, "[data-playlist]", 3);
    await p.click("#playlistMore");
    await waitCount(p, "[data-playlist]", 5);
    await shot(p, "lists-" + width);
    await p.click('[data-playlist="fav /+"]');
    await waitCount(p, "#playlistSongs [data-add]", 4);
    await shot(p, "tracks-" + width);
    assert.equal(await p.isDisabled("#playlistSongs [data-add=s0]"), true);
    assert.equal(await p.isDisabled("#playlistSongs [data-add=s9]"), true);
    await p.click("#playlistSongs [data-add=s5]");
    await waitText(p, "#count", "5");
    await p.click("#addMany");
    await waitText(p, "#count", "7");
    assert.deepEqual(f.commands.at(-1).ids, ["s6", "s7"]);
    assert.equal(await p.isDisabled("#addMany"), true);
    await p.click("#playlistBack");
    await p.click("[data-playlist=two]");
    await waitText(p, "#playlistStatus", "歌单为空");
    await p.click("#playlistBack");
    await p.click("[data-playlist=three]");
    await visible(p, "#playlistSongs .row");
    assert.equal(await p.locator("#playlistSongs img").count(), 0);
    await p.click("[data-tab=queue]");
    await shot(p, "queue-" + width);
    await p.click("[data-move=e2]");
    await visible(p, "#moveDialog");
    await p.selectOption("#slot", "e4");
    await p.click("#moveApply");
    await waitText(p, "#queued .row:nth-child(4) .title", songs[2].title);
    assert.equal(f.commands.at(-1).targetId, "e4");
    await p.click("[data-tab=playlists]");
    await waitCount(p, "[data-playlist]", 3);
    assert.equal(
      f.requests.filter((t) => t === "GET /api/playlists").length,
      2,
    );
    await f.done();
    console.log("playlist + batch + keyboard dialog", width, "ok");
  }
}
async function refresh(browser) {
  const f = await fixture(browser, 390, 844),
    p = f.page;
  await p.click("#playlistTab");
  await waitCount(p, "[data-playlist]", 3);
  await p.click("#refreshPlaylists");
  await waitText(p, "#playlistStatus", "同步中");
  await p.locator("[data-playlist=new]").waitFor({ timeout: 6500 });
  assert.deepEqual(f.requests.slice(0, 4), [
    "GET /api/playlists",
    "POST /api/playlists",
    "GET /api/playlists",
    "GET /api/playlists",
  ]);
  await p.click('[data-playlist="fav /+"]');
  await waitCount(p, "#playlistSongs .row", 4);
  await p.click("#refreshSongs");
  await waitCount(p, "#playlistSongs .row", 5);
  assert.equal(
    f.requests.at(-1),
    "GET /api/playlists?id=fav+%2F%2B&page=0&refresh=1",
  );
  f.failPage = true;
  await p.click("#addMany");
  await waitText(p, "#playlistStatus", "模拟连接中断");
  assert.equal(f.commands.length, 0);
  f.failPage = false;
  await p.click("#playlistMore");
  await waitCount(p, "#playlistSongs .row", 7);
  await p.click("#playlistBack");
  await p.click("#playlistMore");
  await p.click("[data-playlist=many]");
  await waitText(p, "#batchLabel", "最多点 96 首");
  await p.click("#addMany");
  await waitText(p, "#count", "100");
  assert.deepEqual(
    f.commands.at(-1).ids,
    Array.from({ length: 96 }, (_, i) => "s" + (10 + i)),
  );
  await p.click("#playlistBack");
  await p.click("#refreshPlaylists");
  await waitText(p, "#playlistStatus", "同步中");
  await p.click("[data-tab=search]");
  const n = f.requests.length;
  await p.waitForTimeout(2200);
  assert.equal(f.requests.length, n);
  await f.done();
  console.log(
    "timed sync + forced detail refresh, retry, ordered cap, leave ok",
  );
}
async function drag(browser, touch) {
  const f = await fixture(
      browser,
      touch ? 390 : 1440,
      touch ? 844 : 900,
      touch,
      touch ? "library" : "demo",
    ),
    p = f.page;
  if (!touch) assert.equal(await p.isVisible("#playlistTab"), false);
  await p.click("[data-tab=queue]");
  const handle = async (id) => {
    const b = await p.locator("[data-move=" + id + "]").boundingBox();
    return { x: b.x + b.width / 2, y: b.y + b.height / 2 };
  };
  const a = await handle("e1"),
    b = await handle("e3");
  if (touch) {
    const cdp = await p.context().newCDPSession(p);
    const emit = (type, point) =>
      cdp.send("Input.dispatchTouchEvent", {
        type,
        touchPoints: point ? [point] : [],
      });
    await emit("touchStart", a);
    await emit("touchMove", { x: a.x, y: a.y + 14 });
    await emit("touchMove", b);
    await emit("touchEnd");
  } else {
    await p.mouse.move(a.x, a.y);
    await p.mouse.down();
    await p.mouse.move(b.x, b.y, { steps: 8 });
    await p.mouse.up();
  }
  await waitText(p, "#queued .row:nth-child(3) .title", songs[1].title);
  assert.equal(f.commands.at(-1).entryId, "e1");
  assert.equal(f.commands.at(-1).targetId, "e3");
  assert.equal(await p.isVisible("#moveDialog"), false);
  await p.locator("[data-move=e1]").press("ArrowUp");
  await waitText(p, "#queued .row:nth-child(2) .title", songs[1].title);
  await p.locator("[data-move=e1]").press("Home");
  await waitText(p, "#queued .row:nth-child(1) .title", songs[1].title);
  await p.click("[data-action=top][data-entry=e4]");
  await waitText(p, "#queued .title", songs[4].title);
  await p.click("[data-action=remove][data-entry=e2]");
  await waitText(p, "#count", "3");
  const current = await handle("e4");
  await p.mouse.move(current.x, current.y);
  await p.mouse.down();
  await p.mouse.move(current.x, current.y + 50, { steps: 3 });
  f.change({ queue: [songs[3], songs[1]] });
  await waitCount(p, "#queued .row", 2);
  await p.mouse.up();
  await p.waitForTimeout(100);
  assert.equal(f.commands.length, 5);
  await f.done();
  console.log(
    touch ? "touch" : "mouse",
    "drag, keyboard, stale queue cancellation ok",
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
    await layouts(browser);
    await refresh(browser);
    await drag(browser, false);
    await drag(browser, true);
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});

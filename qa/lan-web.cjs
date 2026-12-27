const { chromium } = require("playwright");
const assert = require("node:assert/strict");
const path = require("node:path");
const fs = require("node:fs");
const source = path.resolve(__dirname, "../web"),
  origin = "http://127.0.0.1:51672";
const png = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
  "base64",
);
const A = { id: "a", name: "家庭客厅" },
  B = { id: "b", name: "楼上休闲室" },
  Long = { id: "long", name: "名称很长的三楼多功能休闲会客厅和壁炉边测试" };
let browser;
async function fixture({
  width = 390,
  height = 844,
  rooms = [],
  lanJoin = true,
  legacy = false,
  invalidJoin = false,
} = {}) {
  const ctx = await browser.newContext({ viewport: { width, height } });
  const store = {
    legacy,
    lanJoin,
    rooms,
    invalidJoin,
    calls: [],
    joins: [],
    qrs: 0,
    errors: [],
    rosterReads: 0,
    qrInvalid: false,
    expire: false,
    stale: false,
    discoveryDelay: 0,
    blocked: false,
    delayJoin: 0,
    ttl: 1,
  };
  const state = (id) => ({
    version: 1,
    mode: "library",
    providerLabel: "音乐资料库",
    roomName: [A, B, Long].find((v) => v.id === id)?.name || "扫码歌房",
    connected: true,
    outputReady: true,
    sourceStatus: "就绪",
    playbackError: "",
    queue: [],
    current: null,
    paused: true,
    vocal: false,
    lyrics: [],
    positionMs: 0,
    instance: "",
  });
  await ctx.routeWebSocket(/.*/, (ws) => {
    ws.onMessage((data) => {
      let { token } = JSON.parse(data);
      ws.send(JSON.stringify(state(token.slice(6))));
    });
  });
  await ctx.route("**/*", async (route) => {
    const req = route.request(),
      url = new URL(req.url()),
      resource = url.pathname;
    if (url.origin !== origin) {
      store.errors.push("unexpected external");
      return route.abort();
    }
    if (!resource.startsWith("/api/"))
      return route.fulfill({
        path: path.join(
          source,
          resource === "/" ? "index.html" : resource.slice(1),
        ),
      });
    const auth = req.headers().authorization;
    store.calls.push(resource);
    if (resource === "/api/health")
      return route.fulfill({ json: { demo: true, apk: true } });
    if (resource === "/api/rooms") {
      store.rosterReads++;
      if (auth) store.errors.push("leaked auth to discovery");
      if (store.discoveryDelay)
        await new Promise((r) => setTimeout(r, store.discoveryDelay));
      if (store.legacy)
        return route.fulfill({ status: 404, json: { error: "旧版" } });
      return route.fulfill({
        json: { rooms: store.rooms, lanJoin: store.lanJoin },
      });
    }
    if (resource === "/api/join") {
      if (auth) store.errors.push("leaked auth to join");
      const body = req.postDataJSON();
      store.joins.push(body);
      if (body.code === "666666") await new Promise((r) => setTimeout(r, 550));
      if (store.invalidJoin || body.code === "000000")
        return route.fulfill({ status: 401, json: { error: "配对码已过期" } });
      let id = body.roomId || body.code;
      return route.fulfill({
        json: { state: state(id), token: "token-" + id },
      });
    }
    if (!auth || !auth.startsWith("Bearer token-")) store.errors.push("auth");
    if (resource === "/api/state") {
      if (store.failedRestore) return route.abort();
      const s = state(auth?.slice("Bearer token-".length));
      if (store.stale) s.connected = false;
      if (store.expire)
        return route.fulfill({ status: 401, json: { error: "连接已失效" } });
      return route.fulfill({ json: s });
    }
    if (resource === "/api/room/qr") {
      store.qrs++;
      if (url.search) store.errors.push("secret query");
      if (store.qrInvalid)
        return route.fulfill({ status: 401, json: { error: "失效" } });
      if (store.blocked) await new Promise((r) => setTimeout(r, 650));
      return route.fulfill({
        body: png,
        headers: {
          "Content-Type": "image/png",
          "X-Expires-In": String(store.ttl),
          "Cache-Control": "no-store",
        },
      });
    }
    if (resource === "/api/search") {
      if (store.expire)
        return route.fulfill({ status: 401, json: { error: "连接已失效" } });
      return route.fulfill({ json: { songs: [], hasMore: false } });
    }
    store.errors.push("unexpected " + resource);
    return route.abort();
  });
  const create = async () => {
    const p = await ctx.newPage();
    p.setDefaultTimeout(4000);
    p.on("pageerror", (e) => store.errors.push(e.message));
    return p;
  };
  const p = await create();
  const stop = async () => {
    await ctx.close();
    assert.deepEqual(store.errors, []);
  };
  return { s: store, p, create, stop };
}
async function fit(p, name) {
  assert.equal(
    await p.evaluate(() => document.documentElement.scrollWidth),
    p.viewportSize().width,
    name,
  );
}
const match = async (p, sel, txt) =>
  p.waitForFunction(
    ([s, t]) => document.querySelector(s)?.textContent === t,
    [sel, txt],
  );
const visible = (p, s) => p.locator(s).waitFor({ state: "visible" });
async function disconnect(p) {
  await p.click("#disconnect");
  await p.click("#leave");
  await visible(p, "#pair");
}
async function run() {
  browser = await chromium.launch({
    channel: "chrome",
    chromiumSandbox: true,
    headless: true,
  });
  try {
    for (const [width, height] of [
      [1440, 900],
      [768, 1024],
      [390, 844],
      [320, 640],
      [667, 375],
      [844, 390],
    ]) {
      let { s, p, stop } = await fixture({
        width,
        height,
        rooms: [A, B, Long],
      });
      await p.goto(origin);
      await visible(p, "[data-room-id=long]");
      assert.equal(s.joins.length, 0);
      await fit(p, "roster");
      await p.screenshot({ path: "out/sm-autojoin-" + width + "-picker.png" });
      await p.click("#useCode");
      await visible(p, "#code");
      await p.click("#showRooms");
      await p.click("[data-room-id=long]");
      await visible(p, "#invite");
      await match(p, "#roomName", Long.name);
      await match(p, "#online", "就绪");
      await fit(p, "room");
      await p.screenshot({ path: "out/sm-autojoin-" + width + "-room.png" });
      await p.click("#invite");
      await visible(p, "#inviteQR");
      assert.equal(await p.locator("#inviteRoom").innerText(), Long.name);
      await fit(p, "qr");
      const b = await p.locator("#inviteQR").boundingBox();
      assert(b.width >= 180, "small QR");
      assert(b.y + b.height <= height, "cropped QR");
      await p.screenshot({ path: "out/sm-autojoin-" + width + "-dialog.png" });
      await p.click("#closeInvite");
      await p.waitForFunction(
        () => !document.querySelector("#inviteQR").hasAttribute("src"),
      );
      assert.equal(s.qrs, 1);
      await stop();
      console.log(width, "fit, multiple + picker + QR ok");
    }
    {
      const { s, p, create, stop } = await fixture({ rooms: [A] });
      await p.goto(origin);
      await match(p, "#roomName", A.name);
      assert.deepEqual(s.joins, [{ roomId: "a" }]);
      assert.equal(
        await p.evaluate(() => localStorage.starMicToken),
        "token-a",
      );
      await p.reload();
      await match(p, "#roomName", A.name);
      const p2 = await create();
      await p2.goto(origin);
      await match(p2, "#roomName", A.name);
      assert.equal(s.joins.length, 1);
      await p2.click("#invite");
      await visible(p2, "#inviteQR");
      await p2.waitForTimeout(1350);
      assert(s.qrs >= 2);
      await p2.keyboard.press("Escape");
      await p2.waitForFunction(
        () => !document.querySelector("#inviteQR").hasAttribute("src"),
      );
      const n = s.qrs;
      await p2.waitForTimeout(1150);
      assert.equal(s.qrs, n);
      s.blocked = true;
      await p2.click("#invite");
      await p2.click("#closeInvite");
      await p2.waitForTimeout(720);
      assert.equal(await p2.locator("#inviteQR").getAttribute("src"), null);
      await disconnect(p2);
      await visible(p2, "[data-room-id=a]");
      assert.equal(
        await p2.evaluate(() => localStorage.getItem("starMicToken")),
        null,
      );
      const reads = s.rosterReads;
      await p2.waitForTimeout(4250);
      assert(s.rosterReads > reads);
      assert.equal(s.joins.length, 1);
      await p2.reload();
      await visible(p2, "[data-room-id=a]");
      assert.equal(s.joins.length, 1);
      await p2.click("[data-room-id=a]");
      await visible(p2, "#invite");
      await stop();
      console.log(
        "auto + persistent restore + QR expiry + deliberate exit and reconnect ok",
      );
    }
    for (const config of [
      { legacy: true },
      { lanJoin: false, rooms: [A, B] },
      { rooms: [] },
    ]) {
      const { s, p, stop } = await fixture(config);
      await p.goto(origin);
      await p.waitForTimeout(120);
      if (!config.legacy && config.lanJoin !== false) {
        await visible(p, "#discoveryTitle");
        await p.click("#useCode");
      }
      await visible(p, "#code");
      assert.equal(s.joins.length, 0);
      await p.fill("#code", "001122");
      await p.click("#join");
      await visible(p, "#invite");
      assert.deepEqual(s.joins, [{ code: "001122" }]);
      await stop();
    }
    console.log("legacy server, disabled, and empty LAN ok");
    {
      const { s, p, stop } = await fixture({ rooms: [A] });
      await p.goto(origin + "/#join=111111");
      await visible(p, "#invite");
      assert.deepEqual(s.joins, [{ code: "111111" }]);
      assert(!p.url().includes("#"));
      await p.evaluate(() => (location.hash = "join=666666"));
      await p.waitForTimeout(65);
      await p.evaluate(() => (location.hash = "join=123456"));
      await visible(p, "#invite");
      await p.waitForTimeout(650);
      assert.equal(
        await p.evaluate(() => sessionStorage.starMicToken),
        "token-123456",
      );
      await p.evaluate(() => (location.hash = "join=000000"));
      await match(p, "#roomName", A.name);
      assert.deepEqual(s.joins.slice(-2), [
        { code: "000000" },
        { roomId: "a" },
      ]);
      await stop();
      console.log("hash priority, race, expired invitation fallback ok");
    }
    {
      const { s, p, stop } = await fixture({ rooms: [A] });
      await p.addInitScript(() => (sessionStorage.starMicToken = "token-b"));
      s.stale = true;
      await p.goto(origin);
      await match(p, "#roomName", A.name);
      assert.deepEqual(s.joins, [{ roomId: "a" }]);
      await stop();
      console.log("stale restored room replaced ok");
    }
    {
      const { s, p, stop } = await fixture({ rooms: [A] });
      await p.addInitScript(() => (sessionStorage.starMicToken = "token-b"));
      s.expire = true;
      await p.goto(origin);
      await match(p, "#roomName", A.name);
      assert.deepEqual(s.joins, [{ roomId: "a" }]);
      await p.fill("#query", "test");
      await p.press("#query", "Enter");
      await visible(p, "#pair");
      await visible(p, "[data-room-id=a]");
      assert.equal(s.joins.length, 1);
      s.expire = false;
      await p.click("[data-room-id=a]");
      await visible(p, "#invite");
      await stop();
      console.log("expired session, live expiration and loop guard ok");
    }
    {
      const { s, p, stop } = await fixture({ rooms: [] });
      await p.goto(origin);
      await p.waitForTimeout(100);
      s.rooms = [A];
      await p.waitForTimeout(4275);
      await visible(p, "#invite");
      assert.deepEqual(s.joins, [{ roomId: "a" }]);
      await stop();
      console.log("single TV appears on later poll ok");
    }
    {
      const { s, p, stop } = await fixture({ rooms: [] });
      s.failedRestore = true;
      await p.addInitScript(() => (localStorage.starMicToken = "token-b"));
      await p.goto(origin);
      await p.waitForTimeout(120);
      await visible(p, "#discoveryTitle");
      assert.equal(
        await p.evaluate(() => localStorage.starMicToken),
        "token-b",
      );
      s.failedRestore = false;
      await p.reload();
      await match(p, "#roomName", B.name);
      await stop();
      console.log("transient restore failure preserves valid token ok");
    }
    {
      const { s, p, stop } = await fixture({ rooms: [A] });
      await p.goto(origin);
      await visible(p, "#invite");
      await p.evaluate(() => {
        const before = performance.now();
        Object.defineProperty(performance, "now", {
          value: () => before + 61000,
        });
      });
      s.qrInvalid = true;
      await p.click("#invite");
      await p.waitForFunction(
        () => document.getElementById("inviteDialog").open === false,
      );
      await p.waitForTimeout(350);
      assert.equal(s.joins.length, 2);
      await visible(p, "#invite");
      await stop();
      console.log("normal expiry auto-rejoin ok");
    }
  } finally {
    await browser.close();
  }
}
run().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});

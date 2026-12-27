// Management console fixture tests. No requests leave the mock browser context.
const assert = require("node:assert/strict");
const { chromium } = require("playwright");
const path = require("node:path");
const fs = require("node:fs/promises");
const root = path.resolve(__dirname, "../web");
const base = "http://127.0.0.1:54921";
const folder = path.resolve(__dirname, "../out/admin-web");
const waitText = (p, id, value) =>
  p.waitForFunction(
    ([id, v]) => document.getElementById(id).textContent === v,
    [id, value],
  );
const waitOn = (p, id) => p.waitForSelector("#" + id + ":enabled");
const snap = async (p, name) => {
  assert(
    await p.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
    name + " horizontal overflow",
  );
  await p.screenshot({
    path: path.join(folder, name + ".png"),
    fullPage: true,
  });
};
async function setup(browser, width, height) {
  const ctx = await browser.newContext({ viewport: { width, height } });
  const p = await ctx.newPage();
  p.setDefaultTimeout(5000);
  const calls = [],
    errors = [];
  const d = {
    version: "1.1.0",
    uptimeSec: 174205,
    cpuPercent: 4.74,
    memoryMB: 68,
    mvCount: 21,
    mvSource: "ready",
    qq: "connected",
    devices: [
      {
        name: "客厅",
        version: "1.0.8",
        playing: true,
        paused: false,
        waiting: 4,
      },
      {
        name: "家庭影院",
        version: "1.0.9",
        playing: false,
        paused: true,
        waiting: 0,
      },
    ],
    settings: {
      mvEnabled: true,
      quality: "auto",
      lyrics: "qqmusic",
      autoTV: true,
      volume: 76,
    },
    logs: [
      { at: "2026-12-25T10:20:31+08:00", message: "已同步 QQ 音乐歌单" },
      { at: "2026-12-25T10:12:05+08:00", message: "已保存播放与更新设置" },
    ],
    update: {
      enabled: true,
      phase: "idle",
      latest: "1.2.0",
      available: true,
      progress: 0,
      error: "",
      notes: "模拟更新内容",
      checkedAt: "2026-12-25T10:26:53+08:00",
      tvVersion: "1.0.9",
      latestTV: "1.1.0",
      tvAvailable: true,
    },
  };
  const session = {
    status401: false,
    failSync: false,
    p,
    d,
    calls,
    async done() {
      await ctx.close();
      assert.deepEqual(errors, []);
    },
  };
  p.on("pageerror", (e) => errors.push(e.message));
  await ctx.route("**/*", async (route) => {
    const req = route.request(),
      url = new URL(req.url()),
      u = url.pathname;
    if (url.origin !== base || url.search) {
      errors.push("unexpected destination");
      return route.abort();
    }
    if (!u.startsWith("/api/"))
      return route.fulfill({
        path: path.join(
          root,
          u === "/admin/" ? "admin/index.html" : u.slice(1),
        ),
      });
    const op = u.slice("/api/admin/".length);
    if (
      (op === "status" || op === "bootstrap" ? "GET" : "POST") !== req.method()
    )
      errors.push("incorrect method " + op);
    const body = req.postDataJSON(),
      auth = req.headers().authorization;
    calls.push({ op, body });
    const reply = (json) => route.fulfill({ json }),
      fail = (status, error) => route.fulfill({ status, json: { error } });
    if (op === "bootstrap") {
      if (auth) errors.push("bootstrap received authorization");
      return reply({ setup: false });
    }
    if (op === "login") {
      if (auth) errors.push("login auth leaked");
      return body.password === "test-only"
        ? reply({ token: "fixture" })
        : fail(401, "密码错误");
    }
    if (auth !== "Bearer fixture") errors.push("missing authorization");
    switch (op) {
      case "status":
        return session.status401 ? fail(401, "expired") : reply(d);
      case "check":
        d.update.phase = "current";
        break;
      case "download":
        d.update.phase = "downloading";
        d.update.progress = 62;
        break;
      case "tv":
        d.update.tvAvailable = false;
        d.update.tvVersion = d.update.latestTV;
        break;
      case "install":
        d.update.phase = "waiting";
        break;
      case "cancel":
        d.update.phase = "ready";
        break;
      case "settings":
        d.settings = body;
        break;
      case "disconnect":
        if (body.confirm !== true) errors.push("disconnect unconfirmed");
        d.qq = "disconnected";
        break;
      case "sync":
        if (session.failSync) return fail(503, "模拟同步失败");
        break;
      case "logout":
        break;
      default:
        errors.push(op);
    }
    return reply({ ok: true });
  });
  await p.goto(base + "/admin/");
  await p.waitForSelector("#adminLogin");
  return session;
}
async function login(f) {
  await f.p.fill("#password", "test-only");
  await f.p.click("#login");
  await f.p.waitForSelector("#panel");
  if (f.d.update.enabled) await waitText(f.p, "updatePhase", "发现新版本");
  await waitOn(f.p, "refresh");
}
async function views(browser) {
  for (const [width, height] of [
    [1440, 900],
    [768, 1024],
    [390, 844],
    [320, 640],
    [844, 390],
  ]) {
    const f = await setup(browser, width, height);
    const { p, calls } = f;
    await snap(p, "login-" + width);
    await p.fill("#password", "incorrect");
    await p.click("#login");
    await waitText(p, "loginError", "密码错误");
    await login(f);
    await snap(p, "panel-" + width);
    assert.equal(calls.filter((c) => c.op === "check").length, 1);
    assert.equal(await p.inputValue("#password"), "");
    assert.equal(
      await p.evaluate(() => sessionStorage.starMicManager),
      "fixture",
    );
    assert.equal(await p.evaluate(() => localStorage.length), 0);
    assert.equal(await p.locator(".device").count(), 2);
    await p.click("#logout");
    await p.waitForSelector("#auth");
    assert.equal(
      await p.evaluate(() => sessionStorage.getItem("starMicManager")),
      null,
    );
    await f.done();
    console.log("login + panel + exit", width, "ok");
  }
}
async function flows(browser) {
  const f = await setup(browser, 390, 844);
  const { p, d, calls } = f;
  await login(f);
  await waitText(p, "mvSource", "已就绪");
  assert.equal(await p.locator("#mvCount").textContent(), "21");
  assert.equal(
    await p.isChecked("#onlineMV"),
    true,
    "online MV defaults on for older settings",
  );
  assert.ok((await p.locator("#deviceList").innerText()).includes("v1.0.8"));
  await p.uncheck("#onlineMV");
  await p.check("#onlineMV");
  assert(await p.isDisabled("#save"), "default is not dirty");
  await p.uncheck("#onlineMV");
  await p.selectOption("#quality", "720p");
  await p.selectOption("#lyrics", "qqmusic+lrclib");
  await p.uncheck("#autoTV");
  await p.locator("#volume").evaluate((el) => {
    el.value = 42;
    el.dispatchEvent(new Event("input", { bubbles: true }));
  });
  d.cpuPercent = 11;
  await waitText(p, "cpu", "11%");
  assert.equal(await p.inputValue("#quality"), "720p");
  assert.equal(await p.inputValue("#volume"), "42");
  assert.equal(calls.filter((c) => c.op === "check").length, 1);
  await p.click("#save");
  await p.waitForSelector("#save:disabled");
  assert.deepEqual(d.settings, {
    mvEnabled: true,
    onlineMV: false,
    quality: "720p",
    lyrics: "qqmusic+lrclib",
    autoTV: false,
    volume: 42,
  });
  await waitText(p, "mvSource", "已关闭");
  await p.uncheck("#mvEnabled");
  assert(await p.isDisabled("#onlineMV"));
  assert(await p.isDisabled("#quality"));
  await p.click("#undo");
  assert(await p.isChecked("#mvEnabled"));
  assert(!(await p.isChecked("#onlineMV")));
  d.mvSource = "offline";
  await p.check("#onlineMV");
  await p.click("#save");
  await waitText(p, "mvSource", "离线");
  assert.equal(d.settings.onlineMV, true);
  d.mvSource = "disabled";
  await p.click("#refresh");
  await waitText(p, "mvSource", "已关闭");
  d.mvSource = "ready";
  await p.click("#check");
  await waitOn(p, "check");
  assert.equal(calls.filter((c) => c.op === "check").length, 2);
  await p.click("#tv");
  await p.waitForSelector("#tv", { state: "hidden" });
  await waitText(p, "tvVersion", "v1.1.0");
  await p.click("#download");
  await waitText(p, "percent", "62%");
  await waitText(p, "updatePhase", "下载中");
  assert(await p.isDisabled("#check"));
  d.update.phase = "ready";
  d.update.progress = 100;
  await p.click("#refresh");
  await waitOn(p, "install");
  await p.click("#install");
  await p.waitForSelector("#confirm");
  await p.keyboard.press("Escape");
  assert.equal(calls.filter((c) => c.op === "install").length, 0);
  await p.click("#install");
  await p.click("#accept");
  await waitText(p, "updatePhase", "等待空闲");
  await p.click("#cancel");
  await waitOn(p, "install");
  f.failSync = true;
  await p.click("#sync");
  await waitText(p, "toast", "模拟同步失败");
  await waitOn(p, "sync");
  await p.click("#disconnect");
  await p.click("button[value=cancel]");
  assert.equal(calls.filter((c) => c.op === "disconnect").length, 0);
  await p.click("#disconnect");
  await p.click("#accept");
  await waitText(p, "qq", "未连接");
  assert.equal(await p.isVisible("#musicActions"), false);
  d.devices = [
    { name: "<img src=bad onerror=alert(1)>", waiting: 0, version: "未知" },
  ];
  d.update.notes = "<script>bad()</script>";
  d.logs = [{ at: "2026-01-10T10:00:00Z", message: "<b>活动</b>" }];
  d.qq = "unavailable";
  d.update.enabled = false;
  await p.click("#refresh");
  await waitText(p, "qq", "未接入");
  assert.equal(
    await p.locator("#deviceList img,#notes script,#logList b").count(),
    0,
  );
  assert.equal(await p.isVisible("#check"), false);
  await p.reload();
  await p.waitForSelector("#panel");
  assert.equal(calls.filter((c) => c.op === "check").length, 2);
  f.status401 = true;
  await p.click("#refresh");
  await p.waitForSelector("#auth");
  assert.equal(
    await p.evaluate(() => sessionStorage.getItem("starMicManager")),
    null,
  );
  await f.done();
  console.log(
    "auth, poll, settings, update actions, confirmations, error and injection states ok",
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
    await views(browser);
    await flows(browser);
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});

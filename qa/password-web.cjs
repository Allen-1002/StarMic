// Synthetic browser-only fixtures. Never call the actual administrator API.
const assert = require("node:assert/strict");
const { chromium } = require("playwright");
const path = require("node:path");
const fs = require("node:fs/promises");
const root = path.resolve(__dirname, "../web");
const base = "http://127.0.0.1:54126";
const folder = path.resolve(__dirname, "../out/password-web");
const visible = (p, id) => p.waitForSelector("#" + id + ":visible");
const text = (p, id, s) =>
  p.waitForFunction(
    ([id, v]) => document.getElementById(id)?.textContent === v,
    [id, s],
  );
const snap = async (p, name) => {
  assert(
    await p.evaluate(
      () =>
        document.documentElement.scrollWidth <= innerWidth &&
        [...document.querySelectorAll("dialog[open]")].every(
          (d) => d.scrollWidth <= d.clientWidth + 1,
        ),
    ),
    name + " overflow",
  );
  await p.screenshot({
    path: path.join(folder, name + ".png"),
    fullPage: name.startsWith("setup-"),
  });
};
async function fixture(browser, width, height) {
  const ctx = await browser.newContext({ viewport: { width, height } });
  const fail = [],
    calls = [];
  const value = {
    setup: true,
    broken: false,
    invalid: false,
    code: "00112233",
    password: "test-only",
    token: "",
    calls,
  };
  const dashboard = {
    version: "1.0.0",
    uptimeSec: 42,
    cpuPercent: 1.5,
    memoryMB: 26,
    qq: "unavailable",
    devices: [],
    settings: {
      quality: "auto",
      volume: 100,
      lyrics: "qqmusic",
      mvEnabled: true,
      autoTV: true,
    },
    logs: [],
    update: { enabled: false },
  };
  await ctx.route("**/*", async (r) => {
    const req = r.request(),
      url = new URL(req.url()),
      u = url.pathname;
    if (url.origin !== base || url.search) {
      fail.push("unexpected request");
      return r.abort();
    }
    if (!u.startsWith("/api/admin/"))
      return r.fulfill({
        path: path.join(
          root,
          u === "/admin/" ? "admin/index.html" : u.slice(1),
        ),
      });
    const op = u.split("/").at(-1),
      auth = req.headers().authorization,
      body = req.postDataJSON();
    calls.push(op);
    const ok = (json) => r.fulfill({ json }),
      error = (status, msg) => r.fulfill({ status, json: { error: msg } });
    if (["login", "setup", "bootstrap"].includes(op) && auth)
      fail.push("auth on public request");
    if (
      req.method() !== (["bootstrap", "status"].includes(op) ? "GET" : "POST")
    )
      fail.push("method");
    if (op === "bootstrap")
      return value.broken
        ? error(503, "服务不可用")
        : ok({ setup: value.setup });
    if (op === "setup") {
      if (!value.setup) return error(409, "已完成初始化");
      if (body.code !== value.code) return error(401, "设置码有误或已过期");
      if (Object.keys(body).sort().join(",") !== "code,password")
        fail.push("setup body");
      value.password = body.password;
      value.setup = false;
      value.token = "first-session";
      return ok({ token: value.token });
    }
    if (op === "login") {
      if (value.setup || body.password !== value.password)
        return error(401, "密码错误");
      value.token = "login-session";
      return ok({ token: value.token });
    }
    if (!value.token || auth !== "Bearer " + value.token || value.invalid)
      return error(401, "请重新登录");
    if (op === "status") return ok(dashboard);
    if (op === "logout") return ok({ ok: true });
    if (op === "password") {
      if (Object.keys(body).sort().join(",") !== "current,password")
        fail.push("password body");
      if (body.current !== value.password) return error(400, "当前密码错误");
      value.password = body.password;
      value.token = "rotated-session";
      return ok({ token: value.token });
    }
    fail.push(op);
    return r.abort();
  });
  value.page = async (initial) => {
    const p = await ctx.newPage();
    p.setDefaultTimeout(4000);
    p.on("pageerror", (e) => fail.push(e.message));
    if (initial)
      await p.addInitScript(() => (sessionStorage.starMicManager = "expired"));
    await p.goto(base + "/admin/");
    return p;
  };
  value.done = async () => {
    await ctx.close();
    assert.deepEqual(fail, []);
  };
  return value;
}
async function fill(p, code, next, confirm = next, first = true) {
  const ids = first
    ? ["setupCode", "setupPassword", "setupConfirm"]
    : ["currentPassword", "newPassword", "confirmPassword"];
  for (const [i, v] of [code, next, confirm].entries())
    await p.fill("#" + ids[i], v);
  await p.click(first ? "#setupSubmit" : "#passwordSubmit");
}
async function cleared(p) {
  assert(
    await p.evaluate(() =>
      [...document.querySelectorAll("#auth input, #passwordForm input")].every(
        (i) => i.value === "" && i.type === "password",
      ),
    ),
  );
  assert.equal(await p.evaluate(() => localStorage.length), 0);
}
async function layouts(browser) {
  for (const [w, h] of [
    [1440, 900],
    [768, 1024],
    [390, 844],
    [320, 640],
    [844, 390],
  ]) {
    const f = await fixture(browser, w, h),
      p = await f.page();
    await visible(p, "setupForm");
    assert.equal(await p.isVisible("#adminLogin"), false);
    await snap(p, "setup-" + w);
    if (w === 320) f.code = "previous-setup-password-123456789!";
    await fill(p, f.code, "星".repeat(8));
    await visible(p, "panel");
    await cleared(p);
    assert.equal(
      await p.evaluate(() => sessionStorage.starMicManager),
      "first-session",
    );
    await p.click("#changePassword");
    await visible(p, "passwordDialog");
    await snap(p, "change-" + w);
    await fill(p, f.password, "⭐".repeat(10), undefined, false);
    await text(p, "toast", "管理密码已修改");
    await cleared(p);
    assert.equal(
      await p.evaluate(() => sessionStorage.starMicManager),
      "rotated-session",
    );
    await p.reload();
    await visible(p, "panel");
    await f.done();
    console.log(w, "setup, rotation, persisted new token ok");
  }
}
async function boundary(browser) {
  const f = await fixture(browser, 390, 844),
    p = await f.page();
  await visible(p, "setupForm");
  await p.click("[data-reveal=setupPassword]");
  assert.equal(await p.getAttribute("#setupPassword", "type"), "text");
  await fill(p, f.code, "🍓".repeat(7));
  await text(p, "setupError", "新密码应为 8 至 128 个字符");
  await fill(p, f.code, "🪐".repeat(129));
  await text(p, "setupError", "新密码应为 8 至 128 个字符");
  await fill(p, f.code, "🪐".repeat(128), "星".repeat(128));
  await text(p, "setupError", "两次输入的密码不一致");
  assert.equal(f.calls.includes("setup"), false);
  await fill(p, "99999999", "星".repeat(8));
  await text(p, "setupError", "设置码有误或已过期");
  await fill(p, f.code, "🪐".repeat(128));
  await visible(p, "panel");
  await cleared(p);
  assert.equal(Array.from(f.password).length, 128);
  await p.click("#changePassword");
  await fill(p, "wrong-user-input", "valid-new", "valid-new", false);
  await text(p, "passwordError", "当前密码错误");
  assert.equal(await p.inputValue("#currentPassword"), "");
  await p.click("#passwordCancel");
  await p.waitForFunction(
    () => document.querySelector("#newPassword").value === "",
  );
  await cleared(p);
  await p.click("#changePassword");
  await fill(p, f.password, "abcd", "abcd", false);
  await text(p, "passwordError", "新密码应为 8 至 128 个字符");
  await fill(p, f.password, "new-password", "not-the-same", false);
  await text(p, "passwordError", "两次输入的密码不一致");
  f.invalid = true;
  await fill(p, f.password, "valid-new", undefined, false);
  await visible(p, "adminLogin");
  assert.equal(
    await p.evaluate(() => sessionStorage.getItem("starMicManager")),
    null,
  );
  await cleared(p);
  await f.done();
  console.log(
    "Unicode limits, code failure, wrong password, cancellation and expiration ok",
  );
}
async function conflicting(browser) {
  const f = await fixture(browser, 1440, 900);
  f.broken = true;
  const p = await f.page();
  await visible(p, "authRetry");
  await text(p, "authMessage", "服务不可用");
  f.broken = false;
  await p.click("#authRetry");
  await visible(p, "setupForm");
  const other = await f.page();
  await visible(other, "setupForm");
  await fill(other, f.code, "new-value");
  await visible(other, "panel");
  await fill(p, f.code, "later-value");
  await visible(p, "adminLogin");
  await cleared(p);
  await text(p, "loginError", "管理密码已设置，请登录");
  assert.equal(f.password, "new-value");
  await f.done();
  const stale = await fixture(browser, 390, 844);
  stale.setup = false;
  const old = await stale.page(true);
  await visible(old, "adminLogin");
  assert.deepEqual(stale.calls.slice(0, 3), [
    "bootstrap",
    "status",
    "bootstrap",
  ]);
  assert.equal(
    await old.evaluate(() => sessionStorage.getItem("starMicManager")),
    null,
  );
  await stale.done();
  console.log("bootstrap retry, simultaneous setup, stale session recovery ok");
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
    await boundary(browser);
    await conflicting(browser);
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});

"use strict";
const $ = (id) => document.getElementById(id);
const icons = {
  lock: '<rect x="4" y="10" width="16" height="11" rx="3"/><path d="M7 10V7a5 5 0 1 1 10 0v3m-5 5v2"/>',
  mic: '<rect x="8" y="2" width="8" height="13" rx="4"/><path d="M5 10v1a7 7 0 0 0 14 0v-1m-7 8v4m-3 0h6"/>',
  eye: '<path d="M2 12q10-15 20 0-10 15-20 0Z"/><circle cx="12" cy="12" r="3"/>',
  blind: '<path d="M3 3l18 18M8 6q7-4 14 6l-3 4M5 8l-3 4q7 10 14 6"/>',
  arrow: '<path d="M4 12h16m-7-7 7 7-7 7"/>',
  exit: '<path d="M10 4H5a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h5M9 12h12m-5-5 5 5-5 5"/>',
  refresh: '<path d="M4 4v6h6m-6 0a8.3 8.3 0 1 1 1 7"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  cpu: '<rect x="4" y="4" width="16" height="16" rx="3"/><path d="M9 2v2m6-2v2M9 20v2m6-2v2M2 9h2m-2 6h2m16-6h2m-2 6h2M9 9h6v6H9z"/>',
  memory:
    '<rect x="2" y="5" width="20" height="13" rx="2"/><path d="M7 9v4m5-4v4m5-4v4M6 18v2m6-2v2m6-2v2"/>',
  film: '<rect x="2.5" y="4.5" rx="3" width="19" height="15"/><path d="M10 9v6l5-3z" fill="currentColor"/>',
  tv: '<rect x="2" y="4" width="20" height="14" rx="3"/><path d="M8 21h8M12 18v3"/>',
  sliders:
    '<path d="M4 3v10m0 4v4m8-18v4m0 4v10m8-18v8m0 4v6"/><circle cx="4" cy="15" r="2"/><circle cx="12" cy="9" r="2"/><circle cx="20" cy="13" r="2"/>',
  music:
    '<path d="M9 16V6l11-3v12"/><ellipse cx="6" cy="17.5" rx="3" ry="2.5"/><ellipse cx="17" cy="16" rx="3" ry="2.5"/>',
  sync: '<path d="M3 9a9 9 0 0 1 16-3l2 3m0-6v6h-6m6 6a9 9 0 0 1-16 3l-2-3m0 6v-6h6"/>',
  download:
    '<path d="M12 3v12m-5-5 5 5 5-5M4 15v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4"/>',
  list: '<path d="M3 6h1m5 0h12M3 12h1m5 0h12M3 18h1m5 0h12"/>',
};
function draw(el, key) {
  // SVG paths are fixed constants. All service values render as plain text.
  el.innerHTML =
    '<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round">' +
    icons[key] +
    "</svg>";
}
document
  .querySelectorAll("[data-icon]")
  .forEach((el) => draw(el, el.dataset.icon));
const key = "starMicManager";
let auth = "",
  epoch = 0,
  status = null,
  pollTimer,
  toastTimer,
  reading = false,
  busy = "",
  dirty = false,
  checkOnOpen = true;
let deviceKey = "",
  logKey = "",
  confirmation = null;
function setAuth(value) {
  auth = value;
  try {
    if (value) sessionStorage.setItem(key, value);
    else sessionStorage.removeItem(key);
  } catch {}
}
function text(id, value) {
  const t = String(value ?? "");
  if ($(id).textContent !== t) $(id).textContent = t;
}
function node(tag, cls, value) {
  const el = document.createElement(tag);
  if (cls) el.className = cls;
  if (value != null) el.textContent = value;
  return el;
}
function pill(id, value, tone = "") {
  text(id, value);
  $(id).dataset.tone = tone;
}
function notify(msg) {
  text("toast", msg);
  $("toast").hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => ($("toast").hidden = true), 3800);
}
function error(id, msg) {
  text(id, msg);
  $(id).hidden = !msg;
}
function showPassword(show) {
  $("password").type = show ? "text" : "password";
  $("reveal").setAttribute("aria-label", show ? "隐藏密码" : "显示密码");
  draw($("reveal").firstElementChild, show ? "blind" : "eye");
}
function revealField(button, show) {
  const input = $(button.dataset.reveal);
  const label = input.labels[0].textContent;
  input.type = show ? "text" : "password";
  button.setAttribute("aria-label", (show ? "隐藏" : "显示") + label);
  button.setAttribute("aria-pressed", String(show));
  draw(button.firstElementChild, show ? "blind" : "eye");
}
for (const button of document.querySelectorAll("[data-reveal]")) {
  button.onclick = () =>
    revealField(button, $(button.dataset.reveal).type === "password");
}
function clearSecrets(form) {
  form.reset();
  for (const field of form.querySelectorAll("input")) {
    field.value = "";
    field.removeAttribute("aria-invalid");
  }
  for (const button of form.querySelectorAll("[data-reveal]"))
    revealField(button, false);
  error(form === $("setupForm") ? "setupError" : "passwordError", "");
}
function lockForm(form, locked) {
  form.setAttribute("aria-busy", String(locked));
  for (const field of form.querySelectorAll("input,button"))
    field.disabled = locked;
}
function closed(msg = "") {
  epoch++;
  setAuth("");
  clearTimeout(pollTimer);
  clearTimeout(toastTimer);
  if ($("confirm").open) $("confirm").close();
  if ($("passwordDialog").open) $("passwordDialog").close();
  clearSecrets($("passwordForm"));
  clearSecrets($("setupForm"));
  lockForm($("passwordForm"), false);
  lockForm($("setupForm"), false);
  confirmation = null;
  busy = "";
  reading = dirty = false;
  checkOnOpen = true;
  status = null;
  deviceKey = logKey = "";
  $("toast").hidden = $("panel").hidden = $("logout").hidden = true;
  $("auth").hidden = false;
  $("adminLogin").reset();
  showPassword(false);
  $("login").disabled = false;
  $("deviceList").replaceChildren();
  $("logList").replaceChildren();
  error("loginError", msg);
  error("backendError", "");
  void bootstrap(msg);
}
async function api(op, body) {
  const generation = epoch;
  const controller = new AbortController();
  const publicRequest = ["bootstrap", "login", "setup"].includes(op);
  const timer = setTimeout(
    () => controller.abort(),
    op === "status" || op === "bootstrap" ? 10000 : 30000,
  );
  try {
    const headers = {};
    if (auth && !publicRequest) headers.Authorization = "Bearer " + auth;
    if (body) headers["Content-Type"] = "application/json";
    const res = await fetch("/api/admin/" + op, {
      method: body ? "POST" : "GET",
      cache: "no-store",
      credentials: "omit",
      redirect: "error",
      headers,
      signal: controller.signal,
      body: body ? JSON.stringify(body) : undefined,
    });
    const data = await res.json().catch(() => null);
    if (generation !== epoch) throw new Error("会话已变更");
    if (res.status === 401 && !publicRequest) {
      closed("请重新登录");
      throw Error("请重新登录");
    }
    if (!res.ok || !data) {
      const failure = Error(data?.error || "请求失败");
      failure.status = res.status;
      throw failure;
    }
    return data;
  } catch (e) {
    if (e.name === "AbortError") throw Error("请求超时");
    if (e instanceof TypeError) throw Error("服务连接失败");
    throw e;
  } finally {
    clearTimeout(timer);
  }
}
function elapsed(value) {
  if (!Number.isFinite(value)) return "—";
  const minutes = Math.floor(value / 60),
    hours = Math.floor(minutes / 60);
  return hours >= 24
    ? Math.floor(hours / 24) + " 天 " + (hours % 24) + " 小时"
    : hours
      ? hours + " 时 " + (minutes % 60) + " 分"
      : minutes
        ? minutes + " 分 " + (value % 60) + " 秒"
        : value + " 秒";
}
function number(n, suffix) {
  return Number.isFinite(n) ? Number(n.toFixed(1)) + suffix : "—";
}
function date(raw, short = false) {
  const d = new Date(raw);
  if (!raw || !Number.isFinite(d.getTime()) || d.getFullYear() < 2000)
    return "";
  const pad = (n) => String(n).padStart(2, "0");
  return (
    (short ? "" : pad(d.getMonth() + 1) + "-" + pad(d.getDate()) + " ") +
    pad(d.getHours()) +
    ":" +
    pad(d.getMinutes()) +
    ":" +
    pad(d.getSeconds())
  );
}
const version = (v) =>
  !v ? "—" : /^v?\d/.test(v) ? "v" + String(v).replace(/^v/, "") : String(v);
function versionLine(val, latest, available) {
  return version(val) + (latest && available ? " → " + version(latest) : "");
}
function drawDevices(devices) {
  const k = JSON.stringify(devices);
  if (k === deviceKey) return;
  deviceKey = k;
  text("tvCount", devices.length);
  const cards = devices.map((d) => {
    const card = node("div", "device"),
      left = node("div", "device-name"),
      icon = node("i"),
      meta = node("div"),
      right = node("div", "device-state");
    draw(icon, "tv");
    meta.append(
      node("strong", "", d.name || "星麦电视"),
      node("span", "", version(d.version)),
    );
    left.append(icon, meta);
    right.append(
      node(
        "strong",
        "",
        d.paused && d.playing ? "已暂停" : d.playing ? "播放中" : "空闲",
      ),
      node("span", "device-meta", "待唱 " + (d.waiting || 0) + " 首"),
    );
    card.append(left, right);
    return card;
  });
  $("deviceList").replaceChildren(
    ...(cards.length ? cards : [node("div", "empty", "暂无在线电视")]),
  );
}
function drawLogs(logs) {
  const k = JSON.stringify(logs);
  if (k === logKey) return;
  logKey = k;
  const events = logs.map((log) => {
    const el = node("div", "event"),
      t = node("time", "", date(log.at, true) || "—");
    t.title = date(log.at);
    el.append(t, node("span", "", log.message));
    return el;
  });
  $("logList").replaceChildren(
    ...(events.length ? events : [node("div", "empty", "暂无活动")]),
  );
}
function gain() {
  const label = $("volume").value + "%";
  text("level", label);
  $("volume").style.setProperty("--fill", label);
}
function settings() {
  return {
    mvEnabled: $("mvEnabled").checked,
    onlineMV: $("onlineMV").checked,
    quality: $("quality").value,
    lyrics: $("lyrics").value,
    autoTV: $("autoTV").checked,
    volume: $("volume").valueAsNumber,
  };
}
function resetSettings() {
  const s = status.settings;
  $("mvEnabled").checked = !!s.mvEnabled;
  $("onlineMV").checked = s.onlineMV ?? true;
  $("quality").value = s.quality;
  $("lyrics").value = s.lyrics;
  $("autoTV").checked = !!s.autoTV;
  $("volume").value = s.volume ?? 100;
  dirty = false;
  gain();
}
const phases = {
  idle: "待检查",
  checking: "检查中",
  downloading: "下载中",
  ready: "已下载",
  waiting: "等待空闲",
  installing: "安装中",
  failed: "更新失败",
  current: "已是最新",
};
function actions() {
  if (!status) return;
  const u = status.update || {},
    p = u.phase || "idle";
  const locked = ["checking", "downloading", "waiting", "installing"].includes(
    p,
  );
  const enabled = !!u.enabled;
  $("changePassword").disabled = !!busy;
  $("options").disabled = !!busy || !status.settings;
  $("quality").disabled = $("onlineMV").disabled = !$("mvEnabled").checked;
  $("save").disabled = !dirty;
  $("undo").hidden = !dirty;
  $("musicActions").hidden = status.qq !== "connected";
  $("updateActions").hidden = !enabled;
  $("download").hidden = !enabled || !u.available || locked || p === "ready";
  $("install").hidden = !enabled || p !== "ready";
  $("cancel").hidden = !enabled || p !== "waiting";
  $("tv").hidden = !enabled || !u.tvAvailable || locked;
  for (const op of [
    "sync",
    "disconnect",
    "check",
    "download",
    "install",
    "cancel",
    "tv",
    "refresh",
  ]) {
    $(op).disabled =
      !!busy || (op === "check" && locked) || (op === "refresh" && reading);
    $(op).setAttribute("aria-busy", String(busy === op));
  }
}
function render() {
  const d = status,
    u = d.update || {};
  $("auth").hidden = true;
  $("panel").hidden = $("logout").hidden = false;
  pill("health", "运行中", "ok");
  error("backendError", "");
  text("uptime", elapsed(d.uptimeSec));
  text("cpu", number(d.cpuPercent, "%"));
  text("memory", number(d.memoryMB, " MB"));
  text("mvCount", d.mvCount ?? "—");
  if (
    d.mvSource === "disabled" ||
    d.settings?.mvEnabled === false ||
    d.settings?.onlineMV === false
  )
    pill("mvSource", "已关闭");
  else if (d.mvSource === "ready") pill("mvSource", "已就绪", "ok");
  else if (d.mvSource === "offline") pill("mvSource", "离线", "bad");
  else pill("mvSource", "未接入");
  drawDevices(d.devices || []);
  drawLogs(d.logs || []);
  if (!dirty && d.settings) resetSettings();
  if (d.qq === "connected") pill("qq", "已连接", "ok");
  else if (d.qq === "disconnected") pill("qq", "未连接", "busy");
  else pill("qq", "未接入");
  text("serviceVersion", versionLine(d.version, u.latest, u.available));
  text("tvVersion", versionLine(u.tvVersion, u.latestTV, u.tvAvailable));
  const p = u.phase || "idle";
  const phase =
    (p === "idle" || p === "current") && (u.available || u.tvAvailable)
      ? "发现新版本"
      : phases[p] || "待检查";
  pill(
    "updatePhase",
    u.enabled ? phase : "更新未启用",
    !u.enabled
      ? ""
      : p === "failed"
        ? "bad"
        : phase === "已是最新"
          ? "ok"
          : "busy",
  );
  $("checkedRow").hidden = !date(u.checkedAt);
  text("checked", date(u.checkedAt));
  const percent = Math.min(100, Math.max(0, Math.round(u.progress || 0)));
  $("phaseProgress").hidden = !u.enabled || p !== "downloading";
  $("progress").value = percent;
  text("percent", percent + "%");
  $("release").hidden = !u.notes;
  text("notes", u.notes);
  error("updateError", u.error);
  actions();
}
function schedule() {
  clearTimeout(pollTimer);
  if (auth && !document.hidden) pollTimer = setTimeout(readStatus, 3000);
}
async function readStatus() {
  if (!auth || busy || reading) return;
  const generation = epoch;
  reading = true;
  clearTimeout(pollTimer);
  actions();
  try {
    const value = await api("status");
    if (epoch !== generation || busy) return;
    status = value;
    render();
  } catch (e) {
    if (generation === epoch) {
      if (status) {
        pill("health", "连接中断", "bad");
        error("backendError", e.message);
      } else authPending(e.message, true);
    }
  } finally {
    if (generation === epoch) {
      reading = false;
      actions();
      if (checkOnOpen && status && !busy) {
        checkOnOpen = false;
        const u = status.update;
        if (u?.enabled) void act("check");
        else schedule();
      } else schedule();
    }
  }
}
const done = {
  settings: "设置已保存",
  sync: "已请求同步歌单",
  disconnect: "QQ 音乐已断开",
  tv: "已请求同步电视安装包",
  cancel: "已取消等待",
  install: "已提交安装",
};
async function act(op, body = {}) {
  if (!auth || busy) return;
  const generation = ++epoch;
  reading = false;
  clearTimeout(pollTimer);
  busy = op;
  actions();
  try {
    await api(op, body);
    if (epoch !== generation) return;
    if (op === "settings") dirty = false;
    if (done[op]) notify(done[op]);
  } catch (e) {
    if (generation === epoch) notify(e.message);
  } finally {
    if (epoch === generation) {
      busy = "";
      await readStatus();
    }
  }
}
function ask(op) {
  if (busy || $(op).disabled || $(op).hidden) return;
  const disconnect = op === "disconnect";
  text("question", disconnect ? "断开 QQ 音乐？" : "空闲时安装更新？");
  text(
    "impact",
    disconnect
      ? "将退出当前 QQ 音乐账号，恢复播放需要重新授权。"
      : "电视空闲时将安装 " +
          version(status.update.latest) +
          "，星麦服务将重启。",
  );
  text("accept", disconnect ? "确认断开" : "确认安装");
  $("accept").className = disconnect ? "danger" : "primary";
  confirmation = { op, target: status.update?.latest };
  $("confirm").returnValue = "";
  $("confirm").showModal();
}
$("confirm").onclose = () => {
  const approved = confirmation;
  confirmation = null;
  if (!approved || $("confirm").returnValue !== "ok" || !status) return;
  if (approved.op === "disconnect" && status.qq === "connected")
    void act("disconnect", { confirm: true });
  else if (
    approved.op === "install" &&
    status.update?.phase === "ready" &&
    status.update?.latest === approved.target
  )
    void act("install");
  else notify("状态已变化");
};
for (const op of [
  "check",
  "download",
  "cancel",
  "tv",
  "sync",
  "disconnect",
  "install",
]) {
  $(op).onclick = () => {
    if (op === "disconnect" || op === "install") ask(op);
    else void act(op);
  };
}
$("refresh").onclick = readStatus;
$("undo").onclick = () => {
  resetSettings();
  actions();
};
$("settingsForm").oninput = () => {
  const v = settings();
  const saved = {
    ...status.settings,
    onlineMV: status.settings.onlineMV ?? true,
  };
  dirty = Object.keys(v).some((k) => saved[k] !== v[k]);
  gain();
  actions();
};
$("settingsForm").onsubmit = (e) => {
  e.preventDefault();
  if (dirty) void act("settings", settings());
};
let bootstrapRequest = 0;
function authPending(message = "连接中", retry = false) {
  $("authState").hidden = false;
  $("adminLogin").hidden = $("setupForm").hidden = true;
  text("authMessage", message);
  $("authRetry").hidden = !retry;
}
async function bootstrap(msg = "", quiet = false) {
  const sequence = ++bootstrapRequest;
  const generation = epoch;
  const wasSetup = !$("setupForm").hidden;
  if (!quiet) authPending();
  try {
    const data = await api("bootstrap");
    if (sequence !== bootstrapRequest || generation !== epoch) return;
    if (typeof data.setup !== "boolean") throw Error("无法读取初始化状态");
    if (data.setup) {
      setAuth("");
      $("password").value = "";
      showPassword(false);
    } else if (auth) {
      await readStatus();
      return;
    } else if (wasSetup) {
      clearSecrets($("setupForm"));
      msg = "管理密码已设置，请登录";
    }
    $("authState").hidden = true;
    $("setupForm").hidden = !data.setup;
    $("adminLogin").hidden = data.setup;
    if (!data.setup) error("loginError", msg);
  } catch (e) {
    if (sequence === bootstrapRequest && generation === epoch && !quiet)
      authPending(e.message, true);
  }
}
$("authRetry").onclick = () => bootstrap();
function checkNewPassword(next, confirmation, target) {
  // Count Unicode code points just as the server does, including non-BMP characters.
  const length = Array.from(next.value).length;
  const invalid = length < 8 || length > 128;
  const mismatch = next.value !== confirmation.value;
  if (!invalid && !mismatch) return true;
  const bad = invalid ? next : confirmation;
  bad.setAttribute("aria-invalid", "true");
  error(
    target,
    invalid ? "新密码应为 8 至 128 个字符" : "两次输入的密码不一致",
  );
  bad.focus();
  return false;
}
function beginSession(result) {
  if (!result?.token) throw Error("登录失败");
  setAuth(result.token);
  clearSecrets($("setupForm"));
  $("password").value = "";
  showPassword(false);
  error("loginError", "");
  checkOnOpen = true;
  busy = "";
  authPending();
  void readStatus();
}
$("reveal").onclick = () => showPassword($("password").type === "password");
$("adminLogin").onsubmit = async (e) => {
  e.preventDefault();
  if (busy || $("login").disabled || $("adminLogin").hidden) return;
  const generation = ++epoch;
  $("login").disabled = true;
  error("loginError", "");
  try {
    const result = await api("login", { password: $("password").value });
    if (generation === epoch) beginSession(result);
  } catch (e) {
    if (generation === epoch) {
      error("loginError", e.message);
      void bootstrap(e.message, true);
    }
  } finally {
    if (generation === epoch) $("login").disabled = false;
  }
};
const setupForm = $("setupForm"),
  passwordForm = $("passwordForm"),
  passwordDialog = $("passwordDialog");
for (const form of [setupForm, passwordForm]) {
  form.oninput = () => {
    for (const el of form.querySelectorAll("[aria-invalid]"))
      el.removeAttribute("aria-invalid");
    error(form === setupForm ? "setupError" : "passwordError", "");
  };
  form.onsubmit = async (e) => {
    e.preventDefault();
    if (busy || form.hidden || form.getAttribute("aria-busy") === "true")
      return;
    const first = form === setupForm;
    const current = first ? $("setupCode") : $("currentPassword");
    const next = first ? $("setupPassword") : $("newPassword");
    const confirm = first ? $("setupConfirm") : $("confirmPassword");
    const target = first ? "setupError" : "passwordError";
    if (!checkNewPassword(next, confirm, target)) return;
    const generation = ++epoch;
    busy = first ? "setup" : "password";
    clearTimeout(pollTimer);
    reading = false;
    lockForm(form, true);
    actions();
    error(target, "");
    try {
      const result = await api(
        busy,
        first
          ? { code: current.value, password: next.value }
          : { current: current.value, password: next.value },
      );
      if (generation !== epoch) return;
      if (!result?.token) throw Error("未获取管理会话，请重新登录");
      if (first) {
        beginSession(result);
      } else {
        setAuth(result.token);
        clearSecrets(form);
        passwordDialog.close();
        notify("管理密码已修改");
      }
    } catch (e) {
      if (generation !== epoch) return;
      error(target, e.message);
      if (first) {
        // A concurrent tab may already have completed setup.
        await bootstrap("", true);
      } else if (e.status === 400) {
        current.value = "";
      }
    } finally {
      if (generation === epoch) {
        busy = "";
        lockForm(form, false);
        if (!first) {
          actions();
          void readStatus();
        }
      }
    }
  };
}
$("changePassword").onclick = () => {
  if (!auth || busy) return;
  clearSecrets(passwordForm);
  passwordDialog.showModal();
};
$("passwordCancel").onclick = () => passwordDialog.close();
passwordDialog.oncancel = (e) => {
  if (busy === "password") e.preventDefault();
};
passwordDialog.onclose = () => clearSecrets(passwordForm);
$("logout").onclick = async () => {
  if (!auth) return;
  const generation = ++epoch;
  clearTimeout(pollTimer);
  busy = "logout";
  actions();
  try {
    await api("logout", {});
  } catch {}
  if (generation === epoch) closed();
};
document.addEventListener("visibilitychange", () => {
  if (document.hidden) clearTimeout(pollTimer);
  else if (auth) void readStatus();
  else if (!busy && !$("login").disabled) void bootstrap("", true);
});
try {
  auth = sessionStorage.getItem(key) || "";
} catch {}
void bootstrap();

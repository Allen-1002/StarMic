"use strict";
const $ = (id) => document.getElementById(id);
let token = sessionStorage.getItem("star-stage") || "",
  state,
  base = 0,
  qrURL,
  expires = 0,
  last = "",
  retry = 500;
async function request(path, body, blob = false) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 24000);
  try {
    const res = await fetch(path, {
      method: body ? "POST" : "GET",
      headers: body
        ? { "Content-Type": "application/json" }
        : { Authorization: "Bearer " + token },
      body: body ? JSON.stringify(body) : undefined,
      signal: controller.signal,
    });
    if (!res.ok) {
      if (res.status === 401) {
        token = "";
        sessionStorage.removeItem("star-stage");
      }
      throw Error("offline");
    }
    return blob ? await res.blob() : await res.json();
  } finally {
    clearTimeout(timer);
  }
}
async function pairing() {
  const data = await request("/api/tv/code");
  const img = await request("/api/tv/qr", null, true);
  if (qrURL) URL.revokeObjectURL(qrURL);
  $("qr").src = qrURL = URL.createObjectURL(img);
  $("qr").hidden = false;
  $("code").textContent = data.code;
  $("remote").href = "/#join=" + data.code;
  $("remote").hidden = false;
  expires = Date.now() + Math.max(1, data.expiresIn) * 1000;
}
function update(v) {
  if (state && state.version > v.version) return;
  state = v;
  base = performance.now();
  last = "";
  $("status").textContent =
    v.current && v.paused ? "静音演示 · 已暂停" : "静音演示";
  $("home").hidden = !!v.current;
  $("song").hidden = !v.current;
  $("coming").textContent = v.queue.length
    ? "下一首　" + v.queue[0].title + "　·　" + v.queue[0].artist
    : "";
  if (v.current) {
    $("title").textContent = v.current.title;
    $("artist").textContent = v.current.artist;
    $("variant").textContent = v.vocal ? "原唱" : "伴奏";
    $("end").textContent = time(v.current.durationMs);
  }
}
function time(ms) {
  const sec = Math.floor(ms / 1000);
  return Math.floor(sec / 60) + ":" + String(sec % 60).padStart(2, "0");
}
function tick() {
  if (!state?.current) return;
  const t = Math.min(
    state.current.durationMs,
    state.positionMs + (state.paused ? 0 : performance.now() - base),
  );
  $("fill").style.width = (100 * t) / state.current.durationMs + "%";
  $("at").textContent = time(t);
  const lines = state.lyrics;
  let n = 0;
  while (n + 1 < lines.length && lines[n + 1].atMs <= t) n++;
  if (last !== n) {
    last = n;
    $("previous").textContent = lines[n - 1]?.text || "";
    $("line").textContent = lines[n]?.text || "暂无歌词";
    $("next").textContent = lines[n + 1]?.text || "";
  }
}
async function cycle() {
  try {
    if (!token) {
      const data = await request("/api/tv", { demo: true });
      token = data.token;
      sessionStorage.setItem("star-stage", token);
      state = null;
      expires = 0;
      update(data.state);
    }
    if (Date.now() >= expires) await pairing();
    const wait = Math.min(
      14,
      Math.max(1, Math.ceil((expires - Date.now()) / 1000)),
    );
    update(
      await request(
        "/api/state" +
          (state ? "?since=" + state.version + "&wait=" + wait : ""),
      ),
    );
    retry = 500;
    $("retry").hidden = true;
    setTimeout(cycle, 5);
  } catch {
    $("status").textContent = "连接中断";
    $("retry").hidden = false;
    $("remote").hidden = true;
    $("qr").hidden = true;
    $("code").textContent = "";
    expires = 0;
    setTimeout(cycle, retry);
    retry = Math.min(12000, retry * 2);
  }
}
$("retry").onclick = () => location.reload();
setInterval(tick, 100);
cycle();

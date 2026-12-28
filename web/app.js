"use strict";
const $ = (id) => document.getElementById(id);
const icons = {
  timing:
    '<circle cx="12" cy="13" r="8.5"/><path d="M9 2h6m-3 7v4l3 2m4-8 2-2"/>',
  earlier: '<path d="M20 12H4m7-7-7 7 7 7"/>',
  probe:
    '<rect x="2" y="4" width="17" height="14" rx="3"/><path d="M8 8v6l5-3z" fill="currentColor"/><circle cx="17" cy="16" r="4" fill="#221d32"/><path d="m20 19 3 3"/>',
  film: '<rect x="2.5" y="4.5" rx="3" width="19" height="15"/><path d="M10 9v6l5-3z" fill="currentColor"/>',
  albums:
    '<path d="M7 3h10M5 7h14"/><rect x="3" y="11" width="18" height="10" rx="2"/><path d="m11 14 3 2-3 2Z"/>',
  heart:
    '<path d="M12 21S2.5 15.8 2.5 8.6a5.1 5.1 0 0 1 9.5-2.8 5.1 5.1 0 0 1 9.5 2.8C21.5 15.8 12 21 12 21Z" fill="currentColor" stroke-width="1.2"/>',
  back: '<path d="M20 12H4m7-7-7 7 7 7"/>',
  addQueue: '<path d="M3 5h18M3 11h10M3 17h6m9-4v8m-4-4h8"/>',
  grip: '<path stroke-width="3.5" d="M8.5 5h.1m6.8 0h.1M8.5 12h.1m6.8 0h.1M8.5 19h.1m6.8 0h.1"/>',
  previous:
    '<g transform="translate(24,0) scale(-1,1)"><path d="M4 5.8q0-2 1.6-1l10 6q1.8 1.2 0 2.4l-10 6q-1.6 1-1.6-1Z" stroke="none" fill="currentColor"/><path d="M19 6v12" stroke-width="3.5"/></g>',
  restart: '<path d="M4 4v6h6m-6 0a8.3 8.3 0 1 1 1 7"/>',
  sound:
    '<path d="M3 9h4l5-4v14l-5-4H3zM16 8a6 6 0 0 1 0 8m3-11a10 10 0 0 1 0 14"/>',
  silent: '<path d="M3 9h4l5-4v14l-5-4H3zM16 9l6 6m0-6-6 6"/>',
  reduced:
    '<path d="M8 8V6a4 4 0 0 1 8 0v5m-3 4a4 4 0 0 1-5-4M5 10v1a7 7 0 0 0 11.5 5.4M19 10v1a7 7 0 0 1-.3 2M12 18v4m-3 0h6M3 3l18 18"/>',
  qr: '<path d="M3 3h6v6H3zm12 0h6v6h-6zM3 15h6v6H3zm11-1h3v3h-3zm7 0v3m-7 4h3m4-1v1h-1"/>',
  download:
    '<path d="M12 3v12m-5-5 5 5 5-5M4 15v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4"/>',
  tv: '<rect x="2" y="4" width="20" height="14" rx="3"/><path d="M8 21h8M12 18v3m-4-10h.1m3.9 0h.1m3.9 0h.1"/>',
  arrow: '<path d="M4 12h16m-7-7 7 7-7 7"/>',
  search: '<circle cx="10.5" cy="10.5" r="7.3"/><path d="m16 16 5 5"/>',
  queue:
    '<path d="M3 5h17M3 11h8M3 17h5m9-1V9l4 1.5"/><circle cx="14.5" cy="17.5" r="2.7"/>',
  remote:
    '<path d="M4 3v10m0 4v4m8-18v4m0 4v10m8-18v8m0 4v6"/><circle cx="4" cy="15" r="2"/><circle cx="12" cy="9" r="2"/><circle cx="20" cy="13" r="2"/>',
  exit: '<path d="M10 4H5a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h5M9 12h12m-5-5 5 5-5 5"/>',
  close: '<path d="M6 6l12 12M18 6 6 18"/>',
  mic: '<rect x="8" y="2" width="8" height="13" rx="4"/><path d="M5 10v1a7 7 0 0 0 14 0v-1m-7 8v4m-3 0h6"/>',
  pause: '<path d="M8.5 5.5v13M15.5 5.5v13" stroke-width="4.5"/>',
  resume:
    '<path d="M6 4.8q0-1.8 1.6-.9l12 7q1.7 1.1 0 2.2l-12 7q-1.6.9-1.6-.9Z" stroke="none" fill="currentColor"/>',
  next: '<path d="M4 5.8q0-2 1.6-1l10 6q1.8 1.2 0 2.4l-10 6q-1.6 1-1.6-1Z" stroke="none" fill="currentColor"/><path d="M19 6v12" stroke-width="3.5"/>',
  top: '<path d="M5 4h14M12 21V9m-6 6 6-6 6 6"/>',
  remove: '<path d="M4 7h16m-11 0V4h6v3m-9 0 1 13h10l1-13m-8 4v5m4-5v5"/>',
  add: '<path d="M12 5v14M5 12h14" stroke-width="2.3"/>',
  check: '<path d="m4 12 5 5L20 6"/>',
  note: '<path d="M9 16V6l11-3v12"/><ellipse cx="6" cy="17.5" rx="3" ry="2.5"/><ellipse cx="17" cy="16" rx="3" ry="2.5"/>',
  wave: '<path d="M3 10v4m4-7v10m5-14v18m5-14v10m4-7v4" stroke-width="2.3"/>',
};
function icon(el, name) {
  // Only trusted literal artwork is HTML; provider and room fields use textContent.
  el.innerHTML =
    '<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round">' +
    icons[name] +
    "</svg>";
}
document
  .querySelectorAll("[data-icon]")
  .forEach((el) => icon(el, el.dataset.icon));
const media = matchMedia("(max-width:760px)");
let token = "",
  state = null,
  epoch = 0,
  socket,
  reconnectTimer,
  pollTimer,
  searchAbort,
  searchTimer,
  toastTimer;
let pending = new Set(),
  seq = 0,
  retry = 0,
  currentKey = "",
  queueKey = "",
  anchor = 0,
  snapshotTime = 0,
  activeLine = -2;
const storage = "starMicToken";
const optOutKey = "starMicDisconnected";
function readStorage(area, key) {
  try {
    return window[area].getItem(key) || "";
  } catch {
    return "";
  }
}
function writeStorage(area, key, value) {
  try {
    if (value) window[area].setItem(key, value);
    else window[area].removeItem(key);
  } catch {
    /* Private tabs can still use the current in-memory session. */
  }
}
function setToken(value) {
  // Each tab keeps its own room. Do not remove another tab’s more recent pairing.
  if (value || readStorage("localStorage", storage) === token)
    writeStorage("localStorage", storage, value);
  writeStorage("sessionStorage", storage, value);
  token = value;
  if (value) writeStorage("sessionStorage", optOutKey, "");
}
function node(tag, cls, value) {
  const el = document.createElement(tag);
  if (cls) el.className = cls;
  if (value != null) el.textContent = value;
  return el;
}
function btn(label, name) {
  const el = node("button", "icon");
  el.type = "button";
  el.title = label;
  el.setAttribute("aria-label", label);
  icon(el, name);
  return el;
}
function cover(song) {
  const n = Array.from(String(song.id)).reduce(
    (v, c) => (v * 31 + c.codePointAt(0)) >>> 0,
    0,
  );
  const el = node("div", "cover c" + (n % 6));
  icon(el, ["note", "wave", "mic"][n % 3]);
  return el;
}
function uuid() {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  return Array.from(bytes, (x) => x.toString(16).padStart(2, "0")).join("");
}
function notice(msg) {
  clearTimeout(toastTimer);
  $("toast").textContent = msg;
  $("toast").hidden = false;
  toastTimer = setTimeout(() => ($("toast").hidden = true), 2600);
}
async function call(path, body, signal) {
  const myEpoch = epoch,
    abort = new AbortController();
  const cancel = () => abort.abort();
  signal?.addEventListener("abort", cancel, { once: true });
  const timeout =
    body?.action === "addMany"
      ? 45000
      : path.startsWith("/api/playlists") || path === "/api/mv/check"
        ? 25000
        : 12000;
  const timer = setTimeout(cancel, timeout);
  try {
    const headers = {};
    if (token && path !== "/api/join" && path !== "/api/rooms")
      headers.Authorization = "Bearer " + token;
    if (body) headers["Content-Type"] = "application/json";
    const res = await fetch(path, {
      method: body ? "POST" : "GET",
      headers,
      body: body ? JSON.stringify(body) : undefined,
      cache: "no-store",
      signal: abort.signal,
    });
    const data = await res.json().catch(() => null);
    if (myEpoch !== epoch) throw new Error("会话已变更");
    if (!res.ok || !data) {
      if (res.status === 401 && token && state && path !== "/api/join")
        exitRoom("连接已失效");
      const failure = new Error(data?.error || "请求失败");
      failure.status = res.status;
      throw failure;
    }
    return data;
  } catch (e) {
    if (e.name === "AbortError" && !signal?.aborted)
      throw new Error("连接超时");
    if (e instanceof TypeError) throw new Error("无法连接服务器");
    throw e;
  } finally {
    clearTimeout(timer);
    signal?.removeEventListener("abort", cancel);
  }
}
function changeTab(tab) {
  $("toast").hidden = true;
  if (tab === "remote" && !media.matches) tab = "search";
  $("room").dataset.view = tab;
  $("searchPane").hidden = tab !== "search";
  $("queuePane").hidden = tab !== "queue";
  collection.tab(tab);
  document
    .querySelectorAll("[data-tab]")
    .forEach((b) =>
      b.setAttribute("aria-pressed", String(b.dataset.tab === tab)),
    );
  window.scrollTo(0, 0);
}
if (media.addEventListener)
  media.addEventListener("change", () => changeTab($("room").dataset.view));
else media.addListener(() => changeTab($("room").dataset.view));
function boxes() {
  const field = $("code");
  const digits = field.value.replace(/[^0-9]/g, "").slice(0, 6);
  if (field.value !== digits) field.value = digits;
  Array.from($("boxes").children).forEach((cell, i) => {
    cell.textContent = digits[i] || "";
    cell.classList.toggle("caret", i === Math.min(digits.length, 5));
  });
  $("join").disabled = digits.length !== 6 || field.disabled;
  $("pairError").textContent = "";
}
$("code").addEventListener("input", boxes);
$("code").addEventListener("click", (e) => {
  const f = e.currentTarget;
  f.setSelectionRange(f.value.length, f.value.length);
});
$("code").addEventListener("paste", (e) => {
  const raw = e.clipboardData?.getData("text")?.replace(/\D/g, "");
  if (raw?.length === 6) {
    e.preventDefault();
    $("code").value = raw;
    boxes();
  }
});
// At most one discovery / pairing request can own the entry screen. A new
// hash invitation supersedes both background discovery and an older join.
let discoveryTimer,
  discoveryAbort,
  joinAbort,
  roomChoices = [],
  homeLAN = false,
  manual = false;
let autoAttempt = "",
  pairedAt = 0,
  allowAuto = !readStorage("sessionStorage", optOutKey);

function stopDiscovery() {
  clearTimeout(discoveryTimer);
  discoveryAbort?.abort();
  discoveryAbort = null;
}
function arrangeDiscovery(delay = 4000) {
  clearTimeout(discoveryTimer);
  if (!token && !joinAbort && !document.hidden)
    discoveryTimer = setTimeout(discover, delay);
}
function choiceView() {
  const picking = (homeLAN || roomChoices.length > 0) && !manual;
  $("discoveryTitle").textContent = roomChoices.length
    ? "选择电视"
    : "等待电视上线";
  $("roomChoices").hidden = !picking;
  $("manual").hidden = picking;
  $("showRooms").hidden = !homeLAN && !roomChoices.length;
}
function displayChoices(rooms) {
  if (JSON.stringify(roomChoices) !== JSON.stringify(rooms)) {
    roomChoices = rooms;
    $("roomList").replaceChildren(
      ...rooms.map((room) => {
        const choice = node("button", "room-choice");
        choice.type = "button";
        choice.dataset.roomId = room.id;
        const screen = node("span", "room-screen"),
          arrow = node("span");
        icon(screen, "tv");
        icon(arrow, "arrow");
        choice.append(
          screen,
          node("span", "name", room.name || "星麦电视"),
          arrow,
        );
        return choice;
      }),
    );
  }
  choiceView();
}
async function discover() {
  if (token || joinAbort || discoveryAbort || document.hidden) return;
  const controller = (discoveryAbort = new AbortController());
  try {
    const data = await call("/api/rooms", null, controller.signal);
    if (controller !== discoveryAbort || token || joinAbort) return;
    homeLAN = data.lanJoin === true;
    const rooms =
      data.lanJoin === true && Array.isArray(data.rooms)
        ? data.rooms.filter((r) => r && typeof r.id === "string" && r.id)
        : [];
    // Never steal focus from someone in the middle of entering a code.
    if ($("code").value && !$("manual").hidden) manual = true;
    displayChoices(rooms);
    if (
      !manual &&
      allowAuto &&
      rooms.length === 1 &&
      autoAttempt !== rooms[0].id
    ) {
      autoAttempt = rooms[0].id;
      void join({ roomId: autoAttempt });
    }
  } catch {
    if (controller === discoveryAbort && !token) {
      homeLAN = false;
      displayChoices([]);
    }
  } finally {
    if (discoveryAbort === controller) {
      discoveryAbort = null;
      arrangeDiscovery();
    }
  }
}
$("useCode").onclick = () => {
  manual = true;
  $("pairError").textContent = "";
  choiceView();
  $("code").focus();
};
$("showRooms").onclick = () => {
  manual = false;
  $("code").value = "";
  boxes();
  choiceView();
};
$("roomList").onclick = (e) => {
  const choice = e.target.closest("[data-room-id]");
  if (choice) void join({ roomId: choice.dataset.roomId });
};
$("pairForm").addEventListener("submit", (e) => {
  e.preventDefault();
  if (!$("manual").hidden && /^\d{6}$/.test($("code").value))
    void join({ code: $("code").value });
});
function busyJoining(value) {
  $("pairForm").setAttribute("aria-busy", String(value));
  for (const el of $("pairForm").querySelectorAll("button,input"))
    el.disabled = value;
  $("join").disabled = value || $("code").value.length !== 6;
}
async function join(body, fromHash = false) {
  if (joinAbort || token) return;
  stopDiscovery();
  const controller = (joinAbort = new AbortController());
  busyJoining(true);
  $("pairError").textContent = "";
  try {
    const data = await call("/api/join", body, controller.signal);
    if (controller !== joinAbort) return;
    if (!data.token || typeof data.state?.version !== "number")
      throw new Error("连接失败");
    setToken(data.token);
    openRoom(data.state);
  } catch (e) {
    if (controller !== joinAbort) return;
    $("pairError").textContent = e.message;
    if (fromHash) manual = false;
  } finally {
    if (joinAbort === controller) {
      joinAbort = null;
      busyJoining(false);
      if (!token) {
        if (body.code && !fromHash) {
          $("code").focus();
          $("code").select();
        }
        arrangeDiscovery(fromHash ? 0 : 4000);
      }
    }
  }
}
function openRoom(value) {
  pairedAt = performance.now();
  stopDiscovery();
  $("pair").hidden = true;
  $("room").hidden = false;
  document.body.classList.add("active");
  $("session").hidden = false;
  $("code").value = "";
  boxes();
  changeTab(value.current && value.mode === "library" ? "remote" : "search");
  render(value);
  connect();
  search();
}
function resetRoom() {
  epoch++;
  stopDiscovery();
  joinAbort?.abort();
  joinAbort = null;
  busyJoining(false);
  stopInvite();
  $("inviteDialog").close();
  manual = false;
  displayChoices([]);
  setToken("");
  state = null;
  collection.reset();
  lyricTiming.clear();
  movieTiming.clear();
  clearProbes();
  resetSliders();
  queueKey = currentKey = "";
  activeLine = -2;
  retry = 0;
  pending = new Set();
  clearTimeout(reconnectTimer);
  clearInterval(pollTimer);
  clearTimeout(searchTimer);
  searchAbort?.abort();
  seq++;
  if (socket) {
    socket.onclose = null;
    socket.close();
    socket = null;
  }
  $("query").value = "";
  $("more").hidden = true;
  $("results").replaceChildren();
  $("queued").replaceChildren();
  $("pair").hidden = false;
  $("room").hidden = true;
  $("session").hidden = true;
  document.body.classList.remove("active");
  $("toast").hidden = true;
  $("playbackError").hidden = true;
  $("playbackError").textContent = "";
  $("mvProblem").hidden = true;
  $("mvProblemText").textContent = "";
  $("confirm").returnValue = "";
  $("confirm").close();
  $("code").value = "";
  boxes();
}
function exitRoom(msg = "", deliberate = false) {
  if (deliberate) {
    allowAuto = false;
    writeStorage("sessionStorage", optOutKey, "1");
  } else {
    // Permit silent renewal after a normal session expires. A newly issued
    // token rejected immediately must lead to the picker, never a join loop.
    if (performance.now() - pairedAt > 30000) autoAttempt = "";
    allowAuto = true;
  }
  resetRoom();
  $("pairError").textContent = msg;
  arrangeDiscovery(0);
}
$("disconnect").onclick = () => {
  $("confirm").returnValue = "";
  $("confirm").showModal();
};
$("confirm").onclose = () => {
  if ($("confirm").returnValue === "ok") exitRoom("", true);
};
function canQueue(snapshot = state) {
  return (
    snapshot?.mode === "demo" ||
    (snapshot?.mode === "library" &&
      snapshot.connected === true &&
      snapshot.outputReady === true)
  );
}
function connection() {
  const live = socket?.readyState === 1;
  const library = state?.mode === "library";
  const connected = live && state?.connected;
  const online = $("online");
  const status = state?.sourceStatus?.trim() || "";
  const source = state?.outputReady
    ? status || "就绪"
    : status && status !== "就绪"
      ? status
      : "音源未连接";
  const label = !live
    ? "重连中"
    : !connected
      ? "电视离线"
      : library
        ? source
        : "电视在线";
  if (online.textContent !== label) online.textContent = label;
  online.classList.toggle(
    "ok",
    !!connected &&
      (!library || (canQueue() && !state.playbackError && source === "就绪")),
  );
  online.classList.toggle("source", library);
}
let refreshing = false;
async function resync() {
  if (!token || refreshing) return;
  refreshing = true;
  const generation = epoch;
  try {
    const d = await call("/api/state");
    if (generation === epoch) render(d);
  } catch {
  } finally {
    refreshing = false;
  }
}
function reconnect() {
  if (!token) return;
  connection();
  clearTimeout(reconnectTimer);
  clearInterval(pollTimer);
  pollTimer = setInterval(resync, 2200);
  void resync();
  reconnectTimer = setTimeout(
    connect,
    Math.min(15000, 700 * 2 ** Math.min(retry++, 5)),
  );
}
function connect() {
  if (!token || !state) return;
  clearTimeout(reconnectTimer);
  if (socket) {
    socket.onclose = null;
    socket.close();
  }
  let ws;
  try {
    ws = socket = new WebSocket(
      (location.protocol === "https:" ? "wss:" : "ws:") +
        "//" +
        location.host +
        "/api/events",
    );
  } catch {
    reconnect();
    return;
  }
  connection();
  ws.onopen = () => {
    if (ws === socket) ws.send(JSON.stringify({ token }));
  };
  ws.onmessage = (e) => {
    if (ws !== socket) return;
    try {
      const value = JSON.parse(e.data);
      if (typeof value.version !== "number") return;
      retry = 0;
      clearInterval(pollTimer);
      render(value);
    } catch {}
  };
  ws.onclose = () => {
    if (ws === socket) reconnect();
  };
}
document.addEventListener("visibilitychange", () => {
  if (document.hidden) {
    stopDiscovery();
    stopInvite();
    return;
  }
  if (!token) arrangeDiscovery(0);
  if (state) {
    if (!socket || socket.readyState > 1) connect();
    void resync();
    if ($("inviteDialog").open) void loadInvite();
  }
});
window.addEventListener("online", () => {
  if (state) {
    connect();
    resync();
  } else if (!token) arrangeDiscovery(0);
});
function empty(el, msg, symbol = "note", again = false) {
  const box = node("div", "empty"),
    image = node("span");
  icon(image, symbol);
  box.append(image, node("span", "", msg));
  if (again) {
    const b = node("button", "", "重试");
    b.onclick = () => search();
    box.append(b);
  }
  el.replaceChildren(box);
}
// A metadata check only changes the still-visible row. It must never enqueue
// or persist a media ticket, nor affect a different room after reconnect.
const probes = new Map();
function clearProbes() {
  for (const job of probes.values()) job.abort();
  probes.clear();
}
function audioButton(song) {
  const add = btn("点歌 " + song.title, "add");
  add.dataset.add = song.id;
  add.dataset.usable = song.playable === true ? "1" : "0";
  return add;
}

// Metadata entries describe a video, not a playable recording. Search by
// title only when explicitly requested; never silently queue another version.
function metadataActions(main, song) {
  const reason = song.mvReason?.trim();
  const status = !reason || reason === "暂无片源" ? "仅有资料" : reason;
  const badge = node("button", "tag missing", status);
  badge.type = "button";
  badge.dataset.add = song.id;
  badge.dataset.mv = "true";
  badge.disabled = true;
  badge.title = status;
  main.append(badge);
  if (!song.title?.trim()) return;
  const fallback = node("button", "find-song", "搜歌曲");
  fallback.type = "button";
  fallback.dataset.songMatch = song.id;
  fallback.setAttribute("aria-label", "搜索同名歌曲 " + song.title);
  fallback.onclick = () => {
    const title = song.title.trim();
    const clean = title
      .replace(
        /(?:\s+|[（(【]\s*)(?:官方\s*|正式\s*|Official\s+)?(?:MV|Music Video)\s*[）)】]?$/i,
        "",
      )
      .trim();
    changeTab("search");
    setSearchKind(false);
    $("results").replaceChildren();
    $("query").value = Array.from(clean || title)
      .slice(0, 80)
      .join("");
    void search();
  };
  main.append(fallback);
}
function videoButton(song, alternate) {
  const action = node("button", "mv-choice");
  action.type = "button";
  action.dataset.mvId = song.id;
  action.dataset.name = song.title;
  action.dataset.usable = song.playable === true ? "1" : "0";
  if (alternate) action.classList.add("alternate");
  if (song.mvAvailable === true) {
    action.dataset.add = song.id;
    action.dataset.mv = "true";
  } else action.dataset.mvProbe = song.id;
  action.onclick = (e) => {
    // These buttons change meaning with the live queue. Never let delegated
    // click handlers treat a check or current-track toggle as an enqueue.
    e.stopPropagation();
    if (action.disabled || !token || state?.mode !== "library") return;
    if (action.dataset.mode === "toggle") {
      if (state.current?.id === song.id && state.current.mvAvailable)
        send($("toggleMV"));
    } else if (action.dataset.mode === "probe") void checkMovie(song, action);
    else if (action.dataset.mode === "enqueue") void send(action);
  };
  return action;
}
function showVideoIssue(action, message) {
  action.dataset.mvError = message;
  if (action.getClientRects().length) notice(message);
}
async function checkMovie(song, action) {
  if (probes.has(song.id)) return;
  const job = new AbortController();
  probes.set(song.id, job);
  if (action.dataset.mvError === $("toast").textContent)
    $("toast").hidden = true;
  delete action.dataset.mvError;
  updateAdds();
  try {
    const result = await call(
      "/api/mv/check",
      { id: song.id, requestId: uuid() },
      job.signal,
    );
    if (probes.get(song.id) !== job || !action.isConnected) return;
    if (result.available !== true) {
      showVideoIssue(action, result.reason || "未匹配到可用 MV");
      return;
    }
    delete action.dataset.mvProbe;
    action.dataset.add = song.id;
    action.dataset.mv = "true";
    // On a current track the server must bind the media to this specific
    // entry before a toggle is safe. Wait for the snapshot, not a local flag.
    if (state.current?.id === song.id && !state.current.mvAvailable) {
      await resync();
      if (
        probes.get(song.id) === job &&
        action.isConnected &&
        state?.current?.id === song.id &&
        !state.current.mvAvailable &&
        action.getClientRects().length
      )
        notice("等待电视确认 MV");
    }
  } catch (e) {
    if (probes.get(song.id) === job && action.isConnected)
      showVideoIssue(action, e.message);
  } finally {
    if (probes.get(song.id) === job) {
      probes.delete(song.id);
      updateAdds();
    }
  }
}
function updateVideoChoice(el, ids) {
  const id = el.dataset.mvId;
  const current = state.current?.id === id;
  const waiting = !current && ids.has(id);
  const active = current && state.current.mvAvailable === true;
  const probe = !active && (current || !!el.dataset.mvProbe);
  const checking = probes.has(id);
  const busy =
    checking ||
    pending.has("add:" + id) ||
    (current && pending.has("control:mv:" + state.current.entryId));
  const hidden = waiting && el.classList.contains("alternate");
  if (el.hidden !== hidden) el.hidden = hidden;
  const disabled =
    waiting ||
    busy ||
    collection.adding() ||
    !canQueue() ||
    (!current && el.dataset.usable !== "1");
  if (el.disabled !== disabled) el.disabled = disabled;
  const mode = waiting
    ? "queued"
    : active
      ? "toggle"
      : probe
        ? "probe"
        : "enqueue";
  if (active || waiting) delete el.dataset.mvError;
  const failed = el.dataset.mvError;
  const label = waiting
    ? "已点"
    : checking
      ? "查询中"
      : active
        ? state.mv
          ? "关 MV"
          : "开 MV"
        : probe
          ? failed
            ? "重试"
            : "查 MV"
          : "点 MV";
  if (el.dataset.mode === mode && el.dataset.label === label) return;
  el.dataset.mode = mode;
  el.dataset.label = label;
  el.classList.toggle("mv-probe", mode === "probe");
  el.classList.toggle("mv-enqueue", mode === "enqueue");
  el.setAttribute("aria-busy", String(checking));
  const title =
    mode === "probe"
      ? "查找 MV "
      : mode === "enqueue"
        ? "点播 MV "
        : label + " ";
  el.title = title + el.dataset.name + (failed ? " · " + failed : "");
  el.setAttribute("aria-label", el.title);
  const image = node("span");
  icon(
    image,
    waiting ? "check" : checking ? "restart" : probe ? "probe" : "film",
  );
  el.replaceChildren(image, node("span", "", label));
}
function row(song, index, queued, video = false) {
  const main = node("article", "row"),
    meta = node("div", "meta");
  const title = node("div", "title", song.title);
  title.title = song.title;
  meta.append(title, node("div", "sub", song.artist));
  main.append(cover(song), meta);
  if (state.mode === "library" && song.durationMs > 0) {
    main.append(node("span", "song-duration", stamp(song.durationMs)));
  }
  if (queued) {
    main.dataset.entry = song.entryId;
    if (state.queue.length > 1) {
      const handle = btn("调整顺序 " + song.title, "grip");
      handle.classList.add("drag-handle");
      handle.dataset.move = song.entryId;
      handle.setAttribute("aria-haspopup", "dialog");
      handle.setAttribute("aria-keyshortcuts", "ArrowUp ArrowDown Home End");
      main.prepend(handle);
    }
    const actions = node("div", "actions");
    if (index > 0) {
      const top = btn("置顶 " + song.title, "top");
      top.dataset.action = "top";
      top.dataset.entry = song.entryId;
      actions.append(top);
    }
    const remove = btn("移除 " + song.title, "remove");
    remove.dataset.action = "remove";
    remove.dataset.entry = song.entryId;
    actions.append(remove);
    main.append(actions);
  } else if (state.mode === "catalog") {
    main.append(node("div", "tag", "未授权播放"));
  } else {
    if (state.mode === "demo") {
      const tag = node(
        "div",
        "tag" + (song.backing ? " backing" : ""),
        !song.playable ? "不可播放" : song.backing ? "有伴奏" : "仅原唱",
      );
      main.append(tag);
    }
    if (video) {
      if (song.playable === true && song.mvAvailable === true)
        main.append(videoButton(song, false));
      else metadataActions(main, song);
    } else {
      main.append(audioButton(song));
      if (
        state.mode === "library" &&
        (song.mvAvailable === true || song.mvProbe === true)
      )
        main.append(videoButton(song, true));
    }
  }
  return main;
}
function updateAdds() {
  if (!state) return;
  const ids = new Set(
    [state.current, ...(state.queue || [])]
      .filter(Boolean)
      .map((s) => String(s.id)),
  );
  collection.updateBatch();
  for (const el of document.querySelectorAll("[data-mv-id]"))
    updateVideoChoice(el, ids);
  document
    .querySelectorAll(
      "#results [data-add]:not([data-mv]),#playlistSongs [data-add]:not([data-mv])",
    )
    .forEach((el) => {
      const added = ids.has(el.dataset.add);
      const disabled =
        !canQueue() ||
        collection.adding() ||
        added ||
        el.dataset.usable !== "1" ||
        pending.has("add:" + el.dataset.add);
      if (el.disabled !== disabled) el.disabled = disabled;
      if (el.dataset.added !== String(added)) {
        icon(el, added ? "check" : "add");
        el.dataset.added = String(added);
      }
    });
}
function paginated() {
  return state?.mode === "catalog" || state?.mode === "library";
}
let nextPage = 0;
let mvSearch = false;
function setSearchKind(mv) {
  mvSearch = mv && state?.mode === "library";
  $("songSearch").setAttribute("aria-pressed", String(!mvSearch));
  $("mvSearch").setAttribute("aria-pressed", String(mvSearch));
  $("query").placeholder = mvSearch ? "搜索 MV、歌手" : "搜索歌名、歌手";
  $("query").setAttribute("aria-label", $("query").placeholder);
}
for (const button of [$("songSearch"), $("mvSearch")]) {
  button.onclick = () => {
    if ((button === $("mvSearch")) === mvSearch) return;
    setSearchKind(button === $("mvSearch"));
    $("results").replaceChildren();
    void search();
  };
}
$("more").onclick = () => search(nextPage);
async function search(page = 0) {
  clearTimeout(searchTimer);
  searchAbort?.abort();
  const version = ++seq;
  const video = mvSearch;
  const q = $("query").value.trim();
  $("more").hidden = true;
  $("clear").hidden = !$("query").value;
  $("resultsTitle").textContent = q ? "搜索结果" : "在线曲库";
  if (!token || !state) return;
  const paged = paginated();
  if (paged && !q) {
    $("results").removeAttribute("aria-busy");
    $("resultsTitle").textContent =
      state.mode === "catalog" ? "QQ 音乐" : "在线曲库";
    empty(
      $("results"),
      video ? "搜索 MV" : "搜索歌曲",
      video ? "film" : "search",
    );
    return;
  }
  if (!paged && state.mode !== "demo") {
    $("results").removeAttribute("aria-busy");
    empty($("results"), "QQ 音乐未接入", "note");
    return;
  }
  const local = (searchAbort = new AbortController());
  $("results").setAttribute("aria-busy", "true");
  try {
    const data = await call(
      "/api/search?q=" +
        encodeURIComponent(q) +
        (paged ? "&page=" + page : "") +
        (video ? "&kind=mv" : ""),
      null,
      local.signal,
    );
    if (version !== seq) return;
    if (!data.songs.length && page === 0)
      empty($("results"), video ? "未找到 MV" : "未找到歌曲", "search");
    else {
      const nodes = data.songs.map((song, i) => row(song, i, false, video));
      if (page === 0) $("results").replaceChildren(...nodes);
      else $("results").append(...nodes);
      nextPage = page + 1;
      $("more").hidden = !(paged && data.hasMore && data.songs.length);
      updateAdds();
    }
  } catch (e) {
    if (version === seq && token) {
      if (page === 0) empty($("results"), e.message, "search", true);
      else {
        $("more").hidden = false;
        notice(e.message);
      }
    }
  } finally {
    if (version === seq) $("results").removeAttribute("aria-busy");
  }
}
function typeSearch(e) {
  $("clear").hidden = !$("query").value;
  clearTimeout(searchTimer);
  searchAbort?.abort();
  seq++;
  $("more").hidden = true;
  if (e.isComposing) return;
  if (paginated() && $("query").value.trim())
    searchTimer = setTimeout(search, 240);
  else search();
}
$("query").addEventListener("input", typeSearch);
$("query").addEventListener("compositionend", () => typeSearch({}));
$("finder").onsubmit = (e) => {
  e.preventDefault();
  $("query").blur();
  search();
};
$("clear").onclick = () => {
  $("query").value = "";
  search();
  $("query").focus();
};
function stamp(ms) {
  const t = Math.max(0, Math.floor(ms / 1000));
  return Math.floor(t / 60) + ":" + String(t % 60).padStart(2, "0");
}
// Sliders preview values locally. Only the final seek is sent; volume changes
// coalesce to the last requested value while a room command is in flight.
const seek = $("seek"),
  volume = $("volume");
let lastAudible = 100;
const ranges = new Map(
  [seek, volume].map((el) => [
    el,
    { drag: null, next: null, flight: null, timer: null },
  ]),
);
function resetSliders() {
  lastAudible = 100;
  for (const range of ranges.values()) {
    clearTimeout(range.timer);
    range.drag = range.next = range.flight = range.timer = null;
  }
  $("timebar").classList.remove("scrubbing");
}
function identity() {
  return JSON.stringify([epoch, state?.instance, state?.current?.entryId]);
}
function setRange(el, v) {
  const value = Math.max(0, Math.min(Number(el.max), Math.round(v)));
  if (el.valueAsNumber !== value) el.valueAsNumber = value;
  const fill = ((100 * value) / el.max).toFixed(2) + "%";
  if (el.style.getPropertyValue("--fill") !== fill)
    el.style.setProperty("--fill", fill);
}
function showVolume(value) {
  const v = Math.min(100, Math.max(0, Math.round(value))),
    muted = v === 0;
  if (!muted) lastAudible = v;
  setRange(volume, v);
  if ($("volumeText").textContent !== v + "%")
    $("volumeText").textContent = v + "%";
  if ($("mute").getAttribute("aria-pressed") !== String(muted)) {
    const label = muted ? "取消静音" : "静音";
    $("mute").setAttribute("aria-label", label);
    $("mute").setAttribute("aria-pressed", String(muted));
    $("mute").title = label;
    icon($("mute"), muted ? "silent" : "sound");
  }
}
function showTime(value) {
  const text = stamp(value);
  if (!seek.hidden) {
    setRange(seek, value);
    if (seek.getAttribute("aria-valuetext") !== text)
      seek.setAttribute("aria-valuetext", text);
  }
  if (!$("progress").hidden && $("progress").value !== value)
    $("progress").value = value;
  if ($("time").textContent !== text) $("time").textContent = text;
}
function previewing(el) {
  const r = ranges.get(el);
  return [r.drag, r.next, r.flight].some((edit) => edit?.target === identity());
}
function restoreRange(el) {
  if (!state || previewing(el)) return;
  if (el === volume) showVolume(state.volume ?? 100);
  else clock();
}
async function flushRange(el) {
  const r = ranges.get(el);
  if (r.flight || r.timer || !r.next) return;
  const edit = r.next;
  r.next = null;
  if (el.disabled || edit.target !== identity()) return restoreRange(el);
  r.flight = edit;
  const body =
    el === volume
      ? { action: "volume", volume: edit.value }
      : { action: "seek", positionMs: edit.value };
  try {
    await postCommand({ ...body, entryId: state.current?.entryId || "" });
  } finally {
    if (r.flight === edit) {
      r.flight = null;
      if (r.next) void flushRange(el);
      else restoreRange(el);
    }
  }
}
function scheduleRange(el, value, finish) {
  const r = ranges.get(el);
  if (el.disabled) return;
  if (!r.flight || r.flight.value !== value || r.flight.target !== identity())
    r.next = { target: identity(), value };
  else r.next = null;
  if (finish) {
    clearTimeout(r.timer);
    r.timer = null;
    void flushRange(el);
  } else if (!r.timer) {
    r.timer = setTimeout(() => {
      r.timer = null;
      void flushRange(el);
    }, 140);
  }
}
for (const [el, r] of ranges) {
  const begin = () => {
    r.drag = { target: identity() };
  };
  const cancel = () => {
    r.drag = null;
    if (el === seek) $("timebar").classList.remove("scrubbing");
    restoreRange(el);
  };
  el.addEventListener("pointerdown", begin);
  el.addEventListener("pointercancel", cancel);
  el.addEventListener("blur", cancel);
  el.addEventListener("pointerup", () => {
    const drag = r.drag;
    // A native change follows pointerup. A plain tap may have no change.
    setTimeout(() => {
      if (r.drag === drag) cancel();
    }, 0);
  });
  el.addEventListener("input", () => {
    if (!r.drag) begin();
    if (el.disabled || r.drag.target !== identity()) return restoreRange(el);
    if (el === volume) {
      showVolume(el.valueAsNumber);
      scheduleRange(el, el.valueAsNumber, false);
    } else {
      $("timebar").classList.add("scrubbing");
      showTime(el.valueAsNumber);
    }
  });
  el.addEventListener("change", () => {
    // A command started on the old entry cannot seek the following song.
    if (!el.disabled && r.drag?.target === identity())
      scheduleRange(el, el.valueAsNumber, true);
    cancel();
  });
}
$("mute").onclick = () => {
  const value = volume.valueAsNumber === 0 ? lastAudible : 0;
  showVolume(value);
  scheduleRange(volume, value, true);
};
$("findBacking").onclick = () => {
  if (state?.mode !== "library" || !state.current) return;
  const title = state.current.title.trim();
  // Remove version labels, keeping meaningful parenthesized title text intact.
  const suffix =
    /(?:[（(【\[]([^()（）【】\[\]]+)[）)】\]]|\s+[-–—]\s+([^-–—]+))$/;
  let base = title;
  while (base) {
    const part = suffix.exec(base);
    if (
      !part ||
      !/(?:\blive\b|版|伴奏|remix|原唱|现场|cover|acoustic|instrumental|karaoke)/i.test(
        part[1] || part[2],
      )
    )
      break;
    base = base.slice(0, part.index).trim();
  }
  changeTab("search");
  setSearchKind(false);
  $("query").value =
    Array.from(base.replace(/\s*伴奏$/, "") || title)
      .slice(0, 77)
      .join("") + " 伴奏";
  void search();
};
// The server owns both clocks. Send the newest absolute value in order, scoped
// to a single entry and resource. A stale reply can never commit a queued tap
// to the next song or a different MV.
const lyricDialog = $("lyricDialog");
function makeTimingControl(prefix, limit, isActive, base, resource) {
  const el = (name) => $(prefix + name);
  const dialog = el("Dialog"),
    opener = el("Sync"),
    error = el("Error");
  const action = prefix + "Offset",
    field = action + "Ms";
  const targetKey = () => JSON.stringify([identity(), resource()]);
  const buttons = [
    [el("Earlier"), 100],
    [el("Later"), -100],
    [el("Reset"), 0],
  ];
  if (prefix === "mv")
    buttons.push([el("EarlierSecond"), 1000], [el("LaterSecond"), -1000]);
  let pendingEdit = null,
    target = "";
  function clear() {
    pendingEdit = null;
    target = "";
    if (dialog.open) dialog.close();
    opener.hidden = true;
    if (prefix === "lyric") $("lyricPreview").textContent = "";
    error.hidden = true;
  }
  function currentValue() {
    return pendingEdit?.value ?? state?.[field] ?? base();
  }
  function renderTiming() {
    const valid =
      state?.mode === "library" && state.current?.entryId && isActive();
    if (target && (!valid || target !== targetKey())) clear();
    if (!valid) return;
    target = targetKey();
    const enabled = canQueue();
    if (!enabled) pendingEdit = null;
    const offset = currentValue();
    const seconds = (Math.abs(offset) / 1000).toFixed(
      offset % 100 === 0 ? 1 : 3,
    );
    const value =
      (offset > 0 ? "提前 " : offset < 0 ? "延后 " : "") + seconds + " 秒";
    opener.hidden = false;
    opener.disabled = !enabled;
    opener.classList.toggle("adjusted", offset !== base());
    opener.title = opener.textContent.trim() + " · " + value;
    if (el("Value").textContent !== value) el("Value").textContent = value;
    for (const [button, delta] of buttons) {
      button.disabled =
        !enabled ||
        (delta > 0
          ? offset >= limit
          : delta < 0
            ? offset <= -limit
            : offset === base());
    }
  }
  async function sendOffset(edit) {
    while (pendingEdit === edit && target === targetKey() && canQueue()) {
      const sent = edit.value;
      const ok = await postCommand({
        action,
        [field]: sent,
        entryId: edit.entryId,
      });
      if (pendingEdit !== edit) return;
      if (edit.value !== sent) continue;
      pendingEdit = null;
      if (!ok && dialog.open) {
        error.textContent = "调整失败，请重试";
        error.hidden = false;
      }
      renderTiming();
    }
  }
  function adjust(delta) {
    if (!dialog.open || target !== targetKey() || !canQueue()) return;
    // A local MV can have a precise nonstandard initial offset. Only reset
    // restores that exact value; a manual step is always quantized to 100 ms.
    const value =
      delta === 0
        ? base()
        : Math.max(
            -limit,
            Math.min(limit, Math.round((currentValue() + delta) / 100) * 100),
          );
    if (value === currentValue()) return;
    error.hidden = true;
    if (pendingEdit) pendingEdit.value = value;
    else {
      pendingEdit = { value, entryId: state.current.entryId };
      void sendOffset(pendingEdit);
    }
    renderTiming();
  }
  opener.onclick = () => {
    if (!target || !canQueue()) return;
    error.hidden = true;
    if (prefix === "lyric")
      $("lyricPreview").textContent =
        $("line").textContent || $("nextLine").textContent;
    dialog.showModal();
  };
  el("Close").onclick = () => dialog.close();
  for (const [button, delta] of buttons) button.onclick = () => adjust(delta);
  return { clear, render: renderTiming };
}
const lyricTiming = makeTimingControl(
  "lyric",
  3000,
  () => state.lyrics?.length,
  () => 0,
  () => null,
);
const movieTiming = makeTimingControl(
  "mv",
  30000,
  () => !!state.mv,
  () => state.mvBaseOffsetMs ?? 0,
  () => state.mv,
);
function clock() {
  if (!state?.current || document.hidden || $("timebar").hidden) return;
  const stopped =
    state.paused ||
    !state.connected ||
    (state.mode === "library" &&
      (!state.outputReady ||
        state.playbackError ||
        /缓冲|连接中|未连接/.test(state.sourceStatus || "")));
  const time = Math.min(
    state.current.durationMs || Infinity,
    anchor + (stopped ? 0 : performance.now() - snapshotTime),
  );
  if (!previewing(seek)) showTime(time);
  const lyrics = state.lyrics || [];
  let i = -1;
  while (i + 1 < lyrics.length && lyrics[i + 1].atMs <= time) i++;
  if (i === activeLine) return;
  activeLine = i;
  $("line").textContent = lyrics[i]?.text || "";
  $("nextLine").textContent = lyrics[i + 1]?.text || "";
  if (lyricDialog.open)
    $("lyricPreview").textContent =
      $("line").textContent || $("nextLine").textContent;
}
setInterval(clock, 250);
function render(d) {
  if (
    !token ||
    !d ||
    typeof d.version !== "number" ||
    (state && d.version < state.version)
  )
    return;
  const prev = state;
  state = d;
  const name = d.roomName?.trim() || "";
  for (const el of [$("roomName"), $("inviteRoom")]) {
    if (el.textContent !== name) el.textContent = name;
    if (el.hidden !== !name) el.hidden = !name;
  }
  $("invite").disabled = !d.connected;
  if (!d.connected && $("inviteDialog").open) $("inviteDialog").close();
  const library = d.mode === "library";
  const demo = d.mode === "demo";
  const catalog = d.mode === "catalog";
  const available = library || demo || catalog;
  const error = library ? d.playbackError || "" : "";
  const sourceChanged =
    prev?.mode !== d.mode ||
    (library && prev?.providerLabel !== d.providerLabel);
  if (sourceChanged) {
    clearProbes();
    $("searchKind").hidden = !library;
    setSearchKind(false);
    collection.source(library && d.providerLabel?.trim() === "QQ 音乐");
    if ($("playlistTab").hidden && $("room").dataset.view === "playlists")
      changeTab("search");
    $("mode").textContent = library
      ? d.providerLabel?.trim() || "音乐资料库"
      : demo
        ? "静音演示"
        : catalog
          ? "QQ 音乐 · 仅搜索"
          : "QQ 音乐未接入";
    $("query").disabled = $("searchButton").disabled = !available;
  }
  if ($("playbackError").textContent !== error) {
    $("playbackError").textContent = error;
    $("playbackError").hidden = !error;
  }
  connection();
  const current = library || demo ? d.current : null;
  const key = JSON.stringify([current, d.instance, d.mode]);
  const queue = library || demo ? d.queue || [] : [],
    qkey = JSON.stringify([queue, d.mode]);
  const queueChanged = qkey !== queueKey,
    trackChanged = key !== currentKey;
  if (queueChanged) {
    collection.cancelMove();
    queueKey = qkey;
    $("count").textContent = queue.length;
    if (queue.length)
      $("queued").replaceChildren(...queue.map((s, i) => row(s, i, true)));
    else empty($("queued"), "还没有待唱歌曲", "queue");
  }
  if (
    trackChanged ||
    JSON.stringify(prev?.lyrics) !== JSON.stringify(d.lyrics)
  ) {
    activeLine = -2;
    $("lyrics").hidden = !(current && d.lyrics?.length);
  }
  if (trackChanged) {
    currentKey = key;
    $("currentTitle").textContent =
      current?.title ||
      (catalog ? "未授权播放" : !available ? "音源未连接" : "等待点歌");
    $("currentTitle").title = current?.title || "";
    $("currentArtist").textContent = current?.artist || "";
    $("miniTitle").textContent = current?.title || "";
    $("room").classList.toggle("has-current", !!current);
    $("mini").hidden = $("timebar").hidden = !current;
    $("art").classList.toggle("playing", !!current);
    $("art").replaceChildren();
    $("miniArt").replaceChildren();
    if (current) {
      $("art").append(cover(current));
      $("miniArt").append(cover(current));
    }
  }
  lyricTiming.render();
  movieTiming.render();
  const mvIssue = library && current ? d.mvStatus?.trim() || "" : "";
  if (
    prev?.mvStatus &&
    $("toast").textContent === prev.mvStatus &&
    (!mvIssue || prev.current?.entryId !== current?.entryId)
  ) {
    clearTimeout(toastTimer);
    $("toast").hidden = true;
    $("toast").textContent = "";
  }
  $("mvProblem").hidden = !mvIssue;
  const problem = mvIssue ? current.title + " · " + mvIssue : "";
  if ($("mvProblemText").textContent !== problem)
    $("mvProblemText").textContent = problem;
  if (
    mvIssue &&
    (mvIssue !== prev?.mvStatus || prev?.current?.entryId !== current?.entryId)
  ) {
    // Keep one error visible. Only use a toast if the banner is off screen.
    const area = $("mvProblem").getBoundingClientRect();
    if (area.bottom <= 0 || area.top >= innerHeight) notice(mvIssue);
    else {
      clearTimeout(toastTimer);
      $("toast").hidden = true;
    }
  }
  $("mvReturn").hidden = !(mvIssue && d.mv && current?.mvAvailable);
  const live = d.connected && canQueue(d);
  const videoToggle = $("toggleMV"),
    canMV = library && current?.mvAvailable === true;
  videoToggle.hidden = !canMV;
  videoToggle.disabled =
    !canMV || !live || pending.has("control:mv:" + current?.entryId);
  $("mvReturn").disabled = videoToggle.disabled;
  const on = canMV && !!d.mv;
  const mvLabel = on
    ? mvIssue
      ? "关闭 MV"
      : d.mvOnline
        ? d.mvReady === false
          ? "连接中"
          : "在线 MV"
        : "MV 已开"
    : "开 MV";
  if ($("mvLabel").textContent !== mvLabel) $("mvLabel").textContent = mvLabel;
  if (videoToggle.getAttribute("aria-pressed") !== String(on)) {
    videoToggle.setAttribute("aria-pressed", String(on));
    videoToggle.setAttribute("aria-label", on ? "关闭 MV" : "开启 MV");
    videoToggle.title = on ? "关闭 MV" : "开启 MV";
  }
  const duration = current?.durationMs || 0;
  const seekable = d.canSeek === true && duration > 0;
  seek.hidden = !seekable;
  seek.disabled = !seekable || !live;
  seek.max = duration || 1;
  $("duration").hidden = !duration;
  const length = duration ? stamp(duration) : "";
  if ($("duration").textContent !== length) $("duration").textContent = length;
  $("progress").hidden = seekable || !duration;
  $("progress").max = duration || 1;
  $("volumeRow").hidden = !library;
  volume.disabled = $("mute").disabled = !library || !live;
  if (library) restoreRange(volume);
  if (trackChanged) $("timebar").classList.remove("scrubbing");
  anchor = Math.max(0, d.positionMs || 0);
  snapshotTime = performance.now();
  clock();
  const readinessChanged =
    prev?.connected !== d.connected || canQueue(prev) !== canQueue(d);
  if (trackChanged || readinessChanged || queueChanged || prev?.mv !== d.mv)
    updateAdds();
  // A running clock, heartbeat or other add request should never rebuild the search list.
  if (prev && sourceChanged) {
    $("results").replaceChildren();
    search();
  }
  if (
    !trackChanged &&
    !readinessChanged &&
    prev?.paused === d.paused &&
    prev?.vocal === d.vocal &&
    prev?.hasPrevious === d.hasPrevious &&
    prev?.canReduce === d.canReduce
  )
    return;
  for (const b of [$("pause"), $("miniPause")]) {
    const action = d.paused ? "resume" : "pause";
    if (b.dataset.action !== action) {
      b.dataset.action = action;
      icon(b, action);
      b.setAttribute("aria-label", d.paused ? "继续" : "暂停");
    }
  }
  const backing = demo && current?.backing === true;
  const reduction = library && d.canReduce === true && !!current;
  const original = d.vocal !== false;
  const alternative = backing ? "伴奏" : "消人声";
  $("songTools").hidden = !current;
  $("vocal").hidden = !backing && !reduction;
  $("track").textContent = original ? "原唱" : alternative;
  const variant = original ? "切换到" + alternative : "切换到原唱";
  $("vocal").setAttribute("aria-label", variant);
  $("vocal").title = variant;
  $("vocal").setAttribute("aria-pressed", String(!original));
  icon($("vocalIcon"), original || backing ? "mic" : "reduced");
  $("findBacking").hidden = !library || !current?.title?.trim();
  $("previous").disabled = !live || !current || d.hasPrevious !== true;
  $("vocal").disabled = !live || (!backing && !reduction);
  $("restart").disabled = !live || !current;
  for (const btn of [
    $("pause"),
    $("next"),
    ...document.querySelectorAll("#mini [data-action]"),
  ])
    btn.disabled = !live || !current;
}
async function postCommand(payload) {
  const before = epoch;
  try {
    const d = await call(payload.id ? "/api/queue" : "/api/control", {
      ...payload,
      requestId: uuid(),
    });
    if (before !== epoch) return;
    const previousIssue = state?.mvStatus;
    render(d);
    // A current-track failure is not an error for a later enqueue.
    if (payload.mv && state?.mvStatus && state.mvStatus !== previousIssue)
      return true;
    if (payload.id) notice("已点歌");
    else if (payload.action === "top") notice("已置顶");
    else if (payload.action === "remove") notice("已移除");
    else if (payload.action === "addMany") notice("已加入待唱列表");
    else if (payload.action === "move") notice("已调整顺序");
    return true;
  } catch (e) {
    if (before === epoch) {
      notice(e.message);
      void resync();
    }
  }
}
async function send(btn) {
  if (
    !token ||
    !state ||
    btn.disabled ||
    (state.mode !== "demo" && state.mode !== "library")
  )
    return;
  const kind = btn.dataset.action,
    id = btn.dataset.add,
    entryId = btn.dataset.entry || state.current?.entryId;
  if (!id && !entryId) return;
  if (id && (!canQueue() || btn.dataset.usable !== "1")) return;
  const key = id ? "add:" + id : "control:" + kind + ":" + entryId;
  if (pending.has(key)) return;
  pending.add(key);
  const myEpoch = epoch;
  if (kind === "mv") {
    $("toggleMV").disabled = $("mvReturn").disabled = true;
  }
  if (id || kind === "mv") updateAdds();
  try {
    const payload = id ? { id } : { action: kind, entryId: entryId || "" };
    if (id && btn.dataset.mv === "true") payload.mv = true;
    if (kind === "vocal") payload.vocal = state.vocal === false;
    await postCommand(payload);
  } finally {
    if (myEpoch === epoch) {
      pending.delete(key);
      if (kind === "mv" && state?.current?.entryId === entryId) {
        $("toggleMV").disabled = $("mvReturn").disabled =
          !canQueue() || !state.current.mvAvailable;
      }
      updateAdds();
    }
  }
}
$("mvReturn").onclick = () => {
  if (state?.mv && state.current?.mvAvailable) void send($("toggleMV"));
};
$("room").onclick = (e) => {
  const el = e.target.closest("button");
  if (!el) return;
  if (el.dataset.tab) changeTab(el.dataset.tab);
  if (el.id === "miniInfo") changeTab("remote");
  if (el.dataset.add || el.dataset.action) send(el);
};
// Invitation images are never requested by token URL or cached in storage.
let qrTimer, qrAbort, qrURL;
function stopInvite() {
  clearTimeout(qrTimer);
  qrAbort?.abort();
  qrAbort = null;
  $("inviteQR").hidden = true;
  $("inviteQR").removeAttribute("src");
  if (qrURL) URL.revokeObjectURL(qrURL);
  qrURL = "";
}
async function loadInvite() {
  stopInvite();
  if (!token || !state?.connected || !$("inviteDialog").open || document.hidden)
    return;
  const controller = (qrAbort = new AbortController());
  const status = $("qrState");
  status.hidden = false;
  status.textContent = "加载中";
  const deadline = setTimeout(() => controller.abort(), 8000);
  try {
    const response = await fetch("/api/room/qr", {
      headers: { Authorization: "Bearer " + token },
      signal: controller.signal,
      cache: "no-store",
    });
    if (controller !== qrAbort) return;
    if (response.status === 401) {
      exitRoom("连接已失效");
      return;
    }
    if (
      !response.ok ||
      !response.headers.get("Content-Type")?.startsWith("image/png")
    )
      throw Error();
    const ttl = Number(response.headers.get("X-Expires-In") ?? 30);
    const blob = await response.blob();
    if (controller !== qrAbort) return;
    const img = $("inviteQR");
    img.src = qrURL = URL.createObjectURL(blob);
    await img.decode();
    if (controller !== qrAbort) return;
    img.hidden = false;
    status.hidden = true;
    qrTimer = setTimeout(
      loadInvite,
      Number.isFinite(ttl) ? Math.max(1, Math.min(ttl, 600)) * 1000 : 30000,
    );
  } catch {
    if (controller !== qrAbort) return;
    status.textContent = "二维码暂不可用";
    qrTimer = setTimeout(loadInvite, 5000);
  } finally {
    clearTimeout(deadline);
  }
}
$("invite").onclick = () => {
  $("inviteDialog").showModal();
  void loadInvite();
};
$("closeInvite").onclick = () => $("inviteDialog").close();
$("inviteDialog").onclose = stopInvite;
window.addEventListener("pagehide", stopInvite);
function acceptHash() {
  const code = new URLSearchParams(location.hash.slice(1)).get("join");
  if (!code || !/^\d{6}$/.test(code)) return false;
  history.replaceState(null, "", location.pathname + location.search);
  resetRoom();
  allowAuto = true;
  autoAttempt = "";
  void join({ code }, true);
  return true;
}
window.addEventListener("hashchange", acceptHash);
async function start() {
  boxes();
  fetch("/api/health", { cache: "no-store" })
    .then((res) => res.json())
    .then((info) => {
      $("demoLink").hidden = info.demo === false;
      $("apkLink").hidden = info.apk === false;
    })
    .catch(() => {});
  if (acceptHash()) return;
  const saved =
    allowAuto &&
    (readStorage("sessionStorage", storage) ||
      readStorage("localStorage", storage));
  if (saved) {
    token = saved;
    const generation = epoch;
    busyJoining(true);
    try {
      const restored = await call("/api/state");
      if (generation !== epoch) return;
      if (restored.connected && typeof restored.version === "number") {
        setToken(saved);
        openRoom(restored);
        return;
      }
      setToken("");
    } catch (error) {
      if (generation !== epoch) return;
      // Network loss during startup must not erase a still valid pairing.
      if (error.status === 401 || error.status === 403) setToken("");
      else token = "";
    } finally {
      if (generation === epoch) busyJoining(false);
    }
  }
  void discover();
}
const collection = createCollection({
  $,
  icon,
  node,
  call,
  row,
  postCommand,
  updateAdds,
  canQueue,
  notice,
  uuid,
  snapshot: () => state,
  isPending: (id) => pending.has("add:" + id),
});
start();

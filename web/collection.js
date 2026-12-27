"use strict";

// The controller owns the live room. This view keeps only the pages visited
// in the current room; a room/source change drops the entire collection.
function createCollection({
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
  snapshot,
  isPending,
}) {
  const list = $("playlistList"),
    songs = $("playlistSongs"),
    more = $("playlistMore"),
    status = $("playlistStatus"),
    queued = $("queued");
  const newPage = () => ({ items: [], page: 0, more: true });
  let catalog = newPage(),
    detail = null,
    loading = null,
    batching = false,
    generation = 0,
    retry = false;
  let drag = null,
    moveTarget = "",
    moving = false,
    suppressClick = null,
    scrollFrame = 0;
  const available = () => !$("playlistTab").hidden;
  const view = () => detail || catalog;

  function setStatus(text = "", error = false) {
    status.textContent = text;
    status.hidden = !text;
    status.classList.toggle("failed", error);
  }
  function buttons() {
    const busy = !!loading || batching;
    $("refreshPlaylists").disabled = busy;
    $("refreshSongs").disabled = busy;
    $("refreshPlaylists").setAttribute(
      "aria-busy",
      String(!!loading && !detail),
    );
    $("refreshSongs").setAttribute("aria-busy", String(!!loading && !!detail));
    more.hidden = busy || (!retry && !view().more);
    more.textContent = retry ? "重试" : "加载更多";
    $("playlistBack").disabled = batching;
    updateBatch();
  }
  function reset() {
    generation++;
    cancelMove();
    moving = false;
    loading?.abort();
    loading = null;
    catalog = newPage();
    detail = null;
    batching = retry = false;
    list.replaceChildren();
    songs.replaceChildren();
    $("playlistName").textContent = "";
    $("playlistName").title = "";
    $("moveTitle").textContent = "";
    $("slot").replaceChildren();
    $("playlistDetail").hidden = true;
    $("playlistOverview").hidden = false;
    setStatus();
    buttons();
  }
  function source(enabled) {
    reset();
    $("playlistTab").hidden = !enabled;
    if (enabled && !$("playlistPane").hidden) void load();
  }
  function tab(name) {
    if (name !== "queue") cancelMove();
    const pane = $("playlistPane"),
      wasOpen = !pane.hidden;
    pane.hidden = name !== "playlists" || !available();
    if (batching) return;
    if (wasOpen && pane.hidden) {
      loading?.abort();
      loading = null;
      setStatus();
      buttons();
    }
    if (!wasOpen && !pane.hidden) {
      changeDetail(null);
      void load({ replace: true });
    }
  }
  function card(item, index) {
    const el = node("button", "playlist-card");
    el.type = "button";
    el.dataset.playlist = item.id;
    const favorite = /我喜欢|我的最爱|收藏的歌曲/.test(item.title);
    const art = node(
      "span",
      "album-art " + (favorite ? "favorite" : "palette-" + (index % 5)),
    );
    const graphic = node("span");
    icon(graphic, favorite ? "heart" : ["note", "wave", "mic"][index % 3]);
    art.append(graphic);
    el.append(art, node("span", "playlist-title", item.title));
    el.title = item.title;
    el.onclick = () => open(item);
    return el;
  }
  function changeDetail(value) {
    if (batching) return;
    loading?.abort();
    loading = null;
    retry = false;
    detail = value;
    songs.replaceChildren();
    $("playlistDetail").hidden = !value;
    $("playlistOverview").hidden = !!value;
    $("playlistName").textContent = value?.title || "";
    $("playlistName").title = value?.title || "";
    setStatus();
    buttons();
    window.scrollTo(0, 0);
  }
  function open(item) {
    if (batching) return;
    changeDetail({ ...newPage(), id: item.id, title: item.title });
    void load();
    $("playlistBack").focus({ preventScroll: true });
  }
  $("playlistBack").onclick = () => {
    const id = detail?.id;
    changeDetail(null);
    [...list.children].find((item) => item.dataset.playlist === id)?.focus();
  };
  $("refreshPlaylists").onclick = () => {
    if (loading || batching) return;
    void load({ replace: true, sync: true });
  };
  $("refreshSongs").onclick = () => {
    if (!loading && !batching && detail)
      void load({ replace: true, refresh: true });
  };
  more.onclick = () => load();
  function delay(signal) {
    return new Promise((resolve, reject) => {
      const end = setTimeout(() => {
        signal.removeEventListener("abort", abort);
        resolve();
      }, 2000);
      function abort() {
        clearTimeout(end);
        reject(signal.reason);
      }
      if (signal.aborted) abort();
      else signal.addEventListener("abort", abort, { once: true });
    });
  }
  async function load({ replace = false, sync = false, refresh = false } = {}) {
    const current = view();
    if (loading || !available() || (!replace && !retry && !current.more))
      return false;
    const controller = (loading = new AbortController());
    const query = new URLSearchParams();
    if (detail) query.set("id", detail.id);
    const pageNumber = replace ? 0 : current.page;
    if (detail || pageNumber) query.set("page", pageNumber);
    if (refresh) query.set("refresh", "1");
    const endpoint = "/api/playlists" + (query.toString() ? "?" + query : "");
    const timeout = setTimeout(() => controller.abort(), 30000);
    setStatus(sync ? "同步中" : refresh ? "刷新中" : "加载中");
    buttons();
    retry = false;
    try {
      let data = await call(
        endpoint,
        sync ? { action: "sync", requestId: uuid() } : null,
        controller.signal,
      );
      while (
        !detail &&
        (data.syncing === true || (sync && !Array.isArray(data.playlists)))
      ) {
        if (loading !== controller || view() !== current) return false;
        setStatus("同步中");
        await delay(controller.signal);
        if (loading !== controller || controller.signal.aborted) return false;
        data = await call(endpoint, null, controller.signal);
        sync = false;
      }
      if (loading !== controller || view() !== current) return false;
      const page = detail ? data.songs : data.playlists;
      if (!Array.isArray(page)) throw Error("歌单暂不可用");
      if (replace) current.items = [];
      const seen = new Set(current.items.map((item) => item.id));
      const fresh = page.filter((item) => {
        if (!item?.id || seen.has(item.id)) return false;
        seen.add(item.id);
        return true;
      });
      const root = detail ? songs : list;
      const rows = fresh.map((item, i) =>
        detail
          ? row(item, current.items.length + i, false)
          : card(item, current.items.length + i),
      );
      current.items.push(...fresh);
      current.more = !!data.hasMore && page.length > 0;
      current.page = pageNumber + 1;
      if (replace) root.replaceChildren(...rows);
      else root.append(...rows);
      setStatus(current.items.length ? "" : detail ? "歌单为空" : "暂无歌单");
      if (detail) updateAdds();
      return true;
    } catch (e) {
      if (controller === loading) {
        retry = !replace || !current.page;
        setStatus(controller.signal.aborted ? "刷新超时" : e.message, true);
      }
      return false;
    } finally {
      clearTimeout(timeout);
      if (controller === loading) {
        loading = null;
        buttons();
      }
    }
  }
  const capacity = () => Math.max(0, 100 - (snapshot()?.queue?.length || 0));
  function candidates() {
    const s = snapshot();
    const taken = new Set(
      [s?.current, ...(s?.queue || [])].filter(Boolean).map((item) => item.id),
    );
    return (detail?.items || [])
      .filter(
        (item) =>
          item.playable === true && !taken.has(item.id) && !isPending(item.id),
      )
      .map((item) => item.id);
  }
  function updateBatch() {
    if (!detail) return;
    const roomLeft = capacity(),
      count = candidates().length;
    $("addMany").disabled =
      !!loading ||
      batching ||
      !canQueue() ||
      !roomLeft ||
      (!count && !detail.more);
    const label = batching
      ? "添加中"
      : !roomLeft
        ? "已点满"
        : detail.more
          ? "最多点 " + roomLeft + " 首"
          : count
            ? "点 " + Math.min(count, roomLeft) + " 首"
            : "全部点歌";
    if ($("batchLabel").textContent !== label)
      $("batchLabel").textContent = label;
  }
  $("addMany").onclick = async () => {
    if (!detail || $("addMany").disabled || !canQueue()) return;
    const current = detail,
      limit = capacity();
    batching = true;
    updateAdds();
    buttons();
    try {
      // Automatic reads are bounded even if a faulty upstream repeats a page.
      // A partial network failure must not silently enqueue an incomplete list.
      for (
        let i = 0;
        i < 12 &&
        current.more &&
        candidates().length < Math.min(limit, capacity());
        i++
      ) {
        if (!(await load()) || current !== detail || !canQueue()) return;
      }
      if (current !== detail || !canQueue()) return;
      const ids = candidates().slice(0, Math.min(limit, capacity()));
      if (!ids.length) {
        notice("没有可添加的歌曲");
        return;
      }
      await postCommand({ action: "addMany", ids });
    } finally {
      if (current === detail) {
        batching = false;
        updateAdds();
        buttons();
      }
    }
  };

  // Drag, keyboard and the position picker all send the same destination ID.
  // Numeric indexes are only meaningful for the local snapshot during a drag.
  function entries() {
    return snapshot()?.queue || [];
  }
  const handles = () => [...queued.querySelectorAll("[data-move]")];
  async function move(entryId, targetId, focus) {
    if (moving || entryId === targetId || !entryId || !targetId) return;
    if (
      ![entryId, targetId].every((id) =>
        entries().some((song) => song.entryId === id),
      )
    )
      return;
    moving = true;
    const room = generation;
    try {
      await postCommand({ action: "move", entryId, targetId });
      if (focus && room === generation && !$("queuePane").hidden)
        handles()
          .find((btn) => btn.dataset.move === entryId)
          ?.focus();
    } finally {
      if (room === generation) moving = false;
    }
  }
  function showSlots(id) {
    const items = entries(),
      current = items.find((item) => item.entryId === id);
    if (!current || moving) return;
    moveTarget = id;
    $("moveTitle").textContent = current.title;
    $("slot").replaceChildren(
      ...items.map((item, i) => {
        const option = node("option", "", i + 1 + " · " + item.title);
        option.value = item.entryId;
        option.selected = item === current;
        return option;
      }),
    );
    $("moveApply").disabled = true;
    $("moveDialog").showModal();
  }
  $("moveForm").onsubmit = (e) => {
    e.preventDefault();
    const entry = moveTarget,
      target = $("slot").value;
    $("moveDialog").close();
    void move(entry, target, true);
  };
  $("slot").onchange = () =>
    ($("moveApply").disabled = $("slot").value === moveTarget);
  $("moveCancel").onclick = () => $("moveDialog").close();
  queued.addEventListener("click", (e) => {
    const handle = e.target.closest("[data-move]");
    if (handle && !(e.detail && suppressClick === handle))
      showSlots(handle.dataset.move);
    suppressClick = null;
  });
  queued.addEventListener("keydown", (e) => {
    const handle = e.target.closest("[data-move]");
    if (!handle || moving || drag) return;
    const items = entries(),
      from = items.findIndex((item) => item.entryId === handle.dataset.move);
    const to = {
      ArrowUp: from - 1,
      ArrowDown: from + 1,
      Home: 0,
      End: items.length - 1,
    }[e.key];
    if (to == null) return;
    e.preventDefault();
    if (items[to]) void move(handle.dataset.move, items[to].entryId, true);
  });
  function cancelMove() {
    if ($("moveDialog").open) $("moveDialog").close();
    moveTarget = "";
    if (!drag) return;
    const { handle, pointerId, rows } = drag;
    drag = null;
    cancelAnimationFrame(scrollFrame);
    if (handle.hasPointerCapture(pointerId))
      handle.releasePointerCapture(pointerId);
    queued.classList.remove("sorting");
    for (const row of rows) {
      row.style.removeProperty("transform");
      row.classList.remove("dragged");
    }
  }
  function paint() {
    const d = drag;
    if (!d || !d.active) return;
    // Clamp the displaced card within the original list; it must not extend
    // the document and keep edge-scrolling forever beyond the final slot.
    const delta = Math.max(
      -d.from * d.height,
      Math.min(
        (d.rows.length - 1 - d.from) * d.height,
        d.y - d.startY + window.scrollY - d.startScroll,
      ),
    );
    d.to = Math.max(
      0,
      Math.min(d.rows.length - 1, d.from + Math.round(delta / d.height)),
    );
    d.rows.forEach((row, i) => {
      const shift =
        i === d.from
          ? delta
          : i > d.from && i <= d.to
            ? -d.height
            : i < d.from && i >= d.to
              ? d.height
              : 0;
      row.style.transform = shift ? "translateY(" + shift + "px)" : "";
    });
  }
  function autoScroll() {
    if (!drag?.active) return;
    const y = drag.y,
      edge = 48;
    const amount =
      y < edge
        ? -Math.ceil((edge - y) / 4)
        : y > drag.bottom - edge
          ? Math.ceil((y - drag.bottom + edge) / 4)
          : 0;
    if (amount) {
      const before = window.scrollY;
      window.scrollBy(0, Math.max(-18, Math.min(amount, 18)));
      if (before !== window.scrollY) paint();
    }
    scrollFrame = requestAnimationFrame(autoScroll);
  }
  queued.addEventListener("pointerdown", (e) => {
    const handle = e.target.closest("[data-move]");
    if (!handle || e.button !== 0 || !e.isPrimary || moving || drag) return;
    suppressClick = null;
    const rows = [...queued.children],
      from = rows.indexOf(handle.closest(".row"));
    const dock = $("mini").getBoundingClientRect(),
      nav = document.querySelector("nav").getBoundingClientRect();
    const bottom = dock.height
      ? dock.top
      : nav.top > innerHeight / 2
        ? nav.top
        : innerHeight;
    handle.setPointerCapture(e.pointerId);
    drag = {
      handle,
      pointerId: e.pointerId,
      rows,
      from,
      to: from,
      active: false,
      height: rows[from].getBoundingClientRect().height,
      startY: e.clientY,
      y: e.clientY,
      startScroll: window.scrollY,
      bottom,
    };
  });
  queued.addEventListener("pointermove", (e) => {
    if (!drag || e.pointerId !== drag.pointerId) return;
    drag.y = e.clientY;
    if (!drag.active) {
      if (Math.abs(drag.y - drag.startY) < 5) return;
      drag.active = true;
      suppressClick = drag.handle;
      queued.classList.add("sorting");
      drag.rows[drag.from].classList.add("dragged");
      scrollFrame = requestAnimationFrame(autoScroll);
    }
    paint();
  });
  queued.addEventListener("pointerup", (e) => {
    if (!drag || e.pointerId !== drag.pointerId) return;
    const { active, handle, to, rows } = drag;
    cancelMove();
    if (active) void move(handle.dataset.move, rows[to].dataset.entry, false);
  });
  for (const name of ["pointercancel", "lostpointercapture"])
    queued.addEventListener(name, (e) => {
      if (drag?.pointerId === e.pointerId) cancelMove();
    });
  window.addEventListener("blur", () => {
    if (drag) cancelMove();
  });
  window.addEventListener("resize", () => {
    if (drag) cancelMove();
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && drag) cancelMove();
  });
  return {
    tab,
    source,
    reset,
    cancelMove,
    updateBatch,
    adding: () => batching,
  };
}

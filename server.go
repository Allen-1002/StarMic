package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	qrcode "github.com/skip2/go-qrcode"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	reply(w, map[string]string{"error": msg})
}
func readBody(w http.ResponseWriter, r *http.Request, obj any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		fail(w, 415, "需要 JSON")
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(obj) != nil || d.Decode(new(any)) != io.EOF {
		fail(w, 400, "请求格式错误")
		return false
	}
	return true
}
func (h *hub) routes(files fs.FS, stage fs.FS, apk string) http.Handler {
	m := http.NewServeMux()
	m.Handle("GET /LICENSE", http.FileServerFS(ui))
	m.Handle("GET /THIRD_PARTY_NOTICES.txt", http.FileServerFS(ui))
	m.HandleFunc("GET /api/admin/", h.adminAPI)
	m.HandleFunc("POST /api/admin/", h.adminAPI)
	m.HandleFunc("GET /api/tv/mv/{id}", h.authed)
	m.HandleFunc("GET /api/tv/mv/{id}/session", h.authed)
	m.HandleFunc("POST /api/tv/mv/{id}/report", h.authed)
	m.HandleFunc("POST /api/mv/check", h.authed)
	m.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/", http.StatusTemporaryRedirect)
	})
	m.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"name": "StarMic", "version": version, "qq": h.providerMode(), "requiresEnrollment": h.library != nil && !h.lan.local(r), "lanJoin": h.lan.local(r), "demo": h.demo, "apk": apk != ""})
	})
	m.HandleFunc("GET /api/rooms", h.discover)
	m.HandleFunc("POST /api/tv", h.newTV)
	m.HandleFunc("POST /api/join", h.pair)
	m.HandleFunc("GET /api/events", h.events)
	for _, path := range []string{"GET /api/state", "GET /api/tv/audio", "POST /api/tv/connect", "GET /api/tv/code", "GET /api/tv/qr", "GET /api/room/qr", "GET /api/search", "GET /api/playlists", "POST /api/playlists", "POST /api/queue", "POST /api/control", "POST /api/player/ended"} {
		m.HandleFunc(path, h.authed)
	}
	m.HandleFunc("GET /api/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "接口不存在") })
	h.tvUpdates(m, apk)
	if h.demo {
		m.HandleFunc("GET /demo", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/demo/", http.StatusTemporaryRedirect)
		})
		m.Handle("GET /demo/", http.StripPrefix("/demo/", http.FileServerFS(stage)))
	}
	m.Handle("GET /", http.FileServerFS(files))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		if from := r.Header.Get("Origin"); from != "" && strings.HasPrefix(r.URL.Path, "/api/") {
			origin, e := url.Parse(from)
			if e != nil || !strings.EqualFold(origin.Host, r.Host) || (origin.Scheme != "http" && origin.Scheme != "https") {
				fail(w, 403, "来源无效")
				return
			}
		}
		m.ServeHTTP(w, r)
	})
}
func peer(r *http.Request) string { ip, _, _ := net.SplitHostPort(r.RemoteAddr); return ip }
func (h *hub) newTV(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Demo bool   `json:"demo"`
		PIN  string `json:"pin"`
	}
	if !readBody(w, r, &in) {
		return
	}
	if in.Demo && !h.demo {
		fail(w, 403, "演示未开启")
		return
	}
	h.mu.Lock()
	now := time.Now().UnixMilli()
	if !h.take("tv:"+peer(r), 20, now) {
		h.mu.Unlock()
		fail(w, 429, "操作太频繁")
		return
	}
	autoTV := h.lan.local(r) && r.Header.Get("Origin") == "" && r.Header.Get("Sec-Fetch-Site") == ""
	if !in.Demo && h.library != nil && !autoTV && !h.library.allowPIN(in.PIN) {
		allowed := h.take("enroll:"+peer(r), 6, now)
		h.mu.Unlock()
		if !allowed {
			fail(w, 429, "稍后重试")
			return
		}
		prompt := "请输入设备码"
		if in.PIN != "" {
			prompt = "设备码错误"
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(403)
		reply(w, map[string]string{"code": "TV_PIN", "error": prompt})
		return
	}
	room, token, err := h.create(in.Demo, now)
	if err != nil {
		h.mu.Unlock()
		log.Print("create: ", err)
		fail(w, 503, "暂时无法创建歌房")
		return
	}
	room.tvVersion = reportedVersion(r)
	info := h.codeInfo(room, now)
	info["token"] = token
	info["state"] = room.snapshot(now)
	h.mu.Unlock()
	reply(w, info)
}
func (h *hub) pair(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code   string `json:"code"`
		RoomID string `json:"roomId"`
	}
	if !readBody(w, r, &in) {
		return
	}
	h.mu.Lock()
	now := time.Now().UnixMilli()
	if !h.take("pair:"+peer(r), 15, now) {
		h.mu.Unlock()
		fail(w, 429, "尝试次数过多")
		return
	}
	room := h.findCode(in.Code, now)
	if in.RoomID != "" {
		room = nil
		if h.lan.local(r) && in.Code == "" {
			for _, rm := range h.rooms {
				if rm.online(now) && rm.listing().ID == in.RoomID {
					room = rm
					break
				}
			}
		}
		if room == nil {
			h.mu.Unlock()
			fail(w, 404, "电视已离线")
			return
		}
	}
	if room == nil || !room.State.Connected {
		h.mu.Unlock()
		fail(w, 401, "配对码无效或已过期")
		return
	}
	token, err := h.join(room, now)
	state := room.snapshot(now)
	h.mu.Unlock()
	if err != nil {
		fail(w, 503, "暂时无法加入")
		return
	}
	reply(w, map[string]any{"token": token, "state": state})
}
func (h *hub) authed(w http.ResponseWriter, r *http.Request) {
	bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(bearer) != 32 {
		fail(w, 401, "请重新配对")
		return
	}
	key := digest(bearer)
	var op Action
	if r.Method == "POST" && !readBody(w, r, &op) {
		return
	}
	h.mu.Lock()
	now := time.Now().UnixMilli()
	a, ok := h.sessions[key]
	if !ok || now >= a.expires {
		h.mu.Unlock()
		fail(w, 401, "请重新配对")
		return
	}
	room := a.room
	path := r.URL.Path
	if (strings.HasPrefix(path, "/api/tv/") || path == "/api/player/ended") && !a.tv {
		h.mu.Unlock()
		fail(w, 403, "仅限电视")
		return
	}
	if a.tv {
		if v := reportedVersion(r); v != "" {
			room.tvVersion = v
		}
		h.tvSeen(room, now)
	}
	if r.Method == http.MethodPost {
		if h.upgrading {
			h.mu.Unlock()
			fail(w, 503, "服务正在更新")
			return
		}
		h.writing++
		defer func() { h.mu.Lock(); h.writing--; h.mu.Unlock() }()
	}
	if id := r.PathValue("id"); id != "" {
		if strings.HasSuffix(path, "/report") {
			if !h.take("mv-report:"+key, 48, now) {
				h.mu.Unlock()
				fail(w, 429, "请求频繁")
				return
			}
			accepted := h.movieReportLocked(room, id, op)
			h.mu.Unlock()
			if !accepted {
				fail(w, 409, "画面已切换")
				return
			}
			reply(w, map[string]bool{"ok": true})
			return
		}
		if strings.HasSuffix(path, "/session") {
			if !h.take("mv-session:"+key, 16, now) {
				h.mu.Unlock()
				fail(w, 429, "请求频繁")
				return
			}
			h.mu.Unlock()
			h.serveVideoSession(w, r, key, id)
			return
		}
		allowed := a.tv && !room.State.MVOnline && room.State.Connected && room.State.OutputReady && room.State.MV == id && room.State.Current != nil && h.preferences().MVEnabled
		h.mu.Unlock()
		if !allowed {
			http.NotFound(w, r)
			return
		}
		f, err := h.mv.open(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		stat, err := f.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Cache-Control", "private, no-store")
		http.ServeContent(w, r, "video.mp4", stat.ModTime(), f)
		return
	}
	switch path {
	case "/api/mv/check":
		if !h.take("mv-check:"+room.ID, 45, now) {
			h.mu.Unlock()
			fail(w, 429, "查询频繁")
			return
		}
		p := room.player
		h.mu.Unlock()
		if p == nil || op.ID == "" || len(op.ID) > 64 || op.RequestID == "" {
			fail(w, 400, "请重新选择歌曲")
			return
		}
		ok, reason := p.checkVideo(r.Context(), op.ID)
		reply(w, map[string]any{"available": ok, "reason": reason})
	case "/api/tv/connect":
		if h.library == nil || h.library.domain != "qqmusic" || room.State.Mode != libraryMode {
			h.mu.Unlock()
			fail(w, 403, "未启用连接")
			return
		}
		if op.Action == "logout" {
			if !room.State.CanLogout || room.player == nil || !room.State.Connected || !h.take("logout:"+room.ID, 3, now) {
				h.mu.Unlock()
				fail(w, 403, "无法退出")
				return
			}
			h.mu.Unlock()
			reply(w, h.disconnectQQ(r.Context(), room))
			return
		}
		if op.Action != "start" && op.Action != "cancel" && op.Action != "poll" {
			h.mu.Unlock()
			fail(w, 400, "操作无效")
			return
		}
		n := 75
		if op.Action == "start" {
			n = 4
		}
		if !h.take("link:"+op.Action+":"+room.ID, n, now) {
			h.mu.Unlock()
			fail(w, 429, "请稍后再试")
			return
		}
		player := room.player
		h.mu.Unlock()
		result := h.enrollment.process(r.Context(), h.library, room.ID, op.Action)
		if result.Status == "connected" && player != nil {
			player.mu.Lock()
			player.lastSource = time.Time{}
			player.mu.Unlock()
		}
		reply(w, result)
	case "/api/tv/audio":
		active := room.State.Mode == libraryMode && h.library != nil
		h.mu.Unlock()
		if !active {
			fail(w, 409, "资料库未连接")
			return
		}
		h.playToTV(w, r, room, a.expires)
	case "/api/state":
		since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
		wait, _ := strconv.Atoi(r.URL.Query().Get("wait"))
		if since == room.State.Version && wait > 0 {
			changed := room.changed
			h.mu.Unlock()
			select {
			case <-changed:
			case <-time.After(time.Duration(min(20, wait)) * time.Second):
			case <-r.Context().Done():
				return
			}
			h.mu.Lock()
			now = time.Now().UnixMilli()
			if live, ok := h.sessions[key]; !ok || live.room != room || live.tv != a.tv || now >= live.expires {
				h.mu.Unlock()
				fail(w, 401, "请重新配对")
				return
			}
		}
		out := room.snapshot(now)
		h.mu.Unlock()
		reply(w, out)
	case "/api/tv/code", "/api/tv/qr", "/api/room/qr":
		if path == "/api/room/qr" && (!room.State.Connected || !h.take("invite:"+key, 20, now)) {
			h.mu.Unlock()
			fail(w, 409, "暂时无法生成二维码")
			return
		}
		if path == "/api/tv/code" && r.URL.Query().Get("renew") == "1" {
			h.issueCode(room, now)
		}
		info := h.codeInfo(room, now)
		h.mu.Unlock()
		if path == "/api/tv/code" {
			reply(w, info)
			return
		}
		img, err := qrcode.Encode(info["joinUrl"].(string), qrcode.Medium, 480)
		if err != nil {
			fail(w, 500, "生成二维码失败")
			return
		}
		w.Header().Set("X-Expires-In", strconv.FormatInt(info["expiresIn"].(int64), 10))
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(img)
	case "/api/playlists":
		p := room.player
		if room.State.Mode != libraryMode || p == nil || !room.State.OutputReady || !room.State.Connected || p.m.domain != "qqmusic" {
			h.mu.Unlock()
			fail(w, 409, "QQ 音乐待连接")
			return
		}
		syncNow := r.Method == http.MethodPost
		refresh := r.URL.Query().Get("refresh") == "1"
		if !h.take("lists:"+room.ID, 90, now) || (refresh && !h.take("refresh:"+room.ID, 10, now)) || (syncNow && !h.take("sync:qq", 3, now)) {
			h.mu.Unlock()
			fail(w, 429, "刷新太频繁")
			return
		}
		h.mu.Unlock()
		if syncNow {
			if op.Action != "sync" || op.RequestID == "" || len(op.RequestID) > 128 {
				fail(w, 400, "操作无效")
				return
			}
			if err := requestSync(r.Context()); err != nil {
				fail(w, 503, err.Error())
				return
			}
			reply(w, map[string]bool{"syncing": false})
			return
		}
		page := 0
		if value := r.URL.Query().Get("page"); value != "" {
			n, e := strconv.Atoi(value)
			if e != nil {
				fail(w, 400, "页码无效")
				return
			}
			page = n
		}
		data, err := p.lists(r.Context(), r.URL.Query().Get("id"), page, refresh)
		if err != nil {
			fail(w, 502, err.Error())
			return
		}
		h.mu.Lock()
		active := room.player == p && room.State.OutputReady && room.State.Connected
		h.mu.Unlock()
		if !active {
			fail(w, 409, "QQ 音乐待连接")
			return
		}
		reply(w, data)
	case "/api/search":
		mode := room.State.Mode
		player := room.player
		if (mode == "catalog" || mode == libraryMode) && !h.take("catalog:"+room.ID, 60, now) {
			h.mu.Unlock()
			fail(w, 429, "搜索太频繁")
			return
		}
		h.mu.Unlock()
		if mode == libraryMode || (mode == "catalog" && h.catalog != nil) {
			page := 0
			if str := r.URL.Query().Get("page"); str != "" {
				n, e := strconv.Atoi(str)
				if e != nil {
					fail(w, 400, "页码无效")
					return
				}
				page = n
			}
			var result Results
			var err error
			if mode == libraryMode {
				if player == nil {
					fail(w, 409, errNoOutput.Error())
					return
				}
				if r.URL.Query().Get("kind") == "mv" {
					result, err = player.searchMV(r.Context(), r.URL.Query().Get("q"), page)
				} else {
					result, err = player.search(r.Context(), r.URL.Query().Get("q"), page)
				}
			} else {
				result, err = h.catalog.lookup(r.Context(), r.URL.Query().Get("q"), page)
			}
			if err != nil {
				fail(w, 502, err.Error())
				return
			}
			reply(w, result)
			return
		}
		if mode != demoMode {
			fail(w, 503, "QQ 音乐未接入")
			return
		}
		reply(w, map[string]any{"songs": search(r.URL.Query().Get("q"))})
	default:
		if !h.take("write:"+key, 240, now) {
			h.mu.Unlock()
			fail(w, 429, "操作太频繁")
			return
		}
		if len(op.RequestID) < 1 || len(op.RequestID) > 128 {
			h.mu.Unlock()
			fail(w, 400, "缺少操作编号")
			return
		}
		switch path {
		case "/api/queue":
			op.Action = "add"
		case "/api/player/ended":
			op.Action = "ended"
		default:
			if op.Action == "add" || op.Action == "ended" {
				h.mu.Unlock()
				fail(w, 400, "操作无效")
				return
			}
		}
		req := digest(key + ":" + op.RequestID)
		if room.State.Mode == libraryMode {
			p := room.player
			h.mu.Unlock()
			if p == nil {
				fail(w, 409, errNoOutput.Error())
				return
			}
			if op.Action == "ended" {
				fail(w, 409, "资料库控制曲终")
				return
			}
			state, err := p.operation(r.Context(), op, req)
			if err != nil {
				fail(w, 409, err.Error())
				return
			}
			reply(w, state)
			return
		}
		if !slices.Contains(room.Requests, req) {
			v := room.Record
			if err := v.apply(op, now); err != nil {
				h.mu.Unlock()
				fail(w, 409, err.Error())
				return
			}
			v.Requests = append(slices.Clone(v.Requests[max(0, len(v.Requests)-128):]), req)
			if err := h.commit(room, v); err != nil {
				h.mu.Unlock()
				log.Print(err)
				fail(w, 503, "操作未保存")
				return
			}
		}
		out := room.snapshot(now)
		h.mu.Unlock()
		reply(w, out)
	}
}
func (h *hub) events(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1024)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	var auth struct {
		Token string `json:"token"`
	}
	err = wsjson.Read(ctx, conn, &auth)
	cancel()
	if err != nil {
		return
	}
	key := digest(auth.Token)
	readCtx := conn.CloseRead(r.Context())
	for {
		h.mu.Lock()
		now := time.Now().UnixMilli()
		a, ok := h.sessions[key]
		if !ok || now >= a.expires {
			h.mu.Unlock()
			_ = conn.Close(websocket.StatusPolicyViolation, "session expired")
			return
		}
		if a.tv {
			h.tvSeen(a.room, now)
		}
		changed := a.room.changed
		out := a.room.snapshot(now)
		h.mu.Unlock()
		ctx, cancel = context.WithTimeout(readCtx, 4*time.Second)
		err = wsjson.Write(ctx, conn, out)
		cancel()
		if err != nil {
			return
		}
		select {
		case <-changed:
		case <-readCtx.Done():
			return
		case <-time.After(15 * time.Second):
			ctx, cancel = context.WithTimeout(readCtx, 4*time.Second)
			err = conn.Ping(ctx)
			cancel()
			if err != nil {
				return
			}
		}
	}
}
func validateOrigin(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("invalid STARMIC_ORIGIN")
	}
	return nil
}

package main

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

type preferences struct {
	MVEnabled bool   `json:"mvEnabled"`
	Quality   string `json:"quality"`
	Lyrics    string `json:"lyrics"`
	AutoTV    bool   `json:"autoTV"`
	Volume    int    `json:"volume"`
}

func (s preferences) valid() bool {
	return (s.Quality == "auto" || s.Quality == "720p" || s.Quality == "1080p") &&
		(s.Lyrics == "library" || s.Lyrics == "qqmusic" || s.Lyrics == "qqmusic+lrclib") && s.Volume >= 0 && s.Volume <= 100
}

type logLine struct {
	At      string `json:"at"`
	Message string `json:"message"`
}
type adminState struct {
	mu         sync.Mutex
	prefs      atomic.Pointer[preferences]
	start      time.Time
	password   string
	sessions   map[string]time.Time
	logs       []logLine
	updates    *updateManager
	lastCPU    float64
	sampled    time.Time
	cpuPercent float64
	nextQQ     time.Time
	qq         string
}

func reportedVersion(r *http.Request) string {
	v := r.Header.Get("X-StarMic-Version")
	if validVersion.MatchString(v) {
		return v
	}
	return ""
}
func defaultPreferences() preferences {
	return preferences{true, "auto", env("STARMIC_LYRICS", "qqmusic"), true, 100}
}
func (h *hub) preferences() preferences {
	if h.admin != nil {
		if s := h.admin.prefs.Load(); s != nil {
			return *s
		}
	}
	return defaultPreferences()
}
func (h *hub) matchVideo(track *maTrack) (string, int64) {
	prefs := h.preferences()
	if h.mv == nil || !prefs.MVEnabled {
		return "", 0
	}
	return h.mv.match(track, prefs.Quality)
}
func newAdmin(h *hub) (*adminState, error) {
	path := os.Getenv("STARMIC_ADMIN_PASSWORD_FILE")
	if path == "" {
		return nil, nil
	}
	pw, err := readCredential(path)
	if err != nil || len(pw) < 12 {
		return nil, errors.New("admin password file missing or too short")
	}
	a := &adminState{password: digest(pw), start: time.Now(), sessions: map[string]time.Time{}, qq: "unavailable"}
	if _, err = h.db.Exec("CREATE TABLE IF NOT EXISTS admin_config (id INTEGER PRIMARY KEY, value TEXT NOT NULL)"); err != nil {
		return nil, err
	}
	s := defaultPreferences()
	var raw string
	err = h.db.QueryRow("SELECT value FROM admin_config WHERE id=1").Scan(&raw)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	if err == nil && json.Unmarshal([]byte(raw), &s) != nil || !s.valid() {
		return nil, errors.New("invalid admin settings")
	}
	a.prefs.Store(&s)
	a.updates = newUpdater(h)
	a.record("星麦 " + version + " 已启动")
	if a.updates.dir != "" {
		if b, e := os.ReadFile(a.updates.dir + "/last-result"); e == nil && len(b) < 128 {
			a.record(string(b))
		}
	}
	return a, nil
}
func (a *adminState) record(s string) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.logs) > 0 && a.logs[0].Message == s {
		return
	}
	a.logs = append([]logLine{{time.Now().Format(time.RFC3339), s}}, a.logs[:min(len(a.logs), 59)]...)
}
func (h *hub) adminAllowed(r *http.Request) bool {
	for _, header := range []string{"X-Forwarded-For", "Forwarded", "X-Real-IP", "X-Forwarded-Host"} {
		if r.Header.Get(header) != "" {
			return false
		}
	}
	addr := net.ParseIP(peer(r))
	u, err := url.Parse(h.origin)
	if err != nil || r.Host != u.Host || addr == nil {
		return false
	}
	return addr.IsLoopback() || h.lan.local(r) || (!h.lan.prefix.IsValid() && addr.IsPrivate())
}
func (h *hub) adminAPI(w http.ResponseWriter, r *http.Request) {
	a := h.admin
	if a == nil {
		fail(w, 503, "未配置后台密码")
		return
	}
	if !h.adminAllowed(r) {
		fail(w, 403, "仅限局域网访问")
		return
	}
	action := strings.TrimPrefix(r.URL.Path, "/api/admin/")
	if (action == "status" && r.Method != "GET") || (action != "status" && r.Method != "POST") {
		fail(w, 405, "请求方式无效")
		return
	}
	now := time.Now()
	if action == "login" {
		h.mu.Lock()
		ok := h.take("admin:"+peer(r), 10, now.UnixMilli())
		h.mu.Unlock()
		if !ok {
			fail(w, 429, "请稍后再试")
			return
		}
		var input struct {
			Password string `json:"password"`
		}
		if !readBody(w, r, &input) {
			return
		}
		if subtle.ConstantTimeCompare([]byte(digest(input.Password)), []byte(a.password)) != 1 {
			fail(w, 401, "密码错误")
			return
		}
		token := randomID()
		a.mu.Lock()
		for k, exp := range a.sessions {
			if !now.Before(exp) {
				delete(a.sessions, k)
			}
		}
		if len(a.sessions) >= 32 {
			a.mu.Unlock()
			fail(w, 429, "后台会话已满")
			return
		}
		a.sessions[digest(token)] = now.Add(8 * time.Hour)
		a.mu.Unlock()
		reply(w, map[string]string{"token": token})
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	id := digest(token)
	a.mu.Lock()
	authed := ok && len(token) == 32 && now.Before(a.sessions[id])
	if action == "logout" {
		delete(a.sessions, id)
	}
	a.mu.Unlock()
	if !authed {
		fail(w, 401, "请登录")
		return
	}
	if action == "status" {
		reply(w, h.adminStatus(r.Context()))
		return
	}
	if action != "logout" {
		h.mu.Lock()
		if h.upgrading || !h.take("manage:"+id, 40, now.UnixMilli()) {
			h.mu.Unlock()
			fail(w, 429, "请稍后再试")
			return
		}
		h.writing++
		h.mu.Unlock()
		defer func() { h.mu.Lock(); h.writing--; h.mu.Unlock() }()
	}
	switch action {
	case "logout":
	case "settings":
		var settings preferences
		if !readBody(w, r, &settings) {
			return
		}
		if !settings.valid() {
			fail(w, 400, "设置无效")
			return
		}
		b, _ := json.Marshal(settings)
		a.mu.Lock()
		_, err := h.db.Exec("INSERT OR REPLACE INTO admin_config(id,value) VALUES(1,?)", string(b))
		if err == nil {
			a.prefs.Store(&settings)
		}
		a.mu.Unlock()
		if err != nil {
			fail(w, 500, "保存失败")
			return
		}
		a.record("已保存播放与更新设置")
	case "sync":
		if err := requestSync(r.Context()); err != nil {
			a.record("歌单同步失败")
			fail(w, 503, err.Error())
			return
		}
		a.record("已同步 QQ 音乐歌单")
	case "disconnect":
		var input struct {
			Confirm bool `json:"confirm"`
		}
		if !readBody(w, r, &input) {
			return
		}
		if !input.Confirm || h.library == nil || h.library.domain != "qqmusic" {
			fail(w, 400, "请确认退出账号")
			return
		}
		if result := h.disconnectQQ(r.Context(), nil); result.Status != "disconnected" {
			fail(w, 409, "未能退出账号")
			return
		}
		a.mu.Lock()
		a.nextQQ = time.Time{}
		a.mu.Unlock()
		a.record("已退出 QQ 音乐账号")
	case "check", "download", "install", "cancel", "tv":
		if err := a.updates.action(action); err != nil {
			fail(w, 409, err.Error())
			return
		}
	default:
		fail(w, 404, "操作不存在")
		return
	}
	reply(w, map[string]bool{"ok": true})
}
func (h *hub) adminStatus(ctx context.Context) any {
	a := h.admin
	a.mu.Lock()
	probe := h.library != nil && h.library.domain == "qqmusic" && time.Now().After(a.nextQQ)
	if probe {
		a.nextQQ = time.Now().Add(10 * time.Second)
	}
	a.mu.Unlock()
	if probe {
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		active, e := h.library.sourceActive(c)
		cancel()
		a.mu.Lock()
		switch {
		case e != nil:
			a.qq = "unavailable"
		case active:
			a.qq = "connected"
		default:
			a.qq = "disconnected"
		}
		a.mu.Unlock()
	}
	devices := []map[string]any{}
	h.mu.Lock()
	for _, r := range h.rooms {
		if !r.online(time.Now().UnixMilli()) {
			continue
		}
		s := r.State
		v := r.tvVersion
		if v == "" {
			v = "未知"
		}
		devices = append(devices, map[string]any{"name": r.listing().Name, "version": v, "playing": s.Current != nil, "paused": s.Paused, "waiting": len(s.Queue)})
	}
	h.mu.Unlock()
	a.mu.Lock()
	var usage syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &usage)
	used := float64(usage.Utime.Nano()+usage.Stime.Nano()) / 1e9
	if elapsed := time.Since(a.sampled).Seconds(); elapsed > 1 {
		if !a.sampled.IsZero() {
			a.cpuPercent = max(0, (used-a.lastCPU)*100/elapsed)
		}
		a.sampled = time.Now()
		a.lastCPU = used
	}
	logs, qq, cpu := a.logs, a.qq, a.cpuPercent
	a.mu.Unlock()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	mem := stats.Sys >> 20
	if b, e := os.ReadFile("/proc/self/statm"); e == nil {
		if f := strings.Fields(string(b)); len(f) > 1 {
			if n, e := strconv.ParseUint(f[1], 10, 64); e == nil {
				mem = n * uint64(os.Getpagesize()) >> 20
			}
		}
	}
	return map[string]any{"version": version, "uptimeSec": int(time.Since(a.start).Seconds()), "cpuPercent": float64(int(cpu*10)) / 10, "memoryMB": mem, "qq": qq, "devices": devices, "settings": h.preferences(), "mvCount": h.mv.count(), "logs": logs, "update": a.updates.status()}
}

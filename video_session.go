package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Server-owned mapping, never serialized into a controller or persisted.
type videoRef struct{ source, mid, vid string }
type queuedVideo struct {
	ref      videoRef
	previous map[string]bool
	until    time.Time
}
type videoRoom struct {
	clips         map[string]videoRef
	pendingVideos map[string]queuedVideo
	selected      videoRef
	videoOffsets  map[string]int64
	mvRevision    uint64
}

func (r *room) displayOffset(entry string) int64 {
	if v, ok := r.videoOffsets[entry]; ok {
		return v
	}
	return r.videoOffset
}
func videoSocket() string {
	if name := os.Getenv("STARMIC_VIDEO_SOCKET"); name != "" {
		return name
	}
	if name := os.Getenv("STARMIC_SYNC_SOCKET"); name != "" {
		return filepath.Join(filepath.Dir(name), "video", "session.sock")
	}
	return ""
}
func videoCapable(v string) bool {
	return releaseVersion.MatchString(v) && compareVersion(v, "0.8.0") >= 0
}
func (p *maPlayer) canProbeLocked() bool {
	s := p.room.State
	cfg := p.h.preferences()
	return p.m.domain == "qqmusic" && p.room.player == p && s.Mode == libraryMode && s.Connected && s.OutputReady &&
		cfg.MVEnabled && cfg.OnlineMV && videoSocket() != "" && videoCapable(p.room.tvVersion)
}
func recordingRef(t *maTrack) videoRef {
	if t == nil || !t.Playable || t.Type != "track" {
		return videoRef{}
	}
	var result videoRef
	for _, m := range t.Links {
		if !m.Available {
			continue
		}
		if result.mid != "" || m.Domain != "qqmusic" || m.Instance == "" || !songMID.MatchString(m.ItemID) {
			return videoRef{}
		}
		result = videoRef{source: m.Instance, mid: m.ItemID}
	}
	return result
}
func (ref videoRef) matches(track *maTrack) bool {
	key := recordingRef(track)
	return key.mid != "" && key.mid == ref.mid && key.source == ref.source
}
func (p *maPlayer) ticketVideo(song *Song, track *maTrack, t ticket, online bool) {
	if online && t.video == "" {
		t.ref = recordingRef(track)
		if t.ref.mid != "" {
			if prev, ok := p.tickets[song.ID]; ok && time.Now().Before(prev.until) && prev.ref.matches(track) && prev.ref.vid != "" {
				t.ref = prev.ref
				song.MVAvailable = true
			} else {
				song.MVProbe = true
			}
		}
	}
	p.tickets[song.ID] = t
}

type videoRequest struct {
	Op      string   `json:"op"`
	MIDs    []string `json:"mids,omitempty"`
	VID     string   `json:"vid,omitempty"`
	Quality string   `json:"quality,omitempty"`
}
type videoGrant struct {
	VID      string `json:"vid,omitempty"`
	ID       string `json:"id,omitempty"`
	URL      string `json:"url,omitempty"`
	Size     int64  `json:"size,omitempty"`
	Quality  string `json:"quality,omitempty"`
	Format   int    `json:"format,omitempty"`
	Duration int64  `json:"durationMs,omitempty"`
}
type videoResponse struct {
	Ready bool                  `json:"ready"`
	Items map[string]videoGrant `json:"items"`
}

var providerVideoID = regexp.MustCompile(`^[a-zA-Z0-9_-]{6,40}$`)
var providerHostname = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+qq\.com$`)

// The SDK's list may contain CDN origins. A directory cannot be opened by
// Android MediaExtractor. Do not change the opaque URL or supply a filename.
func completeVideoURL(raw string) bool {
	if len(raw) > 4096 || strings.ContainsAny(raw, "#<>^{}[]\x60|\\\"") {
		return false
	}
	for _, c := range raw {
		if c <= 32 || c >= 127 {
			return false
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || len(u.Host) > 253 || !providerHostname.MatchString(strings.ToLower(u.Host)) || !strings.HasPrefix(u.Path, "/") {
		return false
	}
	for _, part := range strings.Split(u.Path[1:], "/") {
		if strings.TrimSpace(part) == "" || part == "." || part == ".." || strings.Contains(part, "\\") || strings.IndexFunc(part, func(r rune) bool { return r < 32 }) >= 0 {
			return false
		}
	}
	_, err = url.QueryUnescape(u.RawQuery)
	return err == nil
}

func (g videoGrant) valid(ref videoRef) bool {
	return completeVideoURL(g.URL) &&
		g.Size > 0 && g.Size <= 2<<30 && (g.Format == 264 || g.Format == 265) &&
		g.Duration > 0 && g.Duration <= 7200000 && mvHeight(g.Quality) > 0 &&
		g.VID == ref.vid && providerVideoID.MatchString(g.VID)
}
func contactVideo(ctx context.Context, req videoRequest) (videoResponse, error) {
	var response videoResponse
	path := videoSocket()
	if path == "" {
		return response, errNoProvider
	}
	conn, err := (&net.Dialer{Timeout: 450 * time.Millisecond}).DialContext(ctx, "unix", path)
	if err != nil {
		return response, errNoProvider
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))
	if err = json.NewEncoder(conn).Encode(req); err != nil {
		return response, errNoProvider
	}
	raw, err := io.ReadAll(io.LimitReader(conn, 16385))
	if err != nil || len(raw) > 16384 || json.Unmarshal(raw, &response) != nil || ctx.Err() != nil {
		return videoResponse{}, errNoProvider
	}
	return response, nil
}
func (h *hub) videoStatus(ctx context.Context) string {
	if !h.preferences().MVEnabled || !h.preferences().OnlineMV {
		return "disabled"
	}
	ctx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()
	if data, err := contactVideo(ctx, videoRequest{Op: "ping"}); err == nil && data.Ready {
		return "ready"
	}
	return "offline"
}

// A successful lookup does not grant playback. A fresh permission check for
// this specific queue entry is required when the TV requests a session.
func (p *maPlayer) videoMatches(ctx context.Context, refs []videoRef) (map[string]videoRef, error) {
	out := map[string]videoRef{}
	if len(refs) == 0 || len(refs) > 20 {
		return out, errUnavailable
	}
	p.h.mu.Lock()
	ok := p.canProbeLocked()
	p.h.mu.Unlock()
	if !ok {
		return out, errNoOutput
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if p.ctx != nil {
		stop := context.AfterFunc(p.ctx, cancel)
		defer stop()
	}
	source, err := p.m.qqSource(ctx)
	if err != nil || source == "" {
		return out, errNoProvider
	}
	mids := []string{}
	for _, r := range refs {
		if r.source == source && songMID.MatchString(r.mid) {
			mids = append(mids, r.mid)
		}
	}
	if len(mids) == 0 {
		return out, errUnavailable
	}
	resp, err := contactVideo(ctx, videoRequest{Op: "check", MIDs: mids, Quality: p.h.preferences().Quality})
	if err != nil || resp.Items == nil {
		return out, errNoProvider
	}
	for _, mid := range mids {
		row, ok := resp.Items[mid]
		if ok && providerVideoID.MatchString(row.VID) && row.URL == "" {
			out[mid] = videoRef{source, mid, row.VID}
		}
	}
	return out, nil
}
func (p *maPlayer) probeTickets(ctx context.Context, items []Song) error {
	p.searchMu.Lock()
	var refs []videoRef
	for _, s := range items {
		if t, ok := p.tickets[s.ID]; ok && t.video == "" && t.ref.mid != "" && time.Now().Before(t.until) {
			refs = append(refs, t.ref)
		}
	}
	p.searchMu.Unlock()
	if len(refs) == 0 {
		return errStale
	}
	matches, err := p.videoMatches(ctx, refs)
	if err != nil {
		return err
	}
	p.searchMu.Lock()
	defer p.searchMu.Unlock()
	p.h.mu.Lock()
	defer p.h.mu.Unlock()
	if !p.canProbeLocked() {
		return errNoOutput
	}
	for i, s := range items {
		t, ok := p.tickets[s.ID]
		if !ok || !time.Now().Before(t.until) {
			continue
		}
		if t.video != "" || t.ref.mid == "" {
			continue
		}
		match, found := matches[t.ref.mid]
		found = found && match.source == t.ref.source
		if found {
			t.ref = match
			// A deliberate repeat lookup can recover a missed background
			// probe. The player rechecks the recording on its next poll.
			if cur := p.room.State.Current; cur != nil && cur.ID == s.ID && cur.EntryID != "" && !cur.MVAvailable {
				if p.room.clips == nil {
					p.room.clips = map[string]videoRef{}
				}
				p.room.clips[cur.EntryID] = match
			}
		} else {
			// A negative recheck supersedes an earlier positive ticket.
			t.ref.vid = ""
		}
		p.tickets[s.ID] = t
		items[i].MVAvailable = found
		items[i].MVProbe = !found
	}
	return nil
}
func (p *maPlayer) checkVideo(ctx context.Context, id string) (bool, string) {
	p.searchMu.Lock()
	tk, ok := p.tickets[id]
	p.searchMu.Unlock()
	if !ok || time.Now().After(tk.until) {
		return false, "请重新搜索"
	}
	if tk.video != "" && p.h.preferences().MVEnabled {
		return true, ""
	}
	if tk.ref.mid == "" {
		return false, "未找到对应 MV"
	}
	items := []Song{{ID: id}}
	if err := p.probeTickets(ctx, items); err != nil {
		return false, "暂时无法查询 MV"
	}
	if !items[0].MVAvailable {
		return false, "当前版本暂无可用 MV"
	}
	return true, ""
}
func (p *maPlayer) matchResults(ctx context.Context, tracks, meta *Results) {
	p.h.mu.Lock()
	allowed := p.canProbeLocked()
	old := !videoCapable(p.room.tvVersion)
	p.h.mu.Unlock()
	reason := "暂无片源"
	prefs := p.h.preferences()
	switch {
	case !prefs.MVEnabled || !prefs.OnlineMV:
		reason = "在线 MV 已关闭"
	case old:
		reason = "请升级电视端"
	case !allowed:
		reason = "服务未连接"
	default:
		if e := p.probeTickets(ctx, tracks.Songs); e != nil && !errors.Is(e, errStale) && !errors.Is(e, errUnavailable) {
			reason = "暂时不可用"
		}
	}
	known := make(map[string]bool)
	p.searchMu.Lock()
	for _, item := range tracks.Songs {
		if ref := p.tickets[item.ID].ref; item.MVAvailable && ref.vid != "" {
			known["mv-"+digest(ref.vid)[:24]] = true
		}
	}
	p.searchMu.Unlock()
	keep := meta.Songs[:0]
	for _, item := range meta.Songs {
		if known[item.ID] {
			continue
		}
		item.MVReason = reason
		keep = append(keep, item)
	}
	meta.Songs = keep
}
func (p *maPlayer) rememberVideoLocked(ref videoRef) {
	r := p.room
	if r.pendingVideos == nil {
		r.pendingVideos = make(map[string]queuedVideo)
	}
	skip := make(map[string]bool)
	for _, item := range p.items {
		skip[item.Entry] = true
	}
	r.pendingVideos[ref.mid] = queuedVideo{ref, skip, time.Now().Add(15 * time.Second)}
}

// This method runs under hub.mu and p.mu. It never performs external I/O.
func (p *maPlayer) resolveVideoLocked(q maQueue, cur *Song, local *string) {
	r := p.room
	r.selected = videoRef{}
	if q.Ended || q.Items == 0 {
		// play_media may acknowledge an initial replace before the first
		// row is visible. Keep only that brief, unassigned selection.
		pending := r.pendingVideos
		for mid, request := range pending {
			if q.Ended || len(request.previous) != 0 || !time.Now().Before(request.until) {
				delete(pending, mid)
			}
		}
		r.videoRoom = videoRoom{pendingVideos: pending}
		p.videoScan = ""
		return
	}
	if cur == nil || q.Current == nil {
		return
	}
	if !p.canProbeLocked() {
		p.videoScan = ""
		return
	}
	if r.clips == nil {
		r.clips = map[string]videoRef{}
	}
	for mid, request := range r.pendingVideos {
		if time.Now().After(request.until) {
			delete(r.pendingVideos, mid)
			continue
		}
		for _, item := range p.items {
			if request.previous[item.Entry] || !request.ref.matches(item.Media) {
				continue
			}
			r.clips[item.Entry] = request.ref
			if r.mvChoices == nil {
				r.mvChoices = map[string]bool{}
			}
			r.mvChoices[item.Entry] = true
			delete(r.pendingVideos, mid)
			break
		}
	}
	if *local != "" {
		return
	}
	ref := recordingRef(q.Current.Media)
	if ref.mid == "" {
		return
	}
	if candidate := r.clips[cur.EntryID]; candidate.matches(q.Current.Media) && candidate.vid != "" {
		r.selected = candidate
		*local = digest("connected:" + r.ID + ":" + cur.EntryID + ":" + candidate.vid)[:24]
		cur.MVAvailable = true
		return
	}
	if p.videoScan == cur.EntryID {
		return
	}
	p.videoScan = cur.EntryID
	go p.probeCurrent(cur.EntryID, ref)
}
func (p *maPlayer) probeCurrent(entry string, ref videoRef) {
	ctx := p.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	found, e := p.videoMatches(ctx, []videoRef{ref})
	if e != nil || found[ref.mid].vid == "" {
		return
	}
	p.h.mu.Lock()
	defer p.h.mu.Unlock()
	r := p.room
	if !p.canProbeLocked() || r.State.Current == nil || r.State.Current.EntryID != entry {
		return
	}
	if r.clips == nil {
		r.clips = map[string]videoRef{}
	}
	r.clips[entry] = found[ref.mid]
}
func (h *hub) serveVideoSession(w http.ResponseWriter, r *http.Request, key, id string) {
	w.Header().Set("Cache-Control", "private, no-store")
	if !mvMediaID.MatchString(id) || !videoCapable(reportedVersion(r)) {
		fail(w, 403, "需要新版电视")
		return
	}
	h.mu.Lock()
	a, ok := h.sessions[key]
	if !ok || !a.tv || a.room.player == nil {
		h.mu.Unlock()
		fail(w, 403, "仅限电视")
		return
	}
	room := a.room
	p := room.player
	ref := room.selected
	revision := room.mvRevision
	entry := room.State.Instance
	quality := h.preferences().Quality
	valid := func() bool {
		auth, ok := h.sessions[key]
		return ok && auth.tv && auth.room == room && time.Now().UnixMilli() < auth.expires && p.canProbeLocked() &&
			room.selected == ref && room.mvRevision == revision && room.State.MVOnline && room.State.MV == id &&
			room.State.Current != nil && room.State.Current.EntryID == entry && room.State.Instance == entry &&
			room.State.Current.Playable && ref.vid != "" && h.preferences().Quality == quality
	}
	allowed := valid()
	h.mu.Unlock()
	if !allowed {
		fail(w, 403, "请重新选择 MV")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 9*time.Second)
	defer cancel()
	if p.ctx != nil {
		stop := context.AfterFunc(p.ctx, cancel)
		defer stop()
	}
	if source, e := p.m.qqSource(ctx); e != nil || ref.source != source {
		fail(w, 409, "音源已切换")
		return
	}
	resp, e := contactVideo(ctx, videoRequest{Op: "session", MIDs: []string{ref.mid}, VID: ref.vid, Quality: quality})
	grant := resp.Items[ref.mid]
	if e != nil || !grant.valid(ref) {
		if e != nil {
			h.admin.record("视频助手暂时无法连接")
			fail(w, http.StatusServiceUnavailable, "视频助手暂时无法连接")
		} else if grant.URL != "" && !completeVideoURL(grant.URL) {
			h.admin.record("视频地址不完整，请更新视频助手")
			fail(w, http.StatusBadGateway, "视频地址不完整，请更新视频助手")
		} else {
			h.admin.record("当前录音没有可用的视频规格")
			fail(w, http.StatusConflict, "当前录音暂无可用画面")
		}
		return
	}
	// Re-read the underlying player after the provider round trip; stale
	// public snapshots cannot make a previous recording eligible.
	p.mu.Lock()
	q, err := p.loadQueue(ctx)
	p.mu.Unlock()
	if err != nil || q.Current == nil || !q.Current.Available || q.Current.Entry != entry || !ref.matches(q.Current.Media) || !p.m.accepts(q.Current.Media) {
		fail(w, 409, "曲目已切换")
		return
	}
	if source, e := p.m.qqSource(ctx); e != nil || source != ref.source {
		fail(w, 409, "音源已切换")
		return
	}
	if active, e := p.m.sourceActive(ctx); e != nil || !active {
		fail(w, 409, "音源已断开")
		return
	}
	h.mu.Lock()
	allowed = valid() && ctx.Err() == nil
	// An earlier successful frame or error must not describe a retry.
	if allowed && (room.State.MVReady || room.State.MVStatus != "") {
		state := room.State
		state.MVReady = false
		state.MVStatus = ""
		p.publish(state, room.Clock)
	}
	h.mu.Unlock()
	if !allowed || ctx.Err() != nil {
		fail(w, 409, "画面已切换")
		return
	}
	grant.ID = id
	grant.VID = ""
	reply(w, grant)
}

// Only categorical playback outcomes are accepted. Device logs, query strings,
// media references and client-supplied messages never enter the activity feed.
func (h *hub) movieReportLocked(r *room, id string, a Action) bool {
	s := r.State
	if r.player == nil || !s.MVOnline || s.MV != id || s.Current == nil || a.EntryID != s.Current.EntryID || !r.player.canProbeLocked() {
		return false
	}
	msg, ok := map[string]string{
		"ready":          "",
		"denied":         "平台未允许播放此 MV",
		"network":        "画面连接中断，可在电视重试",
		"decoder":        "电视无法解码该画面",
		"session":        "MV 播放信息暂不可用",
		"sessionInvalid": "MV 播放信息不完整",
		"sessionHttp":    "歌房未能获取 MV 播放信息",
		"sessionStale":   "MV 会话已失效，请重新点播",
		"tls":            "MV 安全连接失败，请检查电视时间",
		"range":          "MV 数据格式不兼容",
		"codec":          "电视不支持此 MV 编码",
		"timeout":        "MV 连接超时，可在电视重试",
		"failed":         "画面暂不可用，可在电视重试",
	}[a.Action]
	if !ok {
		return false
	}
	if msg == "" {
		h.admin.record("电视已显示在线 MV 首帧")
	} else {
		h.admin.record(msg)
	}
	ready := a.Action == "ready"
	if s.MVStatus != msg || s.MVReady != ready {
		s.MVReady = ready
		s.MVStatus = msg
		r.player.publish(s, r.Clock)
	}
	return true
}

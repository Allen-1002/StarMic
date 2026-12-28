package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testVideo = "sampleVid12"
const testMid = "001TestA123456"

func fakeVideoSocket(t *testing.T, handler func(videoRequest) videoResponse) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "v")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("STARMIC_VIDEO_SOCKET", path)
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				var q videoRequest
				if json.NewDecoder(c).Decode(&q) == nil {
					_ = json.NewEncoder(c).Encode(handler(q))
				}
			}()
		}
	}()
}

func testGrant() videoGrant {
	return videoGrant{VID: testVideo, URL: "https://fixture.video.qq.com/example.mp4?access=unit-test-only", Size: 128000, Format: 265, Quality: "720p", Duration: 123000}
}
func videoResult(q videoRequest) videoResponse {
	v := testGrant()
	if q.Op == "check" {
		v = videoGrant{VID: testVideo}
	}
	return videoResponse{Items: map[string]videoGrant{testMid: v}}
}
func videoPlayer(t *testing.T) (*maPlayer, *maItem) {
	t.Helper()
	song := newLyricFixture(t)
	song.Playable = true
	current := &maItem{Entry: "qentry", Media: song, Available: true}
	p := fixturePlayer(t, func(c mockCall) any {
		switch c.Command {
		case "providers":
			return []map[string]any{{"domain": "qqmusic", "available": true}}
		case "config/providers":
			return []map[string]string{{"domain": "qqmusic", "instance_id": "qqmusic--fixture"}}
		case "music/search":
			return map[string]any{"tracks": []*maTrack{song}}
		case "player_queues/get":
			return maQueue{ID: "out", Items: 1, Current: current, Status: "playing", Elapsed: 15}
		case "player_queues/items":
			return []*maItem{current}
		case "player_queues/autoplay", "player_queues/play_media":
			return nil
		default:
			t.Errorf("unexpected %s", c.Command)
			return nil
		}
	})
	p.ctx = t.Context()
	p.room.tvVersion = "0.8.0"
	p.lyricsID = current.Entry
	return p, current
}
func selectVideo(t *testing.T, p *maPlayer) State {
	t.Helper()
	rows, err := p.search(t.Context(), "fixture", 0)
	if err != nil || len(rows.Songs) != 1 || !rows.Songs[0].MVProbe {
		t.Fatalf("search without probe: %+v, %v", rows, err)
	}
	id := rows.Songs[0].ID
	if _, err := p.operation(t.Context(), Action{Action: "add", MV: true, ID: id}, randomID()); err == nil {
		t.Fatal("unprobed MV accepted")
	}
	if ok, reason := p.checkVideo(t.Context(), id); !ok {
		t.Fatal("probe failed", reason)
	}
	if p.room.State.Current != nil {
		t.Fatal("probe enqueued a song")
	}
	s, err := p.operation(t.Context(), Action{Action: "add", ID: id, MV: true}, randomID())
	if err != nil || !s.MVOnline || !s.Current.MVAvailable || !mvMediaID.MatchString(s.MV) {
		t.Fatal("select", s, err)
	}
	return s
}
func videoRequestFor(t *testing.T, p *maPlayer, s State) (func(string, string, string) *httptest.ResponseRecorder, string, string) {
	t.Helper()
	tv, phone := randomID(), randomID()
	for key, isTV := range map[string]bool{tv: true, phone: false} {
		p.h.sessions[digest(key)] = access{p.room, isTV, time.Now().Add(time.Hour).UnixMilli()}
	}
	handler := p.h.routes(ui, ui, "")
	return func(key, v, id string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/api/tv/mv/"+id+"/session", nil)
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("X-StarMic-Version", v)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}, tv, phone
}

func TestVideoSessionCurrentTVOnly(t *testing.T) {
	var grants atomic.Int32
	fakeVideoSocket(t, func(q videoRequest) videoResponse {
		if q.Op == "session" {
			grants.Add(1)
		}
		if len(q.MIDs) != 1 || q.MIDs[0] != testMid || q.Quality != "auto" || q.Op == "session" && q.VID != testVideo {
			t.Error("unrecognized lookup")
		}
		return videoResult(q)
	})
	p, item := videoPlayer(t)
	s := selectVideo(t, p)
	read, tv, phone := videoRequestFor(t, p, s)
	if read(phone, "0.8.0", s.MV).Code != 403 || read(tv, "0.7.1", s.MV).Code == 200 || read(tv, "0.8.0", strings.Repeat("e", 24)).Code == 200 || grants.Load() != 0 {
		t.Fatal("access without current TV")
	}
	resp := read(tv, "0.8.0", s.MV)
	var g videoGrant
	if resp.Code != 200 || json.Unmarshal(resp.Body.Bytes(), &g) != nil || g.URL != testGrant().URL || g.ID != s.MV || g.VID != "" || grants.Load() != 1 {
		t.Fatal("session not isolated", resp.Code)
	}
	b, _ := json.Marshal(s)
	if strings.Contains(string(b), "https://") || strings.Contains(string(b), testVideo) || strings.Contains(string(b), testMid) {
		t.Fatal("grant in room")
	}
	pos := int64(-1800)
	change := Action{Action: "mvOffset", MVOffset: &pos, EntryID: s.Current.EntryID}
	n, err := p.operation(t.Context(), change, "offset")
	if err != nil || n.MVOffset != pos || n.Position < s.Position || n.LyricOffset != 0 {
		t.Fatal("picture shift", err)
	}
	pos = 31000
	if _, err = p.operation(t.Context(), change, "bounds"); err == nil {
		t.Fatal("oversize offset")
	}
	if err = p.refresh(t.Context(), true); err != nil || p.room.State.MVOffset != -1800 {
		t.Fatal("offset lost")
	}
	item.Entry = "other"
	if read(tv, "0.8.0", s.MV).Code == 200 {
		t.Fatal("stale underlying queue item")
	}
	item.Entry = s.Current.EntryID
	off, err := p.operation(t.Context(), Action{Action: "mv", EntryID: item.Entry}, "off")
	if err != nil || off.MVOnline || off.MV != "" || read(tv, "0.8.0", s.MV).Code == 200 {
		t.Fatal("retired session accepted")
	}
}
func TestMVStaleReply(t *testing.T) {
	started, finish := make(chan struct{}), make(chan struct{})
	fakeVideoSocket(t, func(q videoRequest) videoResponse {
		if q.Op == "session" {
			close(started)
			select {
			case <-finish:
			case <-t.Context().Done():
			}
		}
		return videoResult(q)
	})
	p, _ := videoPlayer(t)
	s := selectVideo(t, p)
	read, tv, _ := videoRequestFor(t, p, s)
	result := make(chan int, 1)
	go func() { result <- read(tv, "0.8.0", s.MV).Code }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("grant did not start")
	}
	for i := 0; i < 2; i++ {
		if _, e := p.operation(context.Background(), Action{Action: "mv", EntryID: s.Current.EntryID}, randomID()); e != nil {
			t.Fatal(e)
		}
	}
	close(finish)
	select {
	case code := <-result:
		if code == 200 {
			t.Fatal("stale grant")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("deadlock")
	}
}
func TestMVProbeAndSessionInput(t *testing.T) {
	ref := videoRef{source: "qqmusic--fixture", mid: testMid, vid: testVideo}
	for _, raw := range []string{"http://video.qq.com/a", "https://qq.com.attacker.invalid/file.mp4", "https://invalid@mv.qq.com/test", "https://mv.qq.com:8080/a", "https://127.0.0.1/v", "https://test.qq.com/v#key"} {
		g := testGrant()
		g.URL = raw
		if g.valid(ref) {
			t.Fatal("invalid host")
		}
	}
	g := testGrant()
	g.VID = "different"
	if g.valid(ref) {
		t.Fatal("wrong video")
	}
	p, entry := videoPlayer(t)
	p.room.tvVersion = "0.7.1"
	if p.canProbeLocked() {
		t.Fatal("legacy TV")
	}
	entry.Media.Links = append(entry.Media.Links, entry.Media.Links[0])
	if recordingRef(entry.Media).mid != "" {
		t.Fatal("ambiguous source")
	}
	for _, id := range []string{"https://injected.invalid/", testMid, testVideo, ""} {
		if ok, _ := p.checkVideo(t.Context(), id); ok {
			t.Fatal("client-provided identifiers allowed")
		}
	}
}
func TestMVPrivateData(t *testing.T) {
	fakeVideoSocket(t, videoResult)
	p, _ := videoPlayer(t)
	s := selectVideo(t, p)
	raw, e := p.room.encoded()
	if e != nil || strings.Contains(string(raw), s.MV) || strings.Contains(string(raw), testMid) {
		t.Fatal("video selection persisted")
	}
	read, tv, _ := videoRequestFor(t, p, s)
	other := &room{changed: make(chan struct{})}
	p.h.sessions[digest(tv)] = access{room: other, tv: true, expires: time.Now().Add(time.Hour).UnixMilli()}
	if resp := read(tv, "0.8.0", s.MV); resp.Code == 200 {
		t.Fatal("different room")
	}
	p.h.sessions[digest(tv)] = access{room: p.room, tv: true, expires: time.Now().Add(-time.Second).UnixMilli()}
	if resp := read(tv, "0.8.0", s.MV); resp.Code != 401 {
		t.Fatal("expired")
	}
}

func TestVideoHealthReports(t *testing.T) {
	fakeVideoSocket(t, videoResult)
	p, item := videoPlayer(t)
	s := selectVideo(t, p)
	r := p.room
	h := p.h
	if h.movieReportLocked(r, s.MV, Action{Action: "ready", EntryID: "expired"}) {
		t.Fatal("old entry")
	}
	if h.movieReportLocked(r, s.MV, Action{Action: "untrusted", EntryID: item.Entry}) {
		t.Fatal("untrusted action")
	}
	clock := r.Clock
	if !h.movieReportLocked(r, s.MV, Action{Action: "denied", EntryID: item.Entry}) || r.State.MVStatus != "平台未允许播放此 MV" {
		t.Fatal("lost provider denial")
	}
	if !h.movieReportLocked(r, s.MV, Action{Action: "decoder", EntryID: item.Entry}) || r.State.MVStatus == "" {
		t.Fatal("no error")
	}
	if !h.movieReportLocked(r, s.MV, Action{Action: "ready", EntryID: item.Entry}) || r.State.MVStatus != "" || r.Clock != clock {
		t.Fatal("bad recovery")
	}
}

func TestVideoBrowserToTV(t *testing.T) {
	fakeVideoSocket(t, videoResult)
	p, item := videoPlayer(t)
	h := p.h
	h.library = p.m
	tv, remote := randomID(), randomID()
	for tok, role := range map[string]bool{tv: true, remote: false} {
		h.sessions[digest(tok)] = access{p.room, role, time.Now().Add(time.Hour).UnixMilli()}
	}
	routes := h.routes(ui, ui, "")
	api := func(method, path, token, version, body string, status int) string {
		t.Helper()
		q := httptest.NewRequest(method, "/api/"+path, strings.NewReader(body))
		q.Header.Set("Authorization", "Bearer "+token)
		q.Header.Set("Content-Type", "application/json")
		if version != "" {
			q.Header.Set("X-StarMic-Version", version)
		}
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, q)
		if status != w.Code {
			t.Fatal(path, w.Code)
		}
		if !strings.HasSuffix(path, "/session") && (strings.Contains(w.Body.String(), testMid) || strings.Contains(w.Body.String(), testVideo) || strings.Contains(w.Body.String(), "fixture.video.qq.com")) {
			t.Fatal("private fields in shared state")
		}
		return w.Body.String()
	}
	search := func() Song {
		t.Helper()
		var s Results
		if json.Unmarshal([]byte(api("GET", "search?q=sample", remote, "", "", 200)), &s) != nil || len(s.Songs) != 1 {
			t.Fatal("invalid search")
		}
		return s.Songs[0]
	}
	api("GET", "state", tv, "0.7.1", "", 200)
	if row := search(); row.MVAvailable || row.MVProbe {
		t.Fatal("legacy TV offered remote content")
	}
	api("GET", "state", tv, "0.8.0", "", 200)
	row := search()
	if !row.MVProbe {
		t.Fatal("new TV missing probe")
	}
	check := api("POST", "mv/check", remote, "", `{"id":"`+row.ID+`","requestId":"check"}`, 200)
	if !strings.Contains(check, `"available":true`) {
		t.Fatal("unable to probe")
	}
	enqueue := `{"id":"` + row.ID + `","mv":true,"requestId":"queue1"}`
	var playing State
	if json.Unmarshal([]byte(api("POST", "queue", remote, "", enqueue, 200)), &playing) != nil || !playing.MVOnline {
		t.Fatal("not queued")
	}
	for i := 0; i < 2; i++ {
		if err := p.refresh(t.Context(), false); err != nil {
			t.Fatal(err)
		}
	}
	if playing.MV != p.room.State.MV {
		t.Fatal("selection lost after poll")
	}
	path := "tv/mv/" + playing.MV
	api("GET", path, remote, "", "", 403)
	api("GET", path, tv, "0.8.0", "", 404)
	api("GET", path+"/session", remote, "0.8.0", "", 403)
	api("GET", path+"/session", tv, "0.8.0", "", 200)
	api("POST", path+"/report", remote, "", `{"action":"ready","entryId":"qentry"}`, 403)
	api("POST", path+"/report", tv, "0.8.0", `{"action":"denied","entryId":"qentry"}`, 200)
	if !strings.Contains(api("GET", "state", remote, "", "", 200), "平台未允许播放") {
		t.Fatal("denial not visible")
	}
	api("POST", path+"/report", tv, "0.8.0", `{"action":"ready","entryId":"qentry"}`, 200)
	result := api("POST", "control", remote, "", `{"action":"mvOffset","entryId":"qentry","mvOffsetMs":-2200,"requestId":"o1"}`, 200)
	if !strings.Contains(result, `"mvOffsetMs":-2200`) {
		t.Fatal("offset")
	}
	item.Entry = "new-entry"
	p.lyricsID = item.Entry
	p.videoScan = item.Entry
	if err := p.refresh(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	if p.room.State.MV != "" || p.room.State.MVOffset != 0 {
		t.Fatal("previous entry affected re-added recording")
	}
	api("GET", path+"/session", tv, "0.8.0", "", 403)
}

func TestMVDisabledAndMetadataOnly(t *testing.T) {
	p, item := videoPlayer(t)
	t.Setenv("STARMIC_VIDEO_SOCKET", filepath.Join(t.TempDir(), "fixture"))
	if !p.canProbeLocked() {
		t.Fatal("expected connected video-capable room")
	}
	p.h.admin = &adminState{}
	prefs := defaultPreferences()
	prefs.OnlineMV = false
	p.h.admin.prefs.Store(&prefs)
	songs, e := p.search(t.Context(), "fixture", 0)
	if e != nil || len(songs.Songs) != 1 || songs.Songs[0].MVProbe || songs.Songs[0].MVAvailable {
		t.Fatal("ordinary audio should remain usable")
	}
	if p.h.videoStatus(t.Context()) != "disabled" {
		t.Fatal("unexpected video state")
	}
	if ok, _ := p.checkVideo(t.Context(), songs.Songs[0].ID); ok {
		t.Fatal("disabled")
	}
	if _, e := p.operation(t.Context(), Action{Action: "add", ID: songs.Songs[0].ID, MV: true}, "add"); e == nil {
		t.Fatal("disabled MV accepted")
	}
	item.Media.Playable = false
	if recordingRef(item.Media).mid != "" {
		t.Fatal("not playable")
	}
}

func TestMVClipAssignedToLaterQueueSlot(t *testing.T) {
	p, item := videoPlayer(t)
	t.Setenv("STARMIC_VIDEO_SOCKET", filepath.Join(t.TempDir(), "fixture"))
	if !p.canProbeLocked() {
		t.Fatal("expected connected video-capable room")
	}
	older := *item
	older.Entry = "previous"
	p.items = []maItem{older}
	ref := recordingRef(item.Media)
	ref.vid = testVideo
	p.rememberVideoLocked(ref)
	p.items = append(p.items, *item)
	song := asSong(&older)
	vid := ""
	p.videoScan = older.Entry
	p.resolveVideoLocked(maQueue{Items: 2, Current: &older}, &song, &vid)
	if vid != "" || p.room.mvChoices[older.Entry] || !p.room.mvChoices[item.Entry] {
		t.Fatal("queued clip reassigned to previous entry")
	}
	song = asSong(item)
	p.resolveVideoLocked(maQueue{Items: 2, Current: item}, &song, &vid)
	if !mvMediaID.MatchString(vid) || !song.MVAvailable || p.room.selected != ref {
		t.Fatal("lost queued clip")
	}
}

func TestMVInitialQueueDelay(t *testing.T) {
	p, item := videoPlayer(t)
	t.Setenv("STARMIC_VIDEO_SOCKET", filepath.Join(t.TempDir(), "fixture"))
	ref := recordingRef(item.Media)
	ref.vid = testVideo
	p.rememberVideoLocked(ref)
	var clip string
	p.resolveVideoLocked(maQueue{}, nil, &clip)
	if p.room.pendingVideos[ref.mid].ref != ref || p.room.selected.vid != "" {
		t.Fatal("early poll consumed an unassigned selection")
	}
	p.items = []maItem{*item}
	s := asSong(item)
	p.resolveVideoLocked(maQueue{Current: item, Items: 1}, &s, &clip)
	if clip == "" || p.room.selected != ref || !p.room.mvChoices[item.Entry] || len(p.room.pendingVideos) != 0 {
		t.Fatal("first item failed to acquire its own selection")
	}
	p.items = nil
	p.rememberVideoLocked(ref)
	p.resolveVideoLocked(maQueue{Ended: true}, nil, &clip)
	if len(p.room.pendingVideos) != 0 || p.room.selected.vid != "" {
		t.Fatal("ended queue retained video")
	}
	p.room.pendingVideos[ref.mid] = queuedVideo{ref: ref, until: time.Now().Add(-time.Second)}
	p.resolveVideoLocked(maQueue{}, nil, &clip)
	if len(p.room.pendingVideos) != 0 {
		t.Fatal("expired choice remained")
	}
}

func TestMVLookupRecoveryAndRevocation(t *testing.T) {
	var available atomic.Bool
	fakeVideoSocket(t, func(q videoRequest) videoResponse {
		if available.Load() {
			return videoResult(q)
		}
		return videoResponse{Items: map[string]videoGrant{}}
	})
	p, item := videoPlayer(t)
	p.videoScan = item.Entry
	if err := p.refresh(t.Context(), true); err != nil || p.room.State.Current.MVAvailable {
		t.Fatal("unexpected initial availability")
	}
	songs, err := p.search(t.Context(), "fixture", 0)
	if err != nil || len(songs.Songs) != 1 {
		t.Fatal("missing song")
	}
	available.Store(true)
	if err = p.probeTickets(t.Context(), songs.Songs); err != nil || !songs.Songs[0].MVAvailable {
		t.Fatal("manual discovery missed")
	}
	if err = p.refresh(t.Context(), true); err != nil || !p.room.State.Current.MVAvailable || p.room.State.MV != "" {
		t.Fatal("lookup should expose a toggle without starting video")
	}
	available.Store(false)
	if err = p.probeTickets(t.Context(), songs.Songs); err != nil || songs.Songs[0].MVAvailable || p.tickets[songs.Songs[0].ID].ref.vid != "" {
		t.Fatal("unavailable result reused a positive ticket")
	}
}

func TestMVAddressShape(t *testing.T) {
	root := "https://media.fixture.qq.com/"
	for _, suffix := range []string{"", "?unused=1", "/", "../a.mp4", "folder/", "video/./item.mp4", "%2e", "%2e%2e/path.mp4", "%2f", "%00", "%5c", "clip\\x.mp4", "a#fragment", "a|b", "a?b=%zz", "a?q=hello world"} {
		if completeVideoURL(root + suffix) {
			t.Errorf("invalid address shape accepted (%q)", suffix)
		}
	}
	for _, raw := range []string{"https://-media.qq.com/x", "https://media-.qq.com/x", "https://bad.qq.com.example.org/a.mp4", "https://media.qq.com:8888/a.mp4", "http://media.qq.com/movie.mp4"} {
		if completeVideoURL(raw) {
			t.Errorf("bad hostname allowed: %q", raw)
		}
	}
	if !completeVideoURL(root + "v/sample.mp4?user=unit%2Bcase&hint=123%2F456") {
		t.Fatal("legitimate URL rejected")
	}
}

func TestMVRejectBareOrigin(t *testing.T) {
	fakeVideoSocket(t, func(q videoRequest) videoResponse {
		row := videoResult(q)
		if q.Op == "session" {
			entry := row.Items[testMid]
			entry.URL = "https://media.fixture.qq.com/"
			row.Items[testMid] = entry
		}
		return row
	})
	p, _ := videoPlayer(t)
	s := selectVideo(t, p)
	read, tv, _ := videoRequestFor(t, p, s)
	p.h.admin = &adminState{}
	resp := read(tv, "0.8.0", s.MV)
	if resp.Code != 502 || !strings.Contains(resp.Body.String(), "更新视频助手") || strings.Contains(resp.Body.String(), "https:") || p.room.State.MVReady {
		t.Fatal("bare CDN address returned to the TV")
	}
	if len(p.h.admin.logs) != 1 || strings.Contains(p.h.admin.logs[0].Message, "qq.com") {
		t.Fatal("invalid log")
	}
}
func TestMVReportTransitions(t *testing.T) {
	fakeVideoSocket(t, videoResult)
	p, item := videoPlayer(t)
	s := selectVideo(t, p)
	r := p.room
	if s.MVReady {
		t.Fatal("selection alone is not a visible frame")
	}
	read, tv, _ := videoRequestFor(t, p, s)
	h := p.h
	emit := func(action string) bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.movieReportLocked(r, s.MV, Action{Action: action, EntryID: item.Entry})
	}
	clock := r.Clock
	if read(tv, "0.8.0", s.MV).Code != 200 || r.State.MVReady {
		t.Fatal("grant alone is not a visible frame")
	}
	if !emit("ready") || !r.State.MVReady || r.State.MVStatus != "" {
		t.Fatal("frame report lost")
	}
	if err := p.refresh(t.Context(), true); err != nil || !r.State.MVReady {
		t.Fatal("poll lost frame state")
	}
	if read(tv, "0.8.1", s.MV).Code != 200 || r.State.MVReady {
		t.Fatal("renewed attempt inherited frame")
	}
	clock = r.Clock
	for _, stage := range []string{"sessionInvalid", "sessionHttp", "sessionStale", "tls", "range", "codec", "timeout", "session", "network", "decoder", "denied", "failed"} {
		if !emit(stage) || r.State.MVStatus == "" || r.State.MVReady || r.Clock != clock {
			t.Fatal("missing or disruptive feedback", stage)
		}
	}
	if emit("https://fixture.invalid") {
		t.Fatal("accepts arbitrary device message")
	}
	if read(tv, "0.8.1", s.MV).Code != 200 || r.State.MVStatus != "" || r.State.MVReady {
		t.Fatal("stale error on retry")
	}
	if !emit("ready") || !r.State.MVReady {
		t.Fatal("missing recovery")
	}
	next, err := p.operation(t.Context(), Action{Action: "mv", EntryID: item.Entry}, "close-video")
	if err != nil || next.MVReady || next.MVOnline || next.MVStatus != "" || emit("ready") {
		t.Fatal("closed selection accepted picture feedback")
	}
}

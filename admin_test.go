package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAdminIsolationAndPreferences(t *testing.T) {
	f := setup(t)
	d := t.TempDir()
	secret := randomID()
	path := filepath.Join(d, "password")
	if err := os.WriteFile(path, []byte(secret), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STARMIC_ADMIN_PASSWORD_FILE", path)
	t.Setenv("STARMIC_SUPERVISE", "0")
	t.Setenv("STARMIC_RELEASE_DIR", "")
	var err error
	f.admin, err = newAdmin(f.hub)
	if err != nil {
		t.Fatal(err)
	}
	web, _ := fs.Sub(ui, "web")
	handler := f.routes(web, web, "")
	call := func(op, token, body string, expected int, proxied bool) string {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		r := httptest.NewRequest(method, f.origin+"/api/admin/"+op, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:40800"
		r.Header.Set("Content-Type", "application/json")
		if proxied {
			r.Header.Set("X-Forwarded-For", "127.0.0.1")
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != expected || strings.Contains(w.Body.String(), secret) {
			t.Fatalf("%s status %d", op, w.Code)
		}
		return w.Body.String()
	}
	r := httptest.NewRequest("GET", f.origin+"/admin/", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "adminLogin") {
		t.Fatal("missing admin page")
	}
	tv, ph := f.pairTV(t, true)
	call("status", tv.Token, "", 401, false)
	call("settings", ph.Token, "{}", 401, false)
	call("login", "", "{}", 401, false)
	payload := `{"password":"` + secret + `"}`
	call("login", "", payload, 403, true)
	call("login", "", payload, 401, false)
	call("setup", "", `{"code":"wrong","password":"fixture-only-123"}`, 400, false)
	code, err := os.ReadFile(filepath.Join(d, "admin-setup-code"))
	if err != nil || len(code) != 8 {
		t.Fatal("setup code missing")
	}
	var first struct{ Token string }
	setupBody := `{"code":"` + string(code) + `","password":"fixture-only-123"}`
	if json.Unmarshal([]byte(call("setup", "", setupBody, 200, false)), &first) != nil || first.Token == "" {
		t.Fatal("setup failed")
	}
	if _, err = os.Stat(filepath.Join(d, "admin-setup-code")); !os.IsNotExist(err) {
		t.Fatal("setup file retained")
	}
	call("setup", "", setupBody, 409, false)
	call("password", "", `{}`, 401, false)
	call("password", first.Token, `{"current":"incorrect","password":"other-fixture"}`, 400, false)
	call("password", first.Token, `{"current":"fixture-only-123","password":"other-fixture"}`, 200, false)
	call("status", first.Token, "", 401, false)
	call("login", "", `{"password":"fixture-only-123"}`, 401, false)
	payload = `{"password":"other-fixture"}`
	var login struct{ Token string }
	if json.Unmarshal([]byte(call("login", "", payload, 200, false)), &login) != nil || login.Token == "" {
		t.Fatal("login failed")
	}
	call("disconnect", login.Token, "{}", 400, false)
	call("install", login.Token, "{}", 409, false)
	call("settings", login.Token, `{"quality":"bogus"}`, 400, false)
	call("settings", login.Token, `{"volume":44,"quality":"720p","mvEnabled":true,"autoTV":false,"lyrics":"library"}`, 200, false)
	if !strings.Contains(call("status", login.Token, "", 200, false), `"volume":44`) {
		t.Fatal("save failed")
	}
	call("logout", login.Token, "{}", 200, false)
	call("status", login.Token, "", 401, false)
	copy, e := newAdmin(f.hub)
	if e != nil || copy.prefs.Load().Volume != 44 || !copy.credentials.matches("other-fixture") || copy.credentials.matches(secret) {
		t.Fatal("not persisted", e)
	}
}

func TestRoomMVRangeAndControls(t *testing.T) {
	dir := t.TempDir()
	writeMVHeader(t, dir, "sample.mp4")
	writeMVIndex(t, dir, mvManifestRow{File: "sample.mp4", SongMID: "001TestA123456", Quality: "720p", OffsetMs: 100})
	track := newLyricFixture(t)
	track.Playable = true
	item := maItem{Entry: "entry", Media: track}
	p := fixturePlayer(t, func(c mockCall) any {
		switch c.Command {
		case "music/search":
			return map[string]any{"tracks": []*maTrack{track}}
		case "player_queues/autoplay", "player_queues/play_media":
			return nil
		case "player_queues/get":
			return maQueue{ID: "out", Status: "playing", Items: 1, Current: &item}
		case "player_queues/items":
			return []maItem{item}
		default:
			t.Fatalf("unexpected MA call %s", c.Command)
		}
		return nil
	})
	p.lyricsID = item.Entry
	h := p.h
	h.mv, _ = loadMV(dir)
	songs, err := p.search(t.Context(), "test", 0)
	if err != nil || len(songs.Songs) != 1 || !songs.Songs[0].MVAvailable {
		t.Fatal("MV match failed", err)
	}
	s, e := p.operation(t.Context(), Action{Action: "add", MV: true, ID: songs.Songs[0].ID}, "first")
	if e != nil || s.MV == "" || s.MVOffset != 100 || s.Current == nil {
		t.Fatal("MV missing", e)
	}
	tv := randomID()
	phone := randomID()
	for key, isTV := range map[string]bool{tv: true, phone: false} {
		h.sessions[digest(key)] = access{p.room, isTV, time.Now().Add(time.Hour).UnixMilli()}
	}
	handler := h.routes(ui, ui, "")
	check := func(token, id string, status int) {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/tv/mv/"+id, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Range", "bytes=4-7")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status || status == 206 && (!bytes.Equal(w.Body.Bytes(), []byte("ftyp")) || w.Header().Get("Content-Range") != "bytes 4-7/20" || w.Header().Get("Content-Type") != "video/mp4") {
			t.Fatal(w.Code, w.Header())
		}
	}
	check(tv, s.MV, 206)
	check(phone, s.MV, 403)
	check(tv, "unrelated", 404)
	if _, err = p.operation(t.Context(), Action{Action: "mv", EntryID: "wrong"}, "stale"); err != errStale {
		t.Fatal("stale MV")
	}
	off, err := p.operation(t.Context(), Action{Action: "mv", EntryID: item.Entry}, "off")
	if err != nil || off.MV != "" {
		t.Fatal(err)
	}
	check(tv, s.MV, 404)
	h.rooms["fixture"] = p.room
	if h.idleForUpdate(t.Context()) {
		t.Fatal("active room treated as idle")
	}
}
func TestIdleGuardAndManifestSafety(t *testing.T) {
	f := setup(t)
	r := &room{}
	r.State.Connected = true
	r.State.Paused = true
	r.State.Current = &Song{Title: "calibration"}
	f.rooms["test"] = r
	if f.idleForUpdate(t.Context()) {
		t.Fatal("paused room allowed activation")
	}
	r.State.Current = nil
	if !f.idleForUpdate(t.Context()) {
		t.Fatal("idle room blocked")
	}
	f.writing = 1
	if f.idleForUpdate(t.Context()) {
		t.Fatal("concurrent operation")
	}
	if compareVersion("0.10.0", "0.9.9") <= 0 || compareVersion("../1", "0.1.0") != 0 {
		t.Fatal("bad semver")
	}
	if _, e := verifyRelease([]byte(`{}`), make([]byte, 64)); e == nil {
		t.Fatal("bad signature")
	}
	if _, e := verifiedSlot(t.TempDir(), "../anything"); e == nil {
		t.Fatal("bad slot")
	}
	for _, url := range []string{"http://github.com/a", "https://example.invalid/", "https://github.com.example.org/"} {
		r := httptest.NewRequest("GET", url, nil)
		if releaseClient().CheckRedirect(r, nil) == nil {
			t.Fatal("unsafe redirect")
		}
	}
}

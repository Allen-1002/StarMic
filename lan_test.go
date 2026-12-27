package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func homeFixture(t *testing.T) *fixture {
	f := setup(t)
	f.origin = "http://10.23.45.42:9321"
	var err error
	f.lan, err = parseHomeNetwork("10.23.45.0/24", f.origin)
	if err != nil {
		t.Fatal(err)
	}
	f.library = &musicLibrary{label: "QQ 音乐", domain: "qqmusic", pinHash: digest("01234567")}
	return f
}
func (f *fixture) homeCall(t *testing.T, path, body, ip string, headers map[string]string, code int) []byte {
	t.Helper()
	method := "GET"
	if body != "" {
		method = "POST"
	}
	r := httptest.NewRequest(method, f.origin+path, strings.NewReader(body))
	r.RemoteAddr = ip + ":4567"
	r.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		if k == "Host" {
			r.Host = v
		} else {
			r.Header.Set(k, v)
		}
	}
	w := httptest.NewRecorder()
	f.ServeHTTP(w, r)
	if w.Code != code {
		t.Fatalf("%s returned %d instead of %d", path, w.Code, code)
	}
	return w.Body.Bytes()
}
func TestTrustBoundary(t *testing.T) {
	f := homeFixture(t)
	if f.lan.target().String() != "10.23.45.255:39321" {
		t.Fatal("broadcast")
	}
	for _, cidr := range []string{"0.0.0.0/0", "192.168.0.0/10", "10.0.0.0/24", "10.23.45.1/24", "10.23.45.42/32"} {
		if _, e := parseHomeNetwork(cidr, f.origin); e == nil {
			t.Fatal(cidr)
		}
	}
	for _, ip := range []string{"10.23.46.7", "203.0.113.10", "127.0.0.1"} {
		f.homeCall(t, "/api/tv", "{}", ip, nil, 403)
		f.homeCall(t, "/api/tv", `{"pin":"01234567"}`, ip, nil, 200)
	}
	for _, h := range []map[string]string{{"X-Forwarded-For": "10.23.45.7"}, {"Forwarded": "for=10.23.45.7"}, {"Host": "other.invalid"}, {"Origin": f.origin}} {
		f.homeCall(t, "/api/tv", "{}", "10.23.45.2", h, 403)
	}
}
func TestLANDiscoveryAndQR(t *testing.T) {
	f := homeFixture(t)
	var tv testRoom
	const ip = "10.23.45.23"
	create := func() *room {
		raw := f.homeCall(t, "/api/tv", "{}", ip, nil, 200)
		if e := json.Unmarshal(raw, &tv); e != nil {
			t.Fatal(e)
		}
		rm := f.sessions[digest(tv.Token)].room
		rm.player = &maPlayer{}
		return rm
	}
	choices := func(ip string) []roomListing {
		b := f.homeCall(t, "/api/rooms", "", ip, nil, 200)
		if tv.Code != "" && (bytes.Contains(b, []byte(tv.Token)) || bytes.Contains(b, []byte(`"code"`))) {
			t.Fatal("leaked credentials")
		}
		var v struct{ Rooms []roomListing }
		if json.Unmarshal(b, &v) != nil {
			t.Fatal("invalid")
		}
		return v.Rooms
	}
	if len(choices(ip)) != 0 {
		t.Fatal("empty")
	}
	r1 := create()
	rooms := choices(ip)
	if len(rooms) != 1 || rooms[0].Name != tv.State.RoomName || len(choices("10.0.0.12")) > 0 {
		t.Fatal("visibility")
	}
	req := `{"roomId":"` + rooms[0].ID + `"}`
	var ph testRoom
	if json.Unmarshal(f.homeCall(t, "/api/join", req, ip, nil, 200), &ph) != nil || ph.State.RoomName != tv.State.RoomName {
		t.Fatal("join")
	}
	f.homeCall(t, "/api/join", req, "10.0.0.12", nil, 404)
	f.check(t, "/api/tv/connect", ph.Token, Action{Action: "logout"}, 403, nil)
	qr := f.do("/api/room/qr", ph.Token, nil)
	if qr.Header().Get("X-Expires-In") == "" || qr.Header().Get("Content-Type") != "image/png" || !bytes.HasPrefix(qr.Body.Bytes(), []byte("\x89PNG")) {
		t.Fatal("missing invite")
	}
	f.check(t, "/api/room/qr", "", nil, 401, nil)
	create()
	if len(choices(ip)) != 2 {
		t.Fatal("two TVs")
	}
	r1.player = nil
	if len(choices(ip)) != 1 {
		t.Fatal("offline TV")
	}
	f.homeCall(t, "/api/join", req, ip, nil, 404)
}
func TestLogoutTVOnlyAndRevoke(t *testing.T) {
	f := homeFixture(t)
	var removed atomic.Bool
	svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Command string
			Args    map[string]any
		}
		_ = json.NewDecoder(r.Body).Decode(&v)
		switch v.Command {
		case "config/providers":
			if v.Args["include_values"] != false || v.Args["provider_domain"] != "qqmusic" {
				t.Error("unsafe selection")
			}
			if removed.Load() {
				reply(w, []string{})
				return
			}
			reply(w, []map[string]string{{"domain": "other", "instance_id": "no"}, {"domain": "qqmusic", "instance_id": "fixture"}})
		case "config/providers/remove":
			if v.Args["instance_id"] != "fixture" {
				t.Error("wrong instance")
			}
			removed.Store(true)
			reply(w, nil)
		default:
			t.Error(v.Command)
		}
	}))
	defer svc.Close()
	f.library.baseURL = svc.URL
	f.library.transport = svc.Client()
	var tv testRoom
	_ = json.Unmarshal(f.homeCall(t, "/api/tv", "{}", "10.23.45.4", nil, 200), &tv)
	r := f.sessions[digest(tv.Token)].room
	r.State.CanLogout = true
	r.State.OutputReady = true
	r.State.Current = &Song{ID: "old"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r.player = &maPlayer{room: r, h: f.hub, m: f.library, cancel: cancel}
	var phone testRoom
	f.check(t, "/api/join", "", map[string]string{"code": tv.Code}, 200, &phone)
	f.check(t, "/api/tv/connect", phone.Token, Action{Action: "logout"}, 403, nil)
	if removed.Load() {
		t.Fatal("untrusted logout")
	}
	var res connectResult
	f.check(t, "/api/tv/connect", tv.Token, Action{Action: "logout"}, 200, &res)
	if res.Status != "disconnected" || !removed.Load() || r.State.Current != nil || r.State.OutputReady || !r.State.CanConnect {
		t.Fatal("logout failed")
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Error("old output left active")
	}
}

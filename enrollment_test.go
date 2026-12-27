package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOnlyBoundTVCanConnect(t *testing.T) {
	f := setup(t)
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, image.NewGray(image.Rect(0, 0, 96, 96))); err != nil {
		t.Fatal(err)
	}
	qr := base64.StdEncoding.EncodeToString(pngBuf.Bytes())
	active := false
	aborted := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture-only" {
			t.Error("no auth")
		}
		var req struct {
			Command string
			Args    map[string]string
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			t.Error("malformed")
			return
		}
		switch req.Command {
		case "providers":
			reply(w, []map[string]any{{"domain": "qqmusic", "available": active}})
		case "config/providers/setup", "config/flows/get":
			if req.Command == "config/providers/setup" && req.Args["provider_domain"] != "qqmusic" {
				t.Error("wrong provider")
			}
			if req.Command == "config/flows/get" && req.Args["flow_id"] != "test-flow" {
				t.Error("wrong flow")
			}
			if active {
				reply(w, map[string]string{"type": "finish", "result": "must-not-pass-to-tv"})
				return
			}
			reply(w, map[string]string{"type": "progress", "step_id": "scan_qr", "flow_id": "test-flow", "image": "data:image/png;base64," + qr, "other": "must-not-pass-to-tv"})
		case "config/flows/abort":
			aborted = true
			reply(w, nil)
		default:
			t.Error("unknown call")
		}
	}))
	defer srv.Close()
	f.library = &musicLibrary{domain: "qqmusic", label: "QQ 音乐", token: "fixture-only", pinHash: digest("12341234"), baseURL: srv.URL, transport: srv.Client()}
	var tv, phone, guest testRoom
	f.check(t, "/api/tv", "", map[string]string{"pin": "12341234"}, 200, &tv)
	f.check(t, "/api/tv", "", map[string]string{"pin": "12341234"}, 200, &guest)
	f.check(t, "/api/join", "", map[string]string{"code": tv.Code}, 200, &phone)
	f.check(t, "/api/tv/connect", phone.Token, Action{Action: "start"}, 403, nil)
	start := f.do("/api/tv/connect", tv.Token, Action{Action: "start"})
	if start.Code != 200 || !bytes.Contains(start.Body.Bytes(), []byte(qr)) || bytes.Contains(start.Body.Bytes(), []byte("test-flow")) || bytes.Contains(start.Body.Bytes(), []byte("must-not-pass")) {
		t.Error("consent boundary")
	}
	var denied connectResult
	f.check(t, "/api/tv/connect", guest.Token, Action{Action: "poll"}, 200, &denied)
	if denied.Status != "error" || denied.Image != "" {
		t.Error("cross-room response")
	}
	out := f.do("/api/state", phone.Token, nil)
	if bytes.Contains(out.Body.Bytes(), []byte(qr)) {
		t.Error("QR in room state")
	}
	f.check(t, "/api/tv/connect", tv.Token, Action{Action: "cancel"}, 200, nil)
	if !aborted {
		t.Error("flow not cancelled")
	}
	f.check(t, "/api/tv/connect", tv.Token, Action{Action: "start"}, 200, nil)
	active = true
	var result connectResult
	f.check(t, "/api/tv/connect", tv.Token, Action{Action: "poll"}, 200, &result)
	if result.Status != "connected" || result.Image != "" || f.enrollment.id != "" {
		t.Error("consent status or cleanup")
	}
}
func TestOnlySafeConsentImage(t *testing.T) {
	for _, v := range []string{"http://untrusted.invalid", "data:text/plain;base64,dGVzdA==", "data:image/png;base64,garbage"} {
		if scanPNG(v) != "" {
			t.Error("bad QR accepted")
		}
	}
}
func TestLastTrackDuringTransition(t *testing.T) {
	f := setup(t)
	now := time.Now().UnixMilli()
	op := make(chan string, 2)
	svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Command string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Command == "player_queues/get" && len(op) == 0 {
			reply(w, map[string]any{"current_index": 2, "items": 3, "current_item": map[string]string{"queue_item_id": "last"}, "next_item": map[string]string{"queue_item_id": "stale"}})
		} else if req.Command == "player_queues/get" {
			reply(w, map[string]any{"queue_id": "q", "state": "idle", "items": 0})
		} else {
			op <- req.Command
			reply(w, nil)
		}
	}))
	defer svc.Close()
	room := &room{Record: Record{State: State{Mode: libraryMode, Current: &Song{EntryID: "last"}, Connected: true, OutputReady: true}, Clock: now}, changed: make(chan struct{})}
	p := &maPlayer{h: f.hub, m: &musicLibrary{transport: svc.Client(), baseURL: svc.URL}, room: room, queueID: "q", lastSource: time.Now()}
	room.player = p
	state, err := p.operation(t.Context(), Action{Action: "next", EntryID: "last"}, "u")
	if err != nil || state.Current != nil || len(op) != 1 || <-op != "player_queues/clear" {
		t.Error("last next did not clear")
	}
}

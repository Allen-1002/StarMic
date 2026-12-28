package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type testRoom struct {
	Token, Code, JoinURL string
	State                State
}
type fixture struct {
	*hub
	http.Handler
}

func setup(t *testing.T) *fixture {
	t.Helper()
	h, e := openHub(filepath.Join(t.TempDir(), "db"), "http://localhost:9321", true)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { h.db.Close() })
	return &fixture{h, h.routes(ui, ui, "")}
}
func (f *fixture) do(path, token string, body any) *httptest.ResponseRecorder {
	method := "GET"
	var buf bytes.Buffer
	if body != nil {
		method = "POST"
		_ = json.NewEncoder(&buf).Encode(body)
	}
	r := httptest.NewRequest(method, path, &buf)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	f.ServeHTTP(w, r)
	return w
}
func (f *fixture) check(t *testing.T, path, token string, body any, want int, v any) {
	t.Helper()
	w := f.do(path, token, body)
	if w.Code != want {
		t.Fatalf("%s: %d; want %d", path, w.Code, want)
	}
	if v != nil {
		if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
			t.Fatal(err)
		}
	}
}
func (f *fixture) pairTV(t *testing.T, demo bool) (testRoom, testRoom) {
	t.Helper()
	var tv, ph testRoom
	f.check(t, "/api/tv", "", map[string]bool{"demo": demo}, 200, &tv)
	f.check(t, "/api/join", "", map[string]string{"code": tv.Code}, 200, &ph)
	if len(tv.Code) != 6 || len(tv.Token) != 32 || ph.Token == tv.Token || tv.JoinURL != "http://localhost:9321/#join="+tv.Code {
		t.Fatal("pairing")
	}
	return tv, ph
}
func TestPairingAndPermissions(t *testing.T) {
	f := setup(t)
	tv, p := f.pairTV(t, true)
	f.check(t, "/api/tv/code", p.Token, nil, 403, nil)
	f.check(t, "/api/state", "", nil, 401, nil)
	f.check(t, "/api/player/ended", p.Token, Action{RequestID: "test"}, 403, nil)
	f.check(t, "/api/control", p.Token, Action{Action: "ended", RequestID: "spoof"}, 400, nil)
	qr := f.do("/api/tv/qr", tv.Token, nil)
	if !bytes.HasPrefix(qr.Body.Bytes(), []byte("\x89PNG")) {
		t.Error("invalid QR")
	}
	var fresh testRoom
	f.check(t, "/api/tv/code?renew=1", tv.Token, nil, 200, &fresh)
	f.check(t, "/api/join", "", map[string]string{"code": tv.Code}, 401, nil)
	f.check(t, "/api/join", "", map[string]string{"code": fresh.Code}, 200, nil)
	f.check(t, "/api/state", p.Token, nil, 200, nil)
	f.tick(time.Now().Add(8 * 24 * time.Hour).UnixMilli())
	f.check(t, "/api/state", p.Token, nil, 401, nil)
}
func TestNoFakeProvider(t *testing.T) {
	f := setup(t)
	_, p := f.pairTV(t, false)
	if p.State.Mode != disabledMode {
		t.Fatal("missing credential should not give demo songs")
	}
	f.check(t, "/api/search?q=abc", p.Token, nil, 503, nil)
	f.check(t, "/api/queue", p.Token, Action{ID: "aurora", RequestID: "a"}, 409, nil)
	f.demo = false
	f.check(t, "/api/tv", "", map[string]bool{"demo": true}, 403, nil)
}
func TestQueueAndIdempotency(t *testing.T) {
	f := setup(t)
	tv, p := f.pairTV(t, true)
	_, other := f.pairTV(t, true)
	var s State
	for _, id := range []string{"aurora", "aurora", "ferry", "orbit", "tide"} {
		f.check(t, "/api/queue", p.Token, Action{ID: id, RequestID: id}, 200, &s)
	}
	if len(s.Queue) != 3 || s.Current.ID != "aurora" || len(s.Lyrics) < 2 || s.Vocal {
		t.Fatal("wrong initial state")
	}
	first := s.Current.EntryID
	f.check(t, "/api/queue", p.Token, Action{ID: "postcard", RequestID: "p"}, 409, nil)
	f.check(t, "/api/player/ended", tv.Token, Action{EntryID: first, Instance: s.Instance, RequestID: "early"}, 409, nil)
	for _, op := range []string{"pause", "vocal", "resume"} {
		f.check(t, "/api/control", p.Token, Action{Action: op, EntryID: first, RequestID: op}, 200, &s)
	}
	if s.Paused || !s.Vocal {
		t.Fatal("control not reflected")
	}
	f.check(t, "/api/control", p.Token, Action{Action: "top", EntryID: s.Queue[2].EntryID, RequestID: "top"}, 200, &s)
	f.check(t, "/api/control", p.Token, Action{Action: "remove", EntryID: s.Queue[2].EntryID, RequestID: "remove"}, 200, &s)
	f.check(t, "/api/control", p.Token, Action{Action: "next", EntryID: first, RequestID: "next"}, 200, &s)
	if s.Current.ID != "tide" || len(s.Lyrics) != 0 || len(s.Queue) != 1 {
		t.Fatal("reorder or no lyrics")
	}
	f.check(t, "/api/control", p.Token, Action{Action: "next", EntryID: first, RequestID: "stale"}, 409, nil)
	f.check(t, "/api/control", p.Token, Action{Action: "vocal", EntryID: s.Current.EntryID, RequestID: "voice"}, 409, nil)
	f.check(t, "/api/control", other.Token, Action{Action: "next", EntryID: s.Current.EntryID, RequestID: "x"}, 409, nil)
	var otherState State
	f.check(t, "/api/state", other.Token, nil, 200, &otherState)
	if otherState.Current != nil || len(otherState.Queue) > 0 {
		t.Error("room leak")
	}
}
func TestConcurrentControllers(t *testing.T) {
	f := setup(t)
	tv, p := f.pairTV(t, true)
	var p2 testRoom
	f.check(t, "/api/join", "", map[string]string{"code": tv.Code}, 200, &p2)
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			tok := []string{p.Token, p2.Token}[n%2]
			w := f.do("/api/queue", tok, Action{ID: "aurora", RequestID: fmt.Sprint(n)})
			if w.Code != 200 {
				t.Errorf("add %d", w.Code)
			}
		}(i)
	}
	wg.Wait()
	var s State
	f.check(t, "/api/state", tv.Token, nil, 200, &s)
	if s.Version != 33 || len(s.Queue) != 31 {
		t.Fatal("lost a write")
	}
}
func TestRejoinAfterRestart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "test.db")
	h, e := openHub(file, "http://localhost:9321", true)
	if e != nil {
		t.Fatal(e)
	}
	f := fixture{h, h.routes(ui, ui, "")}
	tv, p := f.pairTV(t, true)
	f.check(t, "/api/queue", p.Token, Action{ID: "ferry", RequestID: "a"}, 200, nil)
	h.db.Close()
	h, e = openHub(file, "http://localhost:9321", true)
	if e != nil {
		t.Fatal(e)
	}
	defer h.db.Close()
	f = fixture{h, h.routes(ui, ui, "")}
	var s State
	f.check(t, "/api/state", p.Token, nil, 200, &s)
	if s.Connected || !s.Paused || s.Current.ID != "ferry" {
		t.Fatal("cannot safely resume")
	}
	f.check(t, "/api/state", tv.Token, nil, 200, &s)
	if !s.Connected {
		t.Fatal("tv reconnect failed")
	}
	f.check(t, "/api/queue", p.Token, Action{ID: "ferry", RequestID: "a"}, 200, &s)
	if len(s.Queue) != 0 {
		t.Error("lost receipt")
	}
}
func TestTVTimeoutAndWatchdog(t *testing.T) {
	f := setup(t)
	tv, p := f.pairTV(t, true)
	for _, id := range []string{"tide", "orbit"} {
		f.check(t, "/api/queue", p.Token, Action{ID: id, RequestID: id}, 200, nil)
	}
	f.tick(time.Now().Add(32 * time.Second).UnixMilli())
	var s State
	f.check(t, "/api/state", p.Token, nil, 200, &s)
	if s.Current.ID != "orbit" {
		t.Fatal("no advance")
	}
	f.tick(time.Now().Add(45 * time.Second).UnixMilli())
	f.check(t, "/api/state", p.Token, nil, 200, &s)
	if s.Connected || !s.Paused {
		t.Fatal("did not pause on disconnect")
	}
	f.check(t, "/api/state", tv.Token, nil, 200, &s)
	if !s.Connected || !s.Paused {
		t.Fatal("reconnect")
	}
}
func TestCatalogOnly(t *testing.T) {
	f := setup(t)
	f.catalog = newCatalog("test-placeholder")
	f.catalog.client.Transport = roundtrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://a.y.qq.com/discover/search" || r.Header.Get("Authorization") != "Bearer test-placeholder" {
			t.Fatal("unexpected transport")
		}
		var input struct {
			Params struct {
				Keyword, Type string
				Page          int
			}
			Comm map[string]string
		}
		if json.NewDecoder(r.Body).Decode(&input) != nil || input.Params.Keyword != "样本" || input.Params.Type != "0" || input.Params.Page != 2 || input.Comm["skill_version"] != "0.0.5" {
			t.Fatal("invalid request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"hasMore":true,"songs":[{"songMid":"test","songName":"样本","singerName":"示例","songH5Url":"must-not-leak"}]}`))}, nil
	})
	_, p := f.pairTV(t, false)
	if p.State.Mode != "catalog" {
		t.Fatal("expected search only")
	}
	w := f.do("/api/search?q=样本&page=2", p.Token, nil)
	var result Results
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Songs) != 1 || result.Songs[0].Playable || !result.HasMore || strings.Contains(w.Body.String(), "must-not-leak") {
		t.Fatal("metadata invariant")
	}
	f.check(t, "/api/queue", p.Token, Action{ID: "test", RequestID: "a"}, 409, nil)
}

type roundtrip func(*http.Request) (*http.Response, error)

func (rt roundtrip) RoundTrip(r *http.Request) (*http.Response, error) { return rt(r) }
func TestWSAndLongPoll(t *testing.T) {
	f := setup(t)
	tv, p := f.pairTV(t, true)
	server := httptest.NewServer(f.Handler)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if err = wsjson.Write(ctx, conn, map[string]string{"token": p.Token}); err != nil {
		t.Fatal(err)
	}
	var s State
	if err = wsjson.Read(ctx, conn, &s); err != nil || s.Version != 1 {
		t.Fatal("initial WS", err)
	}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- f.do("/api/state?since=1&wait=2", tv.Token, nil) }()
	time.Sleep(25 * time.Millisecond)
	f.check(t, "/api/queue", p.Token, Action{ID: "rain", RequestID: "c"}, 200, nil)
	if err = wsjson.Read(ctx, conn, &s); err != nil || s.Current.ID != "rain" {
		t.Fatal("WS update", err)
	}
	if w := <-done; w.Code != 200 || !strings.Contains(w.Body.String(), "rain") {
		t.Fatal("long poll")
	}
}

func TestFinishOnce(t *testing.T) {
	f := setup(t)
	tv, p := f.pairTV(t, true)
	var s State
	for _, id := range []string{"aurora", "rain", "orbit"} {
		f.check(t, "/api/queue", p.Token, Action{ID: id, RequestID: id}, 200, &s)
	}
	r := f.sessions[digest(tv.Token)].room
	r.Clock -= s.Current.Duration
	op := Action{EntryID: s.Current.EntryID, Instance: s.Instance, RequestID: "complete"}
	f.check(t, "/api/player/ended", tv.Token, op, 200, &s)
	f.check(t, "/api/player/ended", tv.Token, op, 200, &s)
	if s.Current.ID != "rain" || len(s.Queue) != 1 {
		t.Fatal("double advance")
	}
	op.RequestID = "delayed"
	f.check(t, "/api/player/ended", tv.Token, op, 409, nil)
}
func TestInvalidRequests(t *testing.T) {
	f := setup(t)
	r := httptest.NewRequest("POST", "/api/tv", strings.NewReader("{}"))
	r.Header.Set("Origin", "http://untrusted.invalid")
	w := httptest.NewRecorder()
	f.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("cross-origin request")
	}
	for i := 0; i < 15; i++ {
		f.check(t, "/api/join", "", map[string]string{"code": "000000"}, 401, nil)
	}
	f.check(t, "/api/join", "", map[string]string{"code": "000000"}, 429, nil)
}

func TestTransientDatabaseSettings(t *testing.T) {
	f := setup(t)
	var mode string
	if err := f.db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("WAL missing %v %s", err, mode)
	}
	var level int
	if err := f.db.QueryRow("PRAGMA synchronous").Scan(&level); err != nil || level != 1 {
		t.Fatalf("NORMAL missing %v %d", err, level)
	}
}

func TestBundledLicenses(t *testing.T) {
	h := &hub{}
	handler := h.routes(ui, ui, "")
	for _, name := range []string{"LICENSE", "THIRD_PARTY_NOTICES.txt"} {
		want, err := ui.ReadFile(name)
		if err != nil || len(want) < 500 {
			t.Fatal("missing license", name)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "/"+name, nil))
		if w.Code != 200 || w.Body.String() != string(want) {
			t.Fatal("unexpected license response", name)
		}
	}
}

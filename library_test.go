package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLibraryPIN(t *testing.T) {
	f := setup(t)
	f.library = &musicLibrary{domain: "qqmusic", label: "QQ 音乐", pinHash: digest("01923456")}
	for _, pin := range []string{"", "01923457", "bad"} {
		w := f.do("/api/tv", "", map[string]any{"pin": pin})
		if w.Code != 403 || !strings.Contains(w.Body.String(), "TV_PIN") {
			t.Fatal("missing enrollment gate")
		}
	}
	var tv, phone testRoom
	f.check(t, "/api/tv", "", map[string]string{"pin": "01923456"}, 200, &tv)
	if tv.State.Mode != libraryMode || tv.State.OutputReady {
		t.Fatal("must wait for player")
	}
	f.check(t, "/api/join", "", map[string]string{"code": tv.Code}, 200, &phone)
	f.check(t, "/api/tv/audio", phone.Token, nil, 403, nil)
	f.check(t, "/api/queue", phone.Token, Action{ID: "untrusted", RequestID: "a"}, 409, nil)
	f.check(t, "/api/search?q=test", phone.Token, nil, 409, nil)
	d, _ := f.pairTV(t, true)
	f.check(t, "/api/tv/audio", d.Token, nil, 409, nil)
}
func TestSecretsAndSource(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "auth")
	t.Setenv("STARMIC_MA_URL", "http://user:pass@localhost:8095")
	if _, e := libraryConfig(); e == nil {
		t.Fatal("url must not accept userinfo")
	}
	t.Setenv("STARMIC_MA_URL", "http://127.0.0.1:18095")
	t.Setenv("STARMIC_TV_PIN_FILE", file)
	t.Setenv("STARMIC_MA_TOKEN_FILE", file)
	t.Setenv("STARMIC_MA_PROVIDER", "qqmusic")
	if e := os.WriteFile(file, []byte("0123"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := libraryConfig(); e == nil {
		t.Fatal("short PIN")
	}
	if e := os.WriteFile(file, []byte("01234567\n"), 0600); e != nil {
		t.Fatal(e)
	}
	m, e := libraryConfig()
	if e != nil || !m.allowPIN("01234567") {
		t.Fatal("credentials")
	}
	for _, v := range []struct {
		uri string
		ok  bool
	}{
		{"qqmusic://track/abc", true}, {"library://track/42", true}, {"http://host/file", false},
		{"file:///etc/passwd", false}, {"qqmusic://album/x", false}, {"qqmusic://user@track/abc", false},
		{"qqmusic://track/id?query=secret", false}, {"other://track/abc", false},
	} {
		var track maTrack
		if e := json.Unmarshal([]byte(`{"name":"Test","media_type":"track","provider_mappings":[{"provider_domain":"qqmusic","available":true}]}`), &track); e != nil {
			t.Fatal(e)
		}
		track.URI = v.uri
		if m.accepts(&track) != v.ok {
			t.Fatal(v.uri)
		}
	}
	var mixed maTrack
	_ = json.Unmarshal([]byte(`{"name":"Test","media_type":"track","uri":"library://track/42","provider_mappings":[{"provider_domain":"qqmusic","available":true},{"provider_domain":"other","available":true}]}`), &mixed)
	if m.accepts(&mixed) {
		t.Fatal("mixed source silently substituted")
	}
}
func TestLiveSnapshotNotPersisted(t *testing.T) {
	r := Record{ID: "room", State: State{Mode: libraryMode, Version: 7, Current: &Song{Title: "example-item"}, Lyrics: []Line{{At: 1, Text: "example-line"}}}}
	b, e := r.encoded()
	if e != nil || bytes.Contains(b, []byte("example-")) {
		t.Fatal("live data persisted")
	}
	if r.snapshot(10).Lyrics[0].Text != "example-line" {
		t.Fatal("snapshot lost attached line")
	}
}
func TestLineClock(t *testing.T) {
	out := parseLines("[offset:100]\n[00:04.521]Second\n[00:00.2][00:07.30]Repeated\r\n[ar:Artist]\n[06:61.2]invalid")
	if len(out) != 3 || out[0].At != 100 || out[1].At != 4421 || out[2].At != 7200 || out[2].Text != "Repeated" {
		t.Fatalf("timing %#v", out)
	}
	if len(parseLines("no timestamps")) != 0 {
		t.Fatal("invented timing")
	}
}
func TestMAQueriesNoUntrustedQueueURI(t *testing.T) {
	f := setup(t)
	m := &musicLibrary{baseURL: "http://library:8095", domain: "qqmusic", token: "fixture-only"}
	calls := 0
	m.transport = &http.Client{Transport: roundtrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Authorization") != "Bearer fixture-only" || r.URL.Path != "/api" || r.URL.Host != "library:8095" {
			t.Fatal("unexpected request")
		}
		var x struct {
			Command string
			Args    struct {
				Providers []string
				Search    string `json:"search_query"`
			}
		}
		if json.NewDecoder(r.Body).Decode(&x) != nil || x.Command != "music/search" || x.Args.Search != "Fixture" || len(x.Args.Providers) != 1 || x.Args.Providers[0] != "qqmusic" {
			t.Fatal("wrong search scope")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"tracks":[{"name":"Test A","duration":5,"is_playable":true,"media_type":"track","uri":"qqmusic://track/a","metadata":{"lrc_lyrics":"[00:01.00]sample only"}},{"name":"Test B","is_playable":false,"media_type":"track","uri":"qqmusic://track/b"},{"name":"Wrong source","media_type":"track","uri":"other://track/c"}]}`))}, nil
	})}
	r := &room{Record: Record{State: State{Connected: true, OutputReady: true, Mode: libraryMode}}, changed: make(chan struct{})}
	p := &maPlayer{h: f.hub, m: m, room: r, tickets: map[string]ticket{}, queueID: "local-test"}
	r.player = p
	out, err := p.search(context.Background(), "Fixture", 0)
	if err != nil || len(out.Songs) != 2 || len(p.tickets) != 1 {
		t.Fatal("wrong result", err)
	}
	b, _ := json.Marshal(out)
	if strings.Contains(string(b), "://") || strings.Contains(string(b), "sample only") {
		t.Fatal("private payload in results")
	}
	for _, id := range []string{"http://localhost/foo", out.Songs[1].ID, "qqmusic://track/a"} {
		if _, err = p.operation(context.Background(), Action{ID: id, Action: "add"}, "receipt"); err == nil {
			t.Fatal("untrusted input accepted")
		}
	}
	if calls != 1 {
		t.Fatal("queue sent unsupported locator")
	}
}
func TestAudioFramingAndRole(t *testing.T) {
	w := httptest.NewRecorder()
	a := audioSocket{w, http.NewResponseController(w)}
	if a.send(2, []byte{1, 2, 3, 4}) != nil || !bytes.Equal(w.Body.Bytes(), []byte{2, 0, 0, 0, 4, 1, 2, 3, 4}) {
		t.Fatal("wrong packet")
	}
	if a.send(2, make([]byte, 65537)) == nil || forPlayer([]string{"metadata"}) || !forPlayer([]string{"player@v1"}) {
		t.Fatal("invalid frame/role")
	}
}
func TestMARejectRedirect(t *testing.T) {
	var leaked bool
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked = true }))
	defer other.Close()
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, 307) }))
	defer target.Close()
	m := musicLibrary{baseURL: target.URL, token: "fixture", transport: &http.Client{Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if m.call(context.Background(), "providers", nil, nil) == nil || leaked {
		t.Fatal("followed redirect")
	}
}

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTVUpdateLifecycle(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("STARMIC_UPDATE_DIR", dir)
	apk := filepath.Join(t.TempDir(), "StarMic-TV.apk")
	write := func(path string, b []byte) {
		t.Helper()
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	manifest := func(path string, code int, body string) string {
		hash := sha256.Sum256([]byte(body))
		v := tvVersion{Package: "app.starmic.tv", Name: "0.6.0", Code: code, Hash: hex.EncodeToString(hash[:]), Size: int64(len(body)), Signature: strings.Repeat("s", 512)}
		data, _ := json.Marshal(v)
		write(path, data)
		return filepath.Join(dir, v.Hash+".apk")
	}
	h := &hub{}
	lan, err := parseHomeNetwork("10.23.45.0/24", "http://10.23.45.42:9321")
	if err != nil {
		t.Fatal(err)
	}
	h.lan = lan
	handler := h.routes(ui, ui, apk)
	get := func(path string, status int, proxied bool) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("GET", "http://10.23.45.42:9321"+path, nil)
		r.RemoteAddr = "10.23.45.123:4444"
		if proxied {
			r.Header.Set("X-Forwarded-For", "10.23.45.123")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(path, w.Code, w.Header())
		}
		return w
	}
	const check = "/api/tv/update"
	const file = "/download/StarMic-TV.apk"
	get(check, 404, false)
	write(apk, []byte("old"))
	manifest(strings.TrimSuffix(apk, "apk")+"json", 8, "old")
	get(check, 403, true)
	get(file, 403, true)
	if get(file, 200, false).Body.String() != "old" {
		t.Fatal("bundle unavailable")
	}
	if !strings.Contains(get(check, 200, false).Body.String(), `"versionCode":8`) {
		t.Fatal("wrong release")
	}
	next := filepath.Join(dir, "StarMic-TV.json")
	target := manifest(next, 9, "new")
	get(file, 404, false)
	write(target, []byte("bad"))
	get(check, 404, false)
	write(target, []byte("new"))
	if !strings.Contains(get(check, 200, false).Body.String(), `"versionCode":9`) {
		t.Fatal("no live reload")
	}
	w := get(file, 200, false)
	if w.Body.String() != "new" || w.Header().Get("Content-Type") != "application/vnd.android.package-archive" {
		t.Fatal("new file missing")
	}
	write(next, []byte(`{"sha256":"../bad"}`))
	get(check, 404, false)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("POST", check, nil))
	if w.Code == http.StatusOK {
		t.Fatal("upload handler exposed")
	}
}

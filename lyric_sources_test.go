package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Synthetic labels only. Neither tests nor fixtures contact external services.
const lyricFixture = `{"name":"校准甲（测试）","media_type":"track","item_id":"78123456","provider":"library","uri":"library://track/78123456","artists":[{"name":"测试组"}],"duration":122,"album":{"name":"示例集"},"provider_mappings":[{"item_id":"001TestA123456","provider_domain":"qqmusic","provider_instance":"qqmusic--fixture","available":true}]}`

func newLyricFixture(t *testing.T) *maTrack {
	t.Helper()
	var track maTrack
	if err := json.Unmarshal([]byte(lyricFixture), &track); err != nil {
		t.Fatal(err)
	}
	return &track
}

func mockLyrics(t *testing.T, handler func(*http.Request) string) *lyricSources {
	t.Helper()
	s := newLyricSources()
	s.client.Transport = roundtrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || strings.Contains(r.URL.String(), "fixture-only") {
			t.Error("credential leak")
		}
		text := handler(r)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(text))}, nil
	})
	return s
}

func qqResponse(text string) string {
	return "callback(" + `{"code":0,"retcode":0,"lyric":"` + base64.StdEncoding.EncodeToString([]byte(text)) + `"}` + ");"
}

func TestLyricsFromLibraryAliasAndQQFallback(t *testing.T) {
	track := newLyricFixture(t)
	detail := *track
	detail.URI = "qqmusic://track/001TestA123456"
	detail.Metadata.Sync = "[00:01]A\n[00:04]B"
	p := fixturePlayer(t, func(x mockCall) any {
		if x.Command != "music/item_by_uri" || x.Args["uri"] != track.URI {
			t.Fatal(x)
		}
		return detail
	})
	calls := 0
	p.m.lyrics = mockLyrics(t, func(r *http.Request) string {
		calls++
		if r.URL.Host != "c.y.qq.com" || r.URL.Query().Get("songmid") != "001TestA123456" {
			t.Fatal("unexpected query", r.URL)
		}
		return qqResponse("\ufeff[offset:100]\r[00:02.2]A&amp;B\r[00:04]C")
	})
	result := p.resolveLyrics(t.Context(), track)
	if calls != 0 || len(result) != 2 || result[0].At != 1000 {
		t.Fatal("MA mapped result discarded", result)
	}
	detail.Metadata.Sync = "[00:00]title"
	result = p.resolveLyrics(t.Context(), track)
	if calls != 1 || len(result) != 2 || result[0].At != 2100 || result[0].Text != "A&B" {
		t.Fatal("bad fallback", result)
	}
	detail = maTrack{Title: "wrong", Type: "track", URI: "qqmusic://track/000Other123456"}
	detail.Metadata.Sync = "[00:00]X\n[00:01]Y"
	result = p.resolveLyrics(t.Context(), track)
	if calls != 2 || len(result) != 2 || result[0].Text != "A&B" {
		t.Fatal("wrong recording", result)
	}
	p.m.lyrics = nil
	if got := p.resolveLyrics(t.Context(), track); len(got) != 0 {
		t.Fatal("library only", got)
	}
}
func TestQQSearchMatchesRecording(t *testing.T) {
	track := newLyricFixture(t)
	var calls []string
	source := mockLyrics(t, func(r *http.Request) string {
		switch r.URL.Host {
		case "c.y.qq.com":
			id := r.URL.Query().Get("songmid")
			calls = append(calls, id)
			if id == "001TestA123456" {
				return `{"code":1101}`
			}
			if id != "001Match123456" {
				t.Fatal("mismatched recording", id)
			}
			return qqResponse("[00:01]A\n[00:02]B")
		case "u.y.qq.com":
			data, _ := io.ReadAll(r.Body)
			if r.Method != "POST" || !strings.Contains(string(data), "校准甲 测试组") {
				t.Fatal("query", string(data))
			}
			calls = append(calls, "lookup")
			return `{"req":{"code":0,"data":{"body":{"song":{"list":[
    {"mid":"001Wrong100000","name":"校准甲","interval":122,"singer":[{"name":"别组"}]},
    {"mid":"001Wrong200000","name":"校准乙","interval":122,"singer":[{"name":"测试组"}]},
    {"mid":"001Wrong300000","name":"校准甲 (Live)","interval":122,"singer":[{"name":"测试组"}]},
    {"mid":"001Wrong400000","name":"校准甲","interval":127,"singer":[{"name":"测试组"}]},
    {"mid":"001Second12345","name":"校准甲","interval":125,"singer":[{"name":"测试组"}]},
    {"mid":"001Match123456","name":"校准甲","interval":121,"singer":[{"name":"测试组"}]}
   ]}}}}}`
		}
		t.Fatal("foreign endpoint")
		return ""
	})
	if result := source.lookup(t.Context(), track); len(result) != 2 || strings.Join(calls, ",") != "001TestA123456,lookup,001Match123456" {
		t.Fatal(calls, result)
	}
	track.Version = "伴奏"
	if track.matches("校准甲", "", []string{"测试组"}, 122) {
		t.Fatal("instrumental confused with vocal")
	}
}
func TestLyricsOptInAndLimits(t *testing.T) {
	track := newLyricFixture(t)
	calls := 0
	source := mockLyrics(t, func(r *http.Request) string {
		if r.URL.Host == "lrclib.net" {
			calls++
			if r.Header.Get("Referer") != "" {
				t.Fatal("unexpected referrer")
			}
			if r.URL.Path == "/api/get" {
				return `{"instrumental":true}`
			}
			return `[{"trackName":"校准甲","artistName":"测试组","duration":122,"syncedLyrics":"[00:01]one\n[00:02]two"}]`
		}
		if r.URL.Host == "c.y.qq.com" {
			return qqResponse("[00:00]title")
		}
		return "{}"
	})
	if got := source.lookup(t.Context(), track); len(got) != 0 || calls != 0 {
		t.Fatal("unexpected third-party lookup")
	}
	source.lrclib = true
	if got := source.lookup(t.Context(), track); len(got) != 2 || calls != 2 {
		t.Fatal(got, calls)
	}
	source = mockLyrics(t, func(*http.Request) string { return qqResponse("[00:01]A\n[00:02]B") + strings.Repeat(" ", 1<<20) })
	if len(source.byMID(t.Context(), qqMID(track))) != 0 {
		t.Fatal("oversized response accepted")
	}
	track.Links = nil
	if qqMID(track) != "" {
		t.Fatal("library id leaked")
	}
}

func TestLyricsLateResultNeverReplacesCurrentEntry(t *testing.T) {
	track := newLyricFixture(t)
	p := fixturePlayer(t, func(x mockCall) any { return track })
	p.m.lyrics = mockLyrics(t, func(*http.Request) string { return qqResponse("[00:01]A\n[00:02]B") })
	p.room.State.Current = &Song{EntryID: "new"}
	p.getLyrics(context.Background(), "old", track)
	if len(p.room.State.Lyrics) != 0 {
		t.Fatal("stale entry")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p.getLyrics(ctx, "new", track)
	if len(p.room.State.Lyrics) != 0 {
		t.Fatal("canceled request")
	}
	p.room.Clock = time.Now().UnixMilli() - 9000
	clock := p.room.Clock
	p.getLyrics(context.Background(), "new", track)
	if len(p.room.State.Lyrics) != 2 || !p.room.State.Current.HasLyrics || p.room.Clock != clock {
		t.Fatal("lyrics must preserve playback clock")
	}
}

func TestPrimaryAndDelayedBackup(t *testing.T) {
	track := newLyricFixture(t)
	track.Metadata.Sync = "[00:00]A\n[00:04]B"
	current := maItem{Entry: "first", Media: track}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	called := make(chan struct{}, 1)
	finished := make(chan struct{}, 1)
	p := fixturePlayer(t, func(x mockCall) any {
		switch x.Command {
		case "player_queues/get":
			return maQueue{ID: "out", Status: "playing", Items: 1, Current: &current}
		case "player_queues/items":
			return []maItem{current}
		case "music/item_by_uri":
			return newLyricFixture(t)
		default:
			t.Errorf("unexpected command: %s", x.Command)
			return nil
		}
	})
	p.ctx = ctx
	p.m.lyrics = mockLyrics(t, func(r *http.Request) string {
		called <- struct{}{}
		<-r.Context().Done()
		finished <- struct{}{}
		return qqResponse("[00:01]delayed\n[00:10]outdated")
	})
	if err := p.refresh(ctx, true); err != nil || !usableLyrics(p.room.State.Lyrics) || p.stopLyrics != nil {
		t.Fatal("valid primary must skip fallback", err)
	}
	current = maItem{Entry: "second", Media: newLyricFixture(t)}
	if err := p.refresh(ctx, true); err != nil {
		t.Fatal(err)
	}
	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("backup did not start")
	}
	current = maItem{Entry: "third", Media: track}
	if err := p.refresh(ctx, true); err != nil {
		t.Fatal(err)
	}
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("stale request not canceled")
	}
	p.h.mu.Lock()
	defer p.h.mu.Unlock()
	if p.room.State.Instance != "third" || len(p.room.State.Lyrics) != 2 || p.room.State.Lyrics[0].Text != "A" {
		t.Fatal("stale result published")
	}
}

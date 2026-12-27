package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestWordClocks(t *testing.T) {
	lines := parseLines("[offset:100]\n[00:01.00]<00:01.20>甲<00:01.60>乙<00:02.00>\n[00:03]丙")
	if len(lines) != 2 || lines[0].Text != "甲乙" || len(lines[0].Words) != 2 || lines[0].Words[0].At != 1100 || lines[0].Words[1].End != 1900 || lines[1].Words != nil {
		t.Fatalf("%+v", lines)
	}
	var track maTrack
	track.Metadata.Sync = "[00:01]甲乙"
	track.Metadata.Text = "[1000,1000]甲(1000,420)乙(1540,460)\n\n[00:01]zzz"
	q := trackLyrics(&track)
	if len(q) != 1 || len(q[0].Words) != 2 || q[0].Words[1].At != 1540 || q[0].Words[1].End != 2000 || q[0].Text != "甲乙" {
		t.Fatal(q)
	}
	bad := parseLines("[00:03]<00:04>甲<00:02>乙")
	if len(bad) != 1 || bad[0].Words != nil || bad[0].Text != "甲乙" {
		t.Fatal(bad)
	}
}
func TestSyncCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	t.Setenv("STARMIC_SYNC_SOCKET", path)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		b := make([]byte, 5)
		if _, err = io.ReadFull(c, b); err == nil && string(b) == "SYNC\n" {
			io.WriteString(c, "ok")
		}
	}()
	if err = requestSync(context.Background()); err != nil {
		t.Fatal(err)
	}
}

type mockCall struct {
	Command string
	Args    map[string]any
}

func fixturePlayer(t *testing.T, dispatch func(mockCall) any) *maPlayer {
	t.Helper()
	f := setup(t)
	m := &musicLibrary{baseURL: "http://library:8095", domain: "qqmusic", token: "fixture-only"}
	m.transport = &http.Client{Transport: roundtrip(func(r *http.Request) (*http.Response, error) {
		var x mockCall
		if err := json.NewDecoder(r.Body).Decode(&x); err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(dispatch(x))
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	})}
	rm := &room{Record: Record{ID: "room", State: State{Connected: true, OutputReady: true, Mode: libraryMode}}, changed: make(chan struct{})}
	p := &maPlayer{room: rm, h: f.hub, m: m, queueID: "out", ctx: context.Background(), tickets: map[string]ticket{}, lastSource: time.Now()}
	rm.player = p
	return p
}
func TestPlaylistPages(t *testing.T) {
	source := "qqmusic--test"
	called := 0
	p := fixturePlayer(t, func(x mockCall) any {
		switch x.Command {
		case "config/providers":
			return []map[string]string{{"domain": "qqmusic", "instance_id": source}}
		case "music/playlists/library_items":
			if x.Args["provider"] != source || x.Args["offset"] != float64(0) {
				t.Fatal(x)
			}
			return json.RawMessage(`[{"media_type":"playlist","name":"list","provider":"library","item_id":"987654321","provider_mappings":[{"provider_domain":"qqmusic","provider_instance":"qqmusic--test","available":true}]},{"media_type":"playlist","name":"ignored","provider":"library","item_id":"6","provider_mappings":[{"provider_domain":"builtin","provider_instance":"builtin","available":true}]}]`)
		case "music/playlists/playlist_tracks":
			called++
			if x.Args["item_id"] != "987654321" || x.Args["force_refresh"] != true || x.Args["provider_instance_id_or_domain"] != "library" {
				t.Fatal(x)
			}
			return json.RawMessage(`[{"item_id":"abc","provider":"qqmusic","uri":"qqmusic://track/abc","media_type":"track","name":"first","is_playable":true,"provider_mappings":[{"provider_domain":"qqmusic","provider_instance":"qqmusic--test","available":true}]},{"media_type":"track","uri":"other://track/abc","name":"ignored"},{"media_type":"track","uri":"qqmusic://track/b","name":"second","is_playable":false}]`)
		default:
			t.Fatal(x)
		}
		return nil
	})
	ctx := context.Background()
	page, e := p.lists(ctx, "", 0, false)
	if e != nil {
		t.Fatal(e)
	}
	rows := page.(playlistPage)
	if len(rows.Playlists) != 1 || rows.Playlists[0].Title != "list" {
		t.Fatal(page)
	}
	id := rows.Playlists[0].ID
	for _, bad := range []string{"987654321", "qqmusic://playlist/abc", "http://example.org"} {
		if _, err := p.lists(ctx, bad, 0, false); err == nil {
			t.Fatal("raw id")
		}
	}
	data, e := p.lists(ctx, id, 0, true)
	if e != nil {
		t.Fatal(e)
	}
	songs := data.(Results).Songs
	if len(songs) != 2 || songs[1].Playable || len(p.tickets) != 1 || len(p.tickets[songs[0].ID].track) == 0 {
		t.Fatal(songs)
	}
	b, _ := json.Marshal([]any{data, rows})
	for _, val := range []string{"987654321", "://", "qqmusic--test", "provider_mappings"} {
		if strings.Contains(string(b), val) {
			t.Fatal("metadata leaked")
		}
	}
	source = "qqmusic--changed"
	if _, err := p.lists(ctx, id, 0, false); err == nil || called != 1 {
		t.Fatal("stale account")
	}
}
func TestMoveAndBatch(t *testing.T) {
	order := []string{"current", "a", "b", "c"}
	locked := 0
	calls := 0
	entry := func(id string) maItem {
		return maItem{Entry: id, Media: &maTrack{URI: "qqmusic://track/" + id, Title: id, Type: "track", Playable: true}}
	}
	p := fixturePlayer(t, func(x mockCall) any {
		switch x.Command {
		case "player_queues/get":
			cur := entry(order[0])
			return maQueue{ID: "out", Status: "playing", Items: len(order), Current: &cur, Locked: &locked}
		case "player_queues/items":
			var items []maItem
			for _, id := range order {
				items = append(items, entry(id))
			}
			return items
		case "player_queues/move_item":
			id := x.Args["queue_item_id"].(string)
			from := slices.Index(order, id)
			to := from + int(x.Args["pos_shift"].(float64))
			order = slices.Insert(slices.Delete(order, from, from+1), to, id)
		case "player_queues/play_media":
			calls++
			list := x.Args["media"].([]any)
			if x.Args["option"] != "add" || x.Args["shuffle"] != false || len(list) != 2 || list[0] != "qqmusic://track/e" || list[1] != "qqmusic://track/d" {
				t.Fatal(x)
			}
			order = append(order, "e", "d")
		default:
			t.Fatal(x)
		}
		return nil
	})
	p.lyricsID = "current"
	op := func(a Action, req string) error { _, err := p.operation(context.Background(), a, req); return err }
	if err := op(Action{Action: "move", EntryID: "a", TargetID: "c"}, "r1"); err != nil || strings.Join(order, ",") != "current,b,c,a" {
		t.Fatal(order, err)
	}
	if err := op(Action{Action: "move", EntryID: "a", TargetID: "b"}, "r2"); err != nil || order[1] != "a" {
		t.Fatal(order, err)
	}
	if err := op(Action{Action: "move", EntryID: "current", TargetID: "b"}, "r3"); !errors.Is(err, errStale) {
		t.Fatal(err)
	}
	locked = 1
	if err := op(Action{Action: "top", EntryID: "c"}, "r4"); !errors.Is(err, errLocked) {
		t.Fatal(err)
	}
	for _, id := range []string{"d", "e"} {
		p.tickets[id] = ticket{uri: "qqmusic://track/" + id, until: time.Now().Add(time.Minute)}
	}
	if err := op(Action{Action: "addMany", IDs: []string{"e", "http://example.org"}}, "r5"); err == nil || calls != 0 {
		t.Fatal("partial batch")
	}
	add := Action{Action: "addMany", IDs: []string{"e", "e", digest("qqmusic://track/a")[:24], "d"}}
	if err := op(add, "r6"); err != nil {
		t.Fatal(err)
	}
	if err := op(add, "r6"); err != nil || calls != 1 {
		t.Fatal("repeated batch", err)
	}
}

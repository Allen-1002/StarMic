package main

import (
	"context"
	"testing"
	"time"
)

func TestPausedQueueAfterTimeout(t *testing.T) {
	entry := func(id string) maItem {
		return maItem{Entry: id, Media: &maTrack{URI: "qqmusic://track/" + id, Title: id, Type: "track", Duration: 180, Playable: true}}
	}
	items := []maItem{entry("a"), entry("b")}
	idx := 0
	q := maQueue{ID: "out", Status: "paused", Items: len(items), Index: &idx, Current: &items[0], Elapsed: 36.2}
	played := false
	p := fixturePlayer(t, func(x mockCall) any {
		switch x.Command {
		case "player_queues/get":
			return q
		case "player_queues/items":
			return items
		case "player_queues/play_media":
			if x.Args["option"] != "add" {
				t.Fatal("paused queue would be replaced")
			}
			items = append(items, entry("c"))
			q.Items = len(items)
		case "player_queues/play_index":
			if x.Args["index"] != "a" || x.Args["seek_position"] != float64(36) {
				t.Fatal(x)
			}
			played = true
			q.Status = "playing"
			q.Elapsed = 36
		default:
			t.Fatalf("unexpected %s", x.Command)
		}
		return nil
	})
	p.lyricsID = "a"
	ctx := context.Background()
	refresh := func() State {
		t.Helper()
		if err := p.refresh(ctx, true); err != nil {
			t.Fatal(err)
		}
		return p.room.State
	}
	paused := refresh()
	q.Status = "idle"
	q.Elapsed = 0
	for _, current := range []*maItem{&items[0], nil} {
		q.Current = current
		got := refresh()
		if got.Current == nil || got.Current.EntryID != "a" || len(got.Queue) != 1 || !got.Paused || got.Position != paused.Position {
			t.Fatalf("lost paused queue: %+v", got)
		}
	}
	p.tickets["c"] = ticket{uri: "qqmusic://track/c", until: time.Now().Add(time.Minute)}
	got, err := p.operation(ctx, Action{Action: "add", ID: "c"}, "add")
	if err != nil || !got.Paused || len(got.Queue) != 2 {
		t.Fatal("append while paused", err, got)
	}
	got, err = p.operation(ctx, Action{Action: "resume", EntryID: "a"}, "resume")
	if err != nil || !played || got.Paused || len(got.Queue) != 2 {
		t.Fatal("resume", err, got)
	}
	q.Status = "idle"
	q.Current = &items[0]
	q.Items = 0
	if got = refresh(); got.Current != nil || len(got.Queue) != 0 {
		t.Fatal("clear must empty the queue")
	}
}

func TestEndedQueueAndParkedSeek(t *testing.T) {
	current := &maItem{Entry: "one", Media: &maTrack{URI: "qqmusic://track/one", Type: "track", Title: "Test", Duration: 200}}
	index := 0
	q := maQueue{ID: "out", Items: 1, Index: &index, Current: current, Status: "idle", Resume: 31}
	starts := 0
	p := fixturePlayer(t, func(x mockCall) any {
		switch x.Command {
		case "player_queues/get":
			return q
		case "player_queues/items":
			return []*maItem{current}
		case "player_queues/play_index":
			if x.Args["index"] != "one" || x.Args["seek_position"] != float64(50) {
				t.Fatal(x)
			}
			starts++
			q.Status = "playing"
			q.Elapsed = 50
		default:
			t.Fatal(x)
		}
		return nil
	})
	p.lyricsID = "one"
	if err := p.refresh(t.Context(), true); err != nil || p.room.State.Position != 31000 || !p.room.State.Paused {
		t.Fatal(err, p.room.State)
	}
	pos := int64(50250)
	if _, err := p.operation(t.Context(), Action{Action: "seek", EntryID: "one", Position: &pos}, "seek"); err != nil || starts != 1 {
		t.Fatal(err, starts)
	}
	q.Ended = true
	q.Status = "idle"
	q.Elapsed = 0
	if _, err := p.operation(t.Context(), Action{Action: "resume", EntryID: "one"}, "stale"); err != errStale || starts != 1 {
		t.Fatal("resurrected finished item", err)
	}
	if err := p.refresh(t.Context(), true); err != nil || p.room.State.Current != nil || p.room.State.Position != 0 {
		t.Fatal("finished queue exposed", err)
	}
}

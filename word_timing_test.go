package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testWordXML = `<QrcInfos><LyricInfo><Lyric_1 LyricContent="[ti:test]
[1000,1700]一(1000,150) (1150,0)二(1500,1120)！(2620,0)
[11000,700]三(11000,200)四(11200,500)
" /></LyricInfo></QrcInfos>`

func TestQQWordShape(t *testing.T) {
	lines := qrcLines(testWordXML)
	if len(lines) != 2 || len(lines[0].Words) != 2 || lines[0].Text != "一 二！" {
		t.Fatal(lines)
	}
	if lines[0].Words[0].End != 1150 || lines[0].Words[1].At != 1500 || lines[0].Words[1].End != 2620 {
		t.Fatal("gap or hold lost")
	}
	for _, ln := range lines {
		var s strings.Builder
		for _, w := range ln.Words {
			s.WriteString(w.Text)
		}
		if s.String() != ln.Text {
			t.Fatal("Android would reject the line")
		}
	}
	overlap := qrcLines("[1000,800]甲(1000,500)乙(1400,400)")
	if len(overlap) != 1 || len(overlap[0].Words) != 2 || overlap[0].Words[0].End != 1400 {
		t.Fatal(overlap)
	}
}
func TestLyricOffsetOnlyAffectsDisplay(t *testing.T) {
	raw := qrcLines(testWordXML)
	raw = append(raw, Line{At: 18000, Text: "无逐字时间"})
	s := Record{State: State{Mode: libraryMode, Current: &Song{Duration: 30000}, Position: 5000, Paused: true, MVOffset: 250, Lyrics: raw, LyricOffset: 300}}
	for range 3 {
		got := s.snapshot(9999)
		if got.Position != 5000 || got.MVOffset != 250 || got.Lyrics[0].At != 700 || got.Lyrics[0].Words[1].At != 1200 || got.Lyrics[0].Words[1].End != 2320 {
			t.Fatal(got)
		}
		if w := got.Lyrics[2].Words; len(w) != 1 || w[0].Text != raw[2].Text || w[0].End-w[0].At != 1 {
			t.Fatal("untimed line not highlighted as a unit")
		}
	}
	if raw[0].Words[1].At != 1500 || len(raw[2].Words) != 0 {
		t.Fatal("mutated source")
	}
	s.State.LyricOffset = -300
	if got := s.snapshot(9000); got.Lyrics[0].At != 1300 || got.Lyrics[0].Words[0].At != 1300 {
		t.Fatal(got)
	}
	for _, offset := range []int64{1000, 1200, 1500, 1800, 3000} {
		got := displayLines(raw, offset)
		var b strings.Builder
		var last int64 = -1
		for _, w := range got[0].Words {
			if w.At <= last || w.End <= w.At {
				t.Fatal("bad clipping")
			}
			last = w.At
			b.WriteString(w.Text)
		}
		if b.String() != raw[0].Text {
			t.Fatal("clipped text")
		}
	}
}
func TestLyricOffsetControlAndPersistence(t *testing.T) {
	p := fixturePlayer(t, func(x mockCall) any { t.Fatal("should not change playback"); return nil })
	p.room.State.Current = &Song{EntryID: "a"}
	p.room.State.Lyrics = qrcLines(testWordXML)
	p.room.State.Paused = true
	change := func(id string, offset int64) (State, error) {
		return p.operation(t.Context(), Action{Action: "lyricOffset", EntryID: id, LyricOffset: &offset}, randomID())
	}
	if _, e := change("old", 300); e != errStale {
		t.Fatal("accepted stale change")
	}
	for _, bad := range []int64{-3100, 1, 3100} {
		if _, e := change("a", bad); e == nil {
			t.Fatal("bad offset accepted")
		}
	}
	state, e := change("a", 300)
	if e != nil || state.LyricOffset != 300 || state.Lyrics[0].At != 700 {
		t.Fatal(e, state)
	}
	b, e := p.room.encoded()
	var record Record
	if e != nil || json.Unmarshal(b, &record) != nil || record.State.LyricOffset != 300 || len(record.State.Lyrics) > 0 {
		t.Fatal("setting should persist without lyrics")
	}
	if state, e = change("a", 0); e != nil || state.Lyrics[0].At != 1000 {
		t.Fatal("reset failed")
	}
}
func TestTimedTextReplacesValidLineLyrics(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "q")
	t.Setenv("STARMIC_WORD_SOCKET", socket)
	t.Setenv("STARMIC_LYRICS", "qqmusic")
	l, e := net.Listen("unix", socket)
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	asked := make(chan string, 1)
	respond := make(chan struct{})
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		req, _ := bufio.NewReader(conn).ReadString('\n')
		asked <- req
		select {
		case <-respond:
		case <-t.Context().Done():
			return
		}
		conn.Write([]byte(testWordXML))
	}()
	track := newLyricFixture(t)
	track.Metadata.Sync = "[00:01]one\n[00:11]two"
	entry := maItem{Entry: "one", Media: track}
	p := fixturePlayer(t, func(x mockCall) any {
		switch x.Command {
		case "player_queues/get":
			return maQueue{ID: "out", Current: &entry, Items: 1, Status: "paused", Elapsed: 2}
		case "player_queues/items":
			return []maItem{entry}
		default:
			t.Errorf("unexpected %s", x.Command)
			return nil
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p.ctx = ctx
	if e = p.refresh(ctx, true); e != nil {
		t.Fatal(e)
	}
	select {
	case id := <-asked:
		if id != "001TestA123456\n" {
			t.Fatal("wrong identifier")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no timing request")
	}
	p.h.mu.Lock()
	before, changed := p.room.State, p.room.changed
	p.h.mu.Unlock()
	if len(before.Lyrics) != 2 || hasWords(before.Lyrics) {
		t.Fatal("missing initial lines")
	}
	close(respond)
	select {
	case <-changed:
	case <-time.After(2 * time.Second):
		t.Fatal("no enrichment")
	}
	if e = p.refresh(ctx, true); e != nil {
		t.Fatal(e)
	}
	p.h.mu.Lock()
	defer p.h.mu.Unlock()
	if s := p.room.State; !hasWords(s.Lyrics) || len(s.Lyrics[0].Words) != 2 || s.Position != 2000 {
		t.Fatal("enrichment not retained")
	}
}
func TestNoWordLookupForUnrelatedSources(t *testing.T) {
	t.Setenv("STARMIC_WORD_SOCKET", filepath.Join(t.TempDir(), "unused"))
	t.Setenv("STARMIC_LYRICS", "library")
	p := fixturePlayer(t, func(x mockCall) any { return nil })
	track := newLyricFixture(t)
	if p.wordRequest(track) != "" {
		t.Fatal("library-only setting ignored")
	}
	t.Setenv("STARMIC_LYRICS", "qqmusic")
	p.m.domain = "other"
	if p.wordRequest(track) != "" {
		t.Fatal("unrelated source")
	}
	p.m.domain = "qqmusic"
	track.Links = nil
	if p.wordRequest(track) != "" {
		t.Fatal("library numeric ID used as MID")
	}
	if got := lookupWords(t.Context(), "anything\ninvalid"); len(got) != 0 {
		t.Fatal("invalid id")
	}
}

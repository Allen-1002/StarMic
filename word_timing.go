package main

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"
)

// The stream carries only an exact, server-side recording ID and timed text.
// No lookup by title, audio stream, platform token or user-supplied URL.
func wordSocket() string {
	if socket := os.Getenv("STARMIC_WORD_SOCKET"); socket != "" {
		return socket
	}
	if socket := os.Getenv("STARMIC_SYNC_SOCKET"); socket != "" {
		return filepath.Join(filepath.Dir(socket), "words", "timing.sock")
	}
	return ""
}
func (p *maPlayer) wordRequest(t *maTrack) string {
	if t == nil || p.m.domain != "qqmusic" || !p.m.accepts(t) || wordSocket() == "" {
		return ""
	}
	if p.h.preferences().Lyrics == "library" {
		return ""
	}
	return qqMID(t)
}
func lookupWords(ctx context.Context, mid string) []Line {
	if !songMID.MatchString(mid) {
		return nil
	}
	socket := wordSocket()
	if socket == "" {
		return nil
	}
	c, e := (&net.Dialer{Timeout: 400 * time.Millisecond}).DialContext(ctx, "unix", socket)
	if e != nil {
		return nil
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	_ = c.SetDeadline(time.Now().Add(7 * time.Second))
	if _, e = io.WriteString(c, mid+"\n"); e != nil {
		return nil
	}
	const limit = 256 * 1024
	b, e := io.ReadAll(io.LimitReader(c, limit+1))
	if e != nil || len(b) > limit || ctx.Err() != nil || !utf8.Valid(b) {
		return nil
	}
	lines := qrcLines(string(b))
	if !hasWords(lines) {
		lines = parseLines(string(b))
	}
	if !usableLyrics(lines) || !hasWords(lines) {
		return nil
	}
	return lines
}

// Real line timing is immediately usable. Only a matching word-timed result
// may supersede it. Never wait for the optional service to start playback.
func (p *maPlayer) upgradeWords(ctx context.Context, id, mid string) {
	lines := lookupWords(ctx, mid)
	if len(lines) == 0 {
		return
	}
	p.h.mu.Lock()
	defer p.h.mu.Unlock()
	s := p.room.State
	if ctx.Err() != nil || p.room.player != p || !s.OutputReady || s.Current == nil || s.Current.EntryID != id || p.h.preferences().Lyrics == "library" {
		return
	}
	cur := *s.Current
	cur.HasLyrics = true
	s.Current = &cur
	s.Lyrics = lines
	p.publish(s, p.room.Clock)
}

// Serve an independent view so offset adjustments never modify the source
// timing, clock, seek position, MV offset or a snapshot held by another client.
// Legacy clients interpolate any line without words. A single 1 ms segment
// makes such a line light as a unit without inventing a per-syllable beat.
func displayLines(lines []Line, earlier int64) []Line {
	if len(lines) == 0 {
		return lines
	}
	out := make([]Line, len(lines))
	for i, line := range lines {
		line.At = max(0, line.At-earlier)
		if len(line.Words) == 0 {
			line.Words = []Word{{At: line.At, End: line.At + 1, Text: line.Text}}
		} else if earlier != 0 {
			var w []Word
			prefix := ""
			for _, word := range line.Words {
				word.At = max(0, word.At-earlier)
				word.End -= earlier
				if word.End <= 0 {
					prefix += word.Text
					continue
				}
				w = append(w, word)
			}
			if prefix != "" {
				if len(w) > 0 && w[0].At == 0 {
					w[0].Text = prefix + w[0].Text
				} else {
					w = append([]Word{{At: 0, End: 1, Text: prefix}}, w...)
				}
			}
			line.Words = w
		}
		out[i] = line
	}
	return out
}

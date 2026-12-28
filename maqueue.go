package main

import (
	"context"
	"math"
	"slices"
	"sync"
	"time"
)

type maItem struct {
	Entry     string   `json:"queue_item_id"`
	Duration  float64  `json:"duration"`
	Available bool     `json:"available"`
	Media     *maTrack `json:"media_item"`
}
type maQueue struct {
	Ended   bool    `json:"ended"`
	Resume  float64 `json:"resume_pos"`
	Locked  *int    `json:"last_locked_index"`
	ID      string  `json:"queue_id"`
	Status  string  `json:"state"`
	Items   int     `json:"items"`
	Index   *int    `json:"current_index"`
	Current *maItem `json:"current_item"`
	Next    *maItem `json:"next_item"`
	Elapsed float64 `json:"elapsed_time"`
	Updated float64 `json:"elapsed_time_last_updated"`
}

// A timeout stops the audio stream, not the queue. MA can leave the last
// item selected even after natural completion, so check ended independently.
func (p *maPlayer) loadQueue(ctx context.Context) (maQueue, error) {
	var q maQueue
	if err := p.m.call(ctx, "player_queues/get", map[string]any{"queue_id": p.queueID}, &q); err != nil {
		return q, err
	}
	if q.ID != "" && q.ID != p.queueID {
		return q, errNoOutput
	}
	if q.Ended || q.Items == 0 {
		q.Current = nil
	} else if q.Current == nil && q.Index != nil && *q.Index >= 0 && *q.Index < q.Items {
		// Some stopped outputs only retain the current index. Resolve it
		// against the live queue, never against an earlier song list.
		var row []maItem
		if err := p.m.call(ctx, "player_queues/items", map[string]any{"queue_id": p.queueID, "offset": *q.Index, "limit": 1}, &row); err != nil {
			return q, err
		}
		if len(row) == 0 || row[0].Entry == "" {
			return q, errStale
		}
		q.Current = &row[0]
	}
	return q, nil
}

func asSong(i *maItem) Song {
	track := i.Media.display()
	track.EntryID = i.Entry
	if i.Duration > 0 {
		track.Duration = int64(i.Duration * 1000)
	}
	return track
}
func sameItem(a, b *Song) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// Called with p.mu, never with hub.mu. Only publish verified states of this
// particular output. MA owns the playing queue and automatic transitions.
func (p *maPlayer) refresh(ctx context.Context, force bool) error {
	if p.queueID == "" {
		if err := p.resolvePlayer(ctx); err != nil {
			return err
		}
	}
	if err := p.currentSource(ctx); err != nil {
		return err
	}
	q, err := p.loadQueue(ctx)
	if err != nil {
		return err
	}
	if q.ID != p.queueID {
		return errNoOutput
	}
	id := ""
	var cur *Song
	var lines []Line
	if q.Current != nil {
		if !p.m.accepts(q.Current.Media) {
			return errUnavailable
		}
		s := asSong(q.Current)
		cur = &s
		id = s.EntryID
		lines = trackLyrics(q.Current.Media)
	}
	offset := 0
	if q.Index != nil {
		offset = max(0, *q.Index)
	}
	p.locked = 0
	if q.Locked != nil {
		p.locked = max(0, *q.Locked-offset)
	}
	if q.Items == 0 || cur == nil {
		p.items = nil
		p.lastQueue = time.Time{}
	} else if force || p.lastItem != id || min(101, q.Items-offset) != len(p.items) || time.Since(p.lastQueue) > 6*time.Second {
		var items []maItem
		if err := p.m.call(ctx, "player_queues/items", map[string]any{"queue_id": p.queueID, "offset": offset, "limit": 101}, &items); err != nil {
			return err
		}
		p.items = items
		p.lastQueue = time.Now()
	}
	p.lastItem = id
	next := []Song{}
	started := false
	for i := range p.items {
		item := &p.items[i]
		if item.Entry == id {
			started = true
			continue
		}
		if !started || !p.m.accepts(item.Media) {
			continue
		}
		next = append(next, asSong(item))
		if len(next) >= 100 {
			break
		}
	}
	paused := q.Status != "playing"
	label := "就绪"
	if q.Status == "buffering" {
		label = "缓冲中"
	}
	now := time.Now().UnixMilli()
	pos := int64(q.Elapsed * 1000)
	if paused && pos == 0 && q.Resume > 0 {
		pos = int64(q.Resume * 1000)
	}
	// A stale timestamp (e.g. NAS time reset) must not leap a whole track.
	if !paused && q.Updated > 0 {
		if d := now - int64(q.Updated*1000); d >= 0 && d < 30000 {
			pos += d
		}
	}
	pos = max(0, pos)
	if cur == nil {
		pos = 0
	} else if cur.Duration > 0 {
		pos = min(cur.Duration, pos)
	}
	p.h.mu.Lock()
	defer p.h.mu.Unlock()
	if p.room.player != p {
		return context.Canceled
	}
	prev := p.room.State
	video := ""
	var offsetMS int64
	if cur != nil {
		video, offsetMS = p.h.matchVideo(q.Current.Media)
		cur.MVAvailable = video != ""
	}
	p.resolveVideoLocked(q, cur, &video)
	p.room.videoID, p.room.videoOffset = video, offsetMS
	if cur == nil && (q.Ended || q.Items == 0) {
		p.room.mvChoices = nil
	}
	// Turn a requested clip into an entry-specific choice as soon as MA
	// assigns a queue ID, so removing and re-adding a song starts clean.
	if len(p.room.mvChoices) > 0 {
		for _, item := range p.items {
			clip, _ := p.h.matchVideo(item.Media)
			key := "pending:" + clip
			if clip != "" && p.room.mvChoices[key] {
				delete(p.room.mvChoices, key)
				p.room.mvChoices[item.Entry] = true
			}
		}
	}
	if q.Status == "idle" && cur != nil && prev.Paused && prev.Instance == id && prev.Position > 0 && q.Elapsed == 0 {
		pos = prev.Position
	}
	if id != "" && prev.Instance == id && len(prev.Lyrics) > 0 && (!usableLyrics(lines) || (hasWords(prev.Lyrics) && !hasWords(lines))) {
		lines = prev.Lyrics
	}
	if cur != nil && len(lines) > 0 {
		cur.HasLyrics = true
	}
	fresh := prev
	fresh.MV = ""
	fresh.MVOnline = false
	fresh.MVBaseOffset = 0
	fresh.MVOffset = 0
	if video != "" && p.room.mvChoices[id] {
		fresh.MV = video
		fresh.MVOnline = p.room.selected.mid != ""
		fresh.MVBaseOffset = offsetMS
		fresh.MVOffset = p.room.displayOffset(id)
	}
	if fresh.MV != prev.MV || prev.Instance != id || !fresh.MVOnline {
		fresh.MVStatus = ""
		fresh.MVReady = false
	}
	fresh.OutputReady = true
	fresh.CanConnect = false
	fresh.CanLogout = p.m.domain == "qqmusic"
	fresh.Connected = true
	fresh.SourceStatus = label
	fresh.Current = cur
	fresh.Queue = next
	fresh.Paused = paused
	fresh.HasPrevious = cur != nil && offset > 0
	fresh.CanSeek = cur != nil && cur.Duration > 0
	fresh.CanReduce = cur != nil
	if id == "" || prev.Instance != id {
		fresh.Vocal = true
	}
	fresh.Instance = id
	fresh.Lyrics = lines
	fresh.Position = pos
	fresh.PlaybackError = ""
	// Correct sustained position error sooner for short individually timed
	// syllables. Keep the original threshold for ordinary playback.
	tolerance := 350.0
	if hasWords(lines) && !paused {
		tolerance = 120
	}
	if force || prev.MV != fresh.MV || prev.MVOffset != fresh.MVOffset || prev.MVOnline != fresh.MVOnline || prev.HasPrevious != fresh.HasPrevious || prev.Paused != paused || prev.Instance != id || !prev.OutputReady || !prev.Connected || prev.SourceStatus != label || !slices.Equal(prev.Queue, next) || !sameItem(prev.Current, cur) || len(prev.Lyrics) != len(lines) || hasWords(prev.Lyrics) != hasWords(lines) || math.Abs(float64(p.room.position(now)-pos)) > tolerance {
		p.publish(fresh, now)
	}
	if id != p.lyricsID {
		if p.stopLyrics != nil {
			p.stopLyrics()
			p.stopLyrics = nil
		}
		p.lyricsID = id
		if id != "" {
			needLines := !usableLyrics(lines)
			mid := ""
			if !hasWords(lines) {
				mid = p.wordRequest(q.Current.Media)
			}
			if needLines || mid != "" {
				lookup, cancel := context.WithTimeout(p.ctx, 22*time.Second)
				p.stopLyrics = cancel
				track := *q.Current.Media
				if track.Duration <= 0 {
					track.Duration = q.Current.Duration
				}
				go func() {
					defer cancel()
					var wg sync.WaitGroup
					if mid != "" {
						wg.Add(1)
						go func() { defer wg.Done(); p.upgradeWords(lookup, id, mid) }()
					}
					if needLines {
						p.getLyrics(lookup, id, &track)
					}
					wg.Wait()
				}()
			}
		}
	}
	return nil
}
func (p *maPlayer) watch() {
	interval := 100 * time.Millisecond
	for {
		select {
		case <-p.ctx.Done():
			return
		case <-time.After(interval):
		}
		p.mu.Lock()
		err := p.refresh(p.ctx, false)
		playing := p.lastItem != ""
		p.mu.Unlock()
		if err != nil {
			if p.ctx.Err() != nil {
				return
			}
			p.status(err)
			if err == errNoOutput {
				interval = 500 * time.Millisecond
			} else {
				interval = 3 * time.Second
			}
		} else if playing {
			interval = 600 * time.Millisecond
		} else {
			interval = 2 * time.Second
		}
	}
}

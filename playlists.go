package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"slices"
	"strings"
	"time"
)

type playlist struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}
type playlistPage struct {
	Playlists []playlist `json:"playlists"`
	More      bool       `json:"hasMore"`
}
type listTicket struct {
	source, id string
	until      time.Time
}
type providerList struct {
	ID       string `json:"item_id"`
	Title    string `json:"name"`
	Kind     string `json:"media_type"`
	Provider string `json:"provider"`
	Links    []struct {
		Domain    string `json:"provider_domain"`
		Instance  string `json:"provider_instance"`
		Available bool   `json:"available"`
	} `json:"provider_mappings"`
}

func requestSync(ctx context.Context) error {
	path := os.Getenv("STARMIC_SYNC_SOCKET")
	if path == "" {
		return errors.New("未启用手动同步")
	}
	conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", path)
	if err != nil {
		return errors.New("同步服务未连接")
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(24 * time.Second))
	if _, err = io.WriteString(conn, "SYNC\n"); err != nil {
		return errNoLibrary
	}
	b, err := io.ReadAll(io.LimitReader(conn, 32))
	if err != nil {
		return errors.New("同步超时，请稍后查看")
	}
	switch string(b) {
	case "ok":
		return nil
	case "busy":
		return errors.New("请间隔 30 秒再同步")
	case "timeout":
		return errors.New("同步尚未完成，请稍后查看")
	case "unavailable":
		return errNoProvider
	}
	return errors.New("歌单同步失败")
}

func (p *maPlayer) lists(ctx context.Context, key string, page int, refresh bool) (any, error) {
	const size = 50
	if page < 0 || page > 199 || refresh && (page != 0 || key == "") {
		return nil, errStale
	}
	if p.m.domain != "qqmusic" {
		return nil, errNoProvider
	}
	source, err := p.m.qqSource(ctx)
	if err != nil {
		return nil, err
	}
	if source == "" {
		return nil, errNoProvider
	}
	now := time.Now()
	if key == "" {
		var rows []providerList
		if err := p.m.call(ctx, "music/playlists/library_items", map[string]any{"provider": source, "limit": size + 1, "offset": page * size}, &rows); err != nil {
			return nil, err
		}
		out := playlistPage{Playlists: []playlist{}, More: len(rows) > size}
		p.searchMu.Lock()
		defer p.searchMu.Unlock()
		if p.playlists == nil {
			p.playlists = make(map[string]listTicket)
		}
		for k, v := range p.playlists {
			if !now.Before(v.until) || v.source != source {
				delete(p.playlists, k)
			}
		}
		for _, row := range rows[:min(size, len(rows))] {
			if row.Kind != "playlist" || row.Provider != "library" || row.ID == "" || row.Title == "" || len(row.Links) != 1 {
				continue
			}
			link := row.Links[0]
			if !link.Available || link.Domain != "qqmusic" || link.Instance != source {
				continue
			}
			id := digest(p.room.ID + ":" + source + ":" + row.ID)[:24]
			p.playlists[id] = listTicket{source, row.ID, now.Add(2 * time.Hour)}
			out.Playlists = append(out.Playlists, playlist{id, row.Title})
		}
		return out, nil
	}
	p.searchMu.Lock()
	t, ok := p.playlists[key]
	p.searchMu.Unlock()
	if !ok || t.source != source || now.After(t.until) {
		return nil, errors.New("请重新打开歌单")
	}
	args := map[string]any{"item_id": t.id, "provider_instance_id_or_domain": "library", "offset": page * size, "limit": size + 1, "force_refresh": refresh}
	var raw []json.RawMessage
	if err := p.m.call(ctx, "music/playlists/playlist_tracks", args, &raw); err != nil {
		return nil, err
	}
	result := Results{Songs: []Song{}, HasMore: len(raw) > size}
	p.h.mu.Lock()
	probe := p.canProbeLocked()
	p.h.mu.Unlock()
	p.searchMu.Lock()
	defer p.searchMu.Unlock()
	if p.playlists[key].source != source {
		return nil, errStale
	}
	p.trimTickets(now)
	for _, item := range raw[:min(size, len(raw))] {
		var track maTrack
		if json.Unmarshal(item, &track) != nil || !p.m.accepts(&track) {
			continue
		}
		valid := true
		for _, l := range track.Links {
			if l.Available && (l.Domain != p.m.domain || l.Instance != source) {
				valid = false
			}
		}
		if !valid {
			continue
		}
		song := track.display()
		video, _ := p.h.matchVideo(&track)
		song.MVAvailable = video != ""
		if song.Playable {
			tk := ticket{video: video, uri: track.URI, until: now.Add(30 * time.Minute)}
			// An MA Track from the playlist avoids a sequential item lookup per
			// URI for a long batch. These objects never come from the browser.
			if track.ID != "" && (track.Provider == source || track.Provider == p.m.domain) && len(item) <= 8192 && len(track.Links) > 0 {
				tk.track = item
			}
			p.ticketVideo(&song, &track, tk, probe)
		}
		result.Songs = append(result.Songs, song)
	}
	return result, nil
}

func positions(q []Song, entry, target string) (int, int, error) {
	from := slices.IndexFunc(q, func(s Song) bool { return s.EntryID == entry })
	to := slices.IndexFunc(q, func(s Song) bool { return s.EntryID == target })
	if entry == "" || target == "" || from < 0 || to < 0 || from == to {
		return 0, 0, errStale
	}
	return from, to, nil
}

func (p *maPlayer) batch(ids []string, s State) ([]any, error) {
	if len(ids) == 0 || len(ids) > 100 {
		return nil, errors.New("请选择 1 至 100 首歌曲")
	}
	skip := map[string]bool{}
	if s.Current != nil {
		skip[s.Current.ID] = true
	}
	for _, song := range s.Queue {
		skip[song.ID] = true
	}
	p.searchMu.Lock()
	defer p.searchMu.Unlock()
	var items []any
	for _, id := range ids {
		if skip[id] {
			continue
		}
		tk, ok := p.tickets[id]
		if !ok || strings.TrimSpace(id) == "" || time.Now().After(tk.until) {
			return nil, errors.New("请刷新歌单")
		}
		skip[id] = true
		if len(tk.track) > 0 {
			items = append(items, tk.track)
		} else {
			items = append(items, tk.uri)
		}
	}
	if len(items) == 0 {
		return nil, errors.New("歌曲已点")
	}
	if len(items)+len(s.Queue) > 100 {
		return nil, errors.New("待唱位置不足")
	}
	return items, nil
}

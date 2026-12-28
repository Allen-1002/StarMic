package main

import (
	"context"
	"errors"
	"time"
)

// Only inspect the instance identifiers in StarMic's dedicated MA account.
// Do not read stored credentials, guess an id, or act on another provider.
func (m *musicLibrary) qqSource(ctx context.Context) (string, error) {
	if m.domain != "qqmusic" {
		return "", errPermission
	}
	var list []struct {
		Domain string `json:"domain"`
		ID     string `json:"instance_id"`
	}
	err := m.call(ctx, "config/providers", map[string]any{"provider_domain": "qqmusic", "include_values": false, "include_unavailable": true}, &list)
	if err != nil {
		return "", err
	}
	id := ""
	for _, cfg := range list {
		if cfg.Domain != "qqmusic" {
			continue
		}
		if cfg.ID == "" || id != "" {
			return "", errors.New("请在资料库选择账号")
		}
		id = cfg.ID
	}
	return id, nil
}

// The MA provider is shared across the household. Quiesce only StarMic's
// active players. No deletion request is sent to the external account.
func (h *hub) disconnectQQ(ctx context.Context, owner *room) connectResult {
	flow := &h.enrollment
	flow.mu.Lock()
	defer flow.mu.Unlock()
	h.mu.Lock()
	allowed := owner == nil || (owner.State.CanLogout && owner.player != nil && owner.State.Connected)
	h.mu.Unlock()
	if !allowed || flow.id != "" {
		return connectionError("请确认当前账号状态")
	}
	id, err := h.library.qqSource(ctx)
	if err != nil {
		return connectionError(err.Error())
	}
	if id == "" {
		return connectionError("账号未连接")
	}
	h.mu.Lock()
	players := []*maPlayer{}
	for _, room := range h.rooms {
		if room.player != nil && room.State.Mode == libraryMode {
			players = append(players, room.player)
		}
	}
	h.mu.Unlock()
	for _, p := range players {
		p.mu.Lock()
		p.lastSource = time.Time{}
		p.searchMu.Lock()
		clear(p.tickets)
		clear(p.playlists)
		p.searchMu.Unlock()
		h.mu.Lock()
		if p.room.player == p {
			v := p.room.State
			v.OutputReady = false
			v.Paused = true
			v.SourceStatus = "正在退出"
			v.CanLogout = false
			p.publish(v, time.Now().UnixMilli())
		}
		h.mu.Unlock()
		if p.queueID != "" {
			_ = h.library.call(ctx, "player_queues/clear", map[string]any{"queue_id": p.queueID}, nil)
		}
		p.mu.Unlock()
	}
	// The provider may take time to unload. Confirm removal even if the
	// request timed out after MA committed the local configuration change.
	err = h.library.call(ctx, "config/providers/remove", map[string]any{"instance_id": id}, nil)
	verify, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	after, check := h.library.qqSource(verify)
	removed := check == nil && after == ""
	h.mu.Lock()
	for _, room := range h.rooms {
		if room.State.Mode != libraryMode {
			continue
		}
		if room.player != nil {
			room.player.cancel()
			room.player = nil
		}
		v := &room.State
		v.CanLogout = !removed
		v.CanConnect = removed
		v.OutputReady = false
		v.Paused = true
		v.Position = 0
		v.Lyrics = nil
		v.Queue = nil
		v.Current = nil
		v.MV = ""
		v.MVOffset = 0
		room.mvChoices = nil
		room.videoRoom = videoRoom{}
		v.MVOnline = false
		v.MVStatus = ""
		v.MVReady = false
		v.MVBaseOffset = 0
		room.videoID = ""
		v.Instance = ""
		v.PlaybackError = ""
		v.SourceStatus = "连接中"
		if removed {
			v.SourceStatus = "QQ 音乐待连接"
		}
		v.Version++
		close(room.changed)
		room.changed = make(chan struct{})
	}
	h.mu.Unlock()
	if !removed {
		if err != nil {
			return connectionError("退出失败，请重试")
		}
		return connectionError("退出状态待确认")
	}
	return connectResult{Status: "disconnected"}
}

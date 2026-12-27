package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// Catalog is search metadata only. It grants neither playback permission nor
// a media URL. It can never turn a result into a playable queue entry.
// Contract: github.com/tencentmusic/qqmusic-skills (qqmusic/discover.md).
type Catalog struct {
	key    string
	client *http.Client
}
type Results struct {
	Songs   []Song `json:"songs"`
	HasMore bool   `json:"hasMore"`
}

func newCatalog(key string) *Catalog {
	if key == "" {
		return nil
	}
	return &Catalog{key: key, client: &http.Client{
		Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}
func (h *hub) providerMode() string {
	if h.library != nil {
		return libraryMode
	}
	if h.catalog != nil {
		return "catalog"
	}
	return disabledMode
}
func (c *Catalog) lookup(ctx context.Context, word string, page int) (Results, error) {
	var result = Results{Songs: []Song{}}
	word = strings.TrimSpace(word)
	if word == "" {
		return result, nil
	}
	if page < 0 || page > 99 || len([]rune(word)) > 100 {
		return result, errors.New("搜索范围无效")
	}
	data, err := json.Marshal(map[string]any{
		"comm":   map[string]string{"skill_version": "0.0.5"},
		"params": map[string]any{"keyword": word, "type": "0", "page": page},
	})
	if err != nil {
		return result, errors.New("无效搜索")
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://a.y.qq.com/discover/search", bytes.NewReader(data))
	if err != nil {
		return result, errors.New("服务不可用")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.key)
	resp, err := c.client.Do(req)
	if err != nil {
		return result, errors.New("搜索连接失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return result, errors.New("搜索授权失效")
	}
	if resp.StatusCode != 200 {
		return result, errors.New("搜索暂时不可用")
	}
	var obj struct {
		Ret     int                                              `json:"ret"`
		Sub     int                                              `json:"sub_ret"`
		HasMore bool                                             `json:"hasMore"`
		Songs   []struct{ SongMid, SongName, SingerName string } `json:"songs"`
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || json.Unmarshal(b, &obj) != nil || obj.Ret != 0 || obj.Sub != 0 {
		return result, errors.New("搜索请求未成功")
	}
	result.HasMore = obj.HasMore
	for _, v := range obj.Songs {
		if v.SongMid == "" || v.SongName == "" {
			continue
		}
		result.Songs = append(result.Songs, Song{ID: v.SongMid, Title: v.SongName, Artist: v.SingerName})
	}
	return result, nil
}

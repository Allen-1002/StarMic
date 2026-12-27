package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	mvManifestName = "index.json"
	maxMVResponse  = 1 << 20
	mvToleranceMs  = 1000
)

var (
	mvMediaID = regexp.MustCompile(`^[a-f0-9]{24}$`)
	mvQuality = regexp.MustCompile(`^[1-9][0-9]{2,3}p$`)
)

type mvManifestRow struct {
	File       string `json:"file"`
	SongMID    string `json:"songMid"`
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	DurationMs int64  `json:"durationMs"`
	Quality    string `json:"quality"`
	OffsetMs   int64  `json:"offsetMs"`
}

type mvFile struct {
	id       string
	path     string
	height   int
	offsetMs int64
	duration int64
	info     os.FileInfo
}

type mvCatalog struct {
	dir      string
	rootInfo os.FileInfo
	files    map[string]mvFile
	byMID    map[string][]mvFile
	byName   map[string][]mvFile
}

func loadMV(dir string) (*mvCatalog, error) {
	c := &mvCatalog{
		files:  make(map[string]mvFile),
		byMID:  make(map[string][]mvFile),
		byName: make(map[string][]mvFile),
	}
	if dir == "" {
		return c, nil
	}
	var err error
	c.dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(c.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	c.rootInfo, err = root.Stat(".")
	if err != nil {
		return nil, err
	}

	// A missing manifest leaves the feature disabled. An invalid manifest
	// publishes no partial catalog, so an operator can fix it and restart.
	if _, err := root.Lstat(mvManifestName); errors.Is(err, fs.ErrNotExist) {
		return c, nil
	} else if err != nil {
		return nil, err
	}
	manifest, info, err := openMVRegular(root, mvManifestName)
	if err != nil {
		return nil, fmt.Errorf("MV manifest: %w", err)
	}
	defer manifest.Close()
	if info.Size() > maxMVResponse {
		return nil, errors.New("MV manifest exceeds 1 MiB")
	}
	b, err := io.ReadAll(io.LimitReader(manifest, maxMVResponse+1))
	if err != nil {
		return nil, err
	}
	var index struct {
		Videos []mvManifestRow `json:"videos"`
	}
	if len(b) > maxMVResponse || json.Unmarshal(b, &index) != nil || index.Videos == nil {
		return nil, errors.New("invalid MV manifest")
	}
	for i, row := range index.Videos {
		if err := c.add(root, row); err != nil {
			return nil, fmt.Errorf("MV manifest row %d: %w", i+1, err)
		}
	}
	return c, nil
}

func normalizedMVName(title, artist string) string {
	title, artist = strings.TrimSpace(title), strings.TrimSpace(artist)
	if title == "" || artist == "" || strings.ContainsRune(title, 0) || strings.ContainsRune(artist, 0) {
		return ""
	}
	return strings.ToLower(title) + "\x00" + strings.ToLower(artist)
}

func mvHeight(quality string) int {
	if !mvQuality.MatchString(quality) {
		return 0
	}
	height, _ := strconv.Atoi(strings.TrimSuffix(quality, "p"))
	return height
}

func (c *mvCatalog) add(root *os.Root, row mvManifestRow) error {
	height := mvHeight(row.Quality)
	if height == 0 || row.OffsetMs < -600000 || row.OffsetMs > 600000 ||
		row.DurationMs < 0 || row.DurationMs > 24*60*60*1000 {
		return errors.New("invalid quality, duration or offset")
	}
	name := normalizedMVName(row.Title, row.Artist)
	if row.SongMID != "" {
		if !songMID.MatchString(row.SongMID) {
			return errors.New("invalid songMid")
		}
	} else if name == "" || row.DurationMs == 0 {
		return errors.New("specify songMid or title, artist and durationMs")
	}
	path, err := filepath.Localize(row.File)
	if err != nil || strings.Contains(row.File, "\\") || !strings.EqualFold(filepath.Ext(path), ".mp4") {
		return errors.New("expected a relative MP4 path")
	}
	file, info, err := openMVRegular(root, path)
	if err != nil {
		return err
	}
	defer file.Close()
	if !hasMP4Header(file, info.Size()) {
		return errors.New("invalid MP4 header")
	}
	id := digest("local-mv:" + row.File)[:24]
	if _, duplicate := c.files[id]; duplicate {
		return errors.New("duplicate MP4 file")
	}
	video := mvFile{id: id, path: path, height: height, offsetMs: row.OffsetMs, duration: row.DurationMs, info: info}
	if row.SongMID != "" {
		for _, existing := range c.byMID[row.SongMID] {
			if existing.height == video.height {
				return errors.New("duplicate video quality for songMid")
			}
		}
		c.byMID[row.SongMID] = append(c.byMID[row.SongMID], video)
	} else {
		// Reject ambiguous no-MID entries which could both match a track at
		// this quality using the permitted duration rounding tolerance.
		for _, existing := range c.byName[name] {
			if existing.height == video.height && absMVDelta(existing.duration-video.duration) <= 2*mvToleranceMs {
				return errors.New("ambiguous video quality for track metadata")
			}
		}
		c.byName[name] = append(c.byName[name], video)
	}
	c.files[id] = video
	return nil
}

func openMVRegular(root *os.Root, name string) (*os.File, os.FileInfo, error) {
	before, err := root.Lstat(name)
	if err != nil {
		return nil, nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, nil, errors.New("expected a regular file")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(before, info) {
		file.Close()
		return nil, nil, errors.New("file changed while opening")
	}
	return file, info, nil
}

func hasMP4Header(f *os.File, size int64) bool {
	var header [16]byte
	if _, err := f.ReadAt(header[:], 0); err != nil || string(header[4:8]) != "ftyp" {
		return false
	}
	boxSize := uint64(binary.BigEndian.Uint32(header[:4]))
	minSize := uint64(16)
	if boxSize == 1 {
		boxSize = binary.BigEndian.Uint64(header[8:])
		minSize = 24
	}
	return boxSize >= minSize && boxSize <= uint64(size)
}

func (c *mvCatalog) count() int {
	if c == nil {
		return 0
	}
	return len(c.files)
}

func absMVDelta(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

func (c *mvCatalog) match(t *maTrack, quality string) (id string, offsetMs int64) {
	if c == nil || t == nil || !t.Playable {
		return "", 0
	}
	options := c.byMID[qqMID(t)]
	if len(options) == 0 {
		if t.Duration <= 0 || t.Duration > 24*60*60 || math.IsNaN(t.Duration) {
			return "", 0
		}
		display := t.display()
		elapsed := int64(math.Round(t.Duration * 1000))
		for _, v := range c.byName[normalizedMVName(display.Title, display.Artist)] {
			if absMVDelta(v.duration-elapsed) <= mvToleranceMs {
				options = append(options, v)
			}
		}
	}
	wanted := mvHeight(quality)
	if wanted == 0 {
		wanted = 9999
	}
	var best mvFile
	for _, v := range options {
		if best.id == "" ||
			(v.height <= wanted && (best.height > wanted || v.height > best.height)) ||
			(v.height > wanted && best.height > wanted && v.height < best.height) {
			best = v
		}
	}
	return best.id, best.offsetMs
}

func (c *mvCatalog) open(id string) (*os.File, error) {
	if c == nil || !mvMediaID.MatchString(id) {
		return nil, fs.ErrNotExist
	}
	item, ok := c.files[id]
	if !ok {
		return nil, fs.ErrNotExist
	}
	root, err := os.OpenRoot(c.dir)
	if err != nil {
		return nil, fs.ErrNotExist
	}
	defer root.Close()
	rootInfo, err := root.Stat(".")
	if err != nil || !os.SameFile(rootInfo, c.rootInfo) {
		return nil, fs.ErrNotExist
	}
	file, info, err := openMVRegular(root, item.path)
	if err != nil {
		return nil, fs.ErrNotExist
	}
	if !os.SameFile(info, item.info) || info.Size() != item.info.Size() ||
		!info.ModTime().Equal(item.info.ModTime()) || !hasMP4Header(file, info.Size()) {
		file.Close()
		return nil, fs.ErrNotExist
	}
	return file, nil
}

// Both upstreams provide search metadata. No client-facing results carry
// the returned links, and metadata IDs are never inserted in MA's tickets.
type mvMetadata struct {
	id       string
	title    string
	artist   string
	duration int64
}

var publicMVClient = &http.Client{
	Timeout: 2200 * time.Millisecond,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func searchMVMetadata(ctx context.Context, catalog *Catalog, word string, page int) (Results, error) {
	out := Results{Songs: []Song{}}
	word = strings.TrimSpace(word)
	if word == "" {
		return out, nil
	}
	if page < 0 || page > 4 || utf8.RuneCountInString(word) > 96 || strings.Contains(word, "://") {
		return out, errors.New("请输入歌名或歌手")
	}
	ctx, cancel := context.WithTimeout(ctx, 2200*time.Millisecond)
	defer cancel()
	var rows []mvMetadata
	var more bool
	var err error
	if catalog != nil {
		rows, more, err = officialMVMetadata(ctx, catalog, word, page)
	} else {
		rows, more, err = publicMVMetadata(ctx, publicMVClient, word, page)
	}
	if err != nil {
		return out, err
	}
	seen := map[string]bool{}
	for _, v := range rows {
		title := strings.TrimSpace(v.title)
		id := strings.TrimSpace(v.id)
		if id == "" || title == "" || seen[id] {
			continue
		}
		seen[id] = true
		out.Songs = append(out.Songs, Song{
			ID: "mv-" + digest(id)[:24], Title: title, Artist: strings.TrimSpace(v.artist), Duration: v.duration,
		})
	}
	out.HasMore = more && page < 4
	return out, nil
}

func officialMVMetadata(ctx context.Context, c *Catalog, word string, page int) ([]mvMetadata, bool, error) {
	data, err := json.Marshal(map[string]any{
		"comm":   map[string]string{"skill_version": "0.0.5"},
		"params": map[string]any{"keyword": word, "type": "3", "page": page},
	})
	if err != nil {
		return nil, false, err
	}
	var response struct {
		Ret     *int `json:"ret"`
		Sub     int  `json:"sub_ret"`
		HasMore bool `json:"hasMore"`
		MVs     []struct {
			ID     string `json:"mvVid"`
			Title  string `json:"mvName"`
			Artist string `json:"singerName"`
		} `json:"mvs"`
	}
	err = readMVResponse(ctx, c.client, "https://a.y.qq.com/discover/search", c.key, data, &response)
	if err != nil || response.Ret == nil || *response.Ret != 0 || response.Sub != 0 {
		return nil, false, errors.New("QQ 音乐 MV 元数据搜索失败")
	}
	rows := make([]mvMetadata, 0, len(response.MVs))
	for _, m := range response.MVs {
		rows = append(rows, mvMetadata{id: m.ID, title: m.Title, artist: m.Artist})
	}
	return rows, response.HasMore, nil
}

func publicMVMetadata(ctx context.Context, client *http.Client, word string, page int) ([]mvMetadata, bool, error) {
	data, err := json.Marshal(map[string]any{
		"comm": map[string]string{"uin": "0"},
		"req": map[string]any{
			"module": "music.search.SearchCgiService",
			"method": "DoSearchForQQMusicDesktop",
			"param":  map[string]any{"query": word, "search_type": 4, "num_per_page": 20, "page_num": page + 1},
		},
	})
	if err != nil {
		return nil, false, err
	}
	var response struct {
		Code *int
		Req  struct {
			Code *int
			Data struct {
				Meta struct {
					NextPage int
				}
				Body struct {
					MV struct {
						List []struct {
							ID       string `json:"v_id"`
							Title    string `json:"mv_name"`
							Artist   string `json:"singer_name"`
							Duration int64  `json:"duration"`
						}
					}
				}
			}
		}
	}
	err = readMVResponse(ctx, client, "https://u.y.qq.com/cgi-bin/musicu.fcg", "", data, &response)
	if err != nil || response.Code == nil || *response.Code != 0 || response.Req.Code == nil || *response.Req.Code != 0 {
		return nil, false, errors.New("QQ 音乐公开 MV 元数据暂时不可用")
	}
	rows := make([]mvMetadata, 0, len(response.Req.Data.Body.MV.List))
	for _, m := range response.Req.Data.Body.MV.List {
		var duration int64
		if m.Duration > 0 && m.Duration <= 24*60*60 {
			duration = m.Duration * 1000
		}
		rows = append(rows, mvMetadata{id: m.ID, title: m.Title, artist: m.Artist, duration: duration})
	}
	return rows, response.Req.Data.Meta.NextPage > page+1, nil
}

func readMVResponse(ctx context.Context, client *http.Client, endpoint, key string, data []byte, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("unexpected MV metadata status")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxMVResponse+1))
	if err != nil {
		return err
	}
	if len(b) > maxMVResponse {
		return errors.New("MV metadata response too large")
	}
	return json.Unmarshal(b, result)
}

func combineMVResults(tracks, metadata Results) Results {
	out := Results{Songs: []Song{}, HasMore: tracks.HasMore || metadata.HasMore}
	seen := map[string]bool{}
	for _, s := range tracks.Songs {
		if s.Playable && s.MVAvailable {
			out.Songs = append(out.Songs, s)
			if name := normalizedMVName(s.Title, s.Artist); name != "" {
				seen[name] = true
			}
		}
	}
	for _, s := range metadata.Songs {
		if !seen[normalizedMVName(s.Title, s.Artist)] {
			out.Songs = append(out.Songs, s)
		}
	}
	return out
}

func (p *maPlayer) searchMV(ctx context.Context, word string, page int) (Results, error) {
	type searchResult struct {
		value Results
		err   error
	}
	metadata := make(chan searchResult, 1)
	go func() {
		r, err := searchMVMetadata(ctx, p.h.catalog, word, page)
		metadata <- searchResult{r, err}
	}()
	tracks, trackErr := p.search(ctx, word, page)
	info := <-metadata
	p.matchResults(ctx, &tracks, &info.value)
	out := combineMVResults(tracks, info.value)
	if len(out.Songs) == 0 && info.err != nil && (trackErr != nil || p.h.mv.count() == 0) {
		return out, info.err
	}
	return out, nil
}

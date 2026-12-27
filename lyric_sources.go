package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"html"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Metadata only. This client is deliberately independent of MA authentication,
// queue tickets and the audio transport. A remote controller cannot supply a URL.
type lyricSources struct {
	client *http.Client
	lrclib bool
}

func newLyricSources() *lyricSources {
	return &lyricSources{client: &http.Client{
		Timeout:       3500 * time.Millisecond,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

var songMID = regexp.MustCompile(`^[a-zA-Z0-9]{8,32}$`)

// Do not turn a library's numeric database key into a QQ song MID.
func qqMID(t *maTrack) string {
	for _, l := range t.Links {
		if l.Domain == "qqmusic" && l.Available && songMID.MatchString(l.ItemID) {
			return l.ItemID
		}
	}
	if u, err := url.Parse(t.URI); err == nil && (u.Scheme == "qqmusic" || strings.HasPrefix(u.Scheme, "qqmusic--")) && u.Host == "track" {
		if id := strings.TrimPrefix(u.Path, "/"); songMID.MatchString(id) {
			return id
		}
	}
	return ""
}

func (s *lyricSources) fetch(ctx context.Context, endpoint string, body []byte, dest any) bool {
	method := http.MethodGet
	if body != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil || ctx.Err() != nil {
		return false
	}
	req.Header.Set("User-Agent", "StarMic/0.6 (lyrics)")
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if req.URL.Hostname() == "c.y.qq.com" || req.URL.Hostname() == "u.y.qq.com" {
		req.Header.Set("Referer", "https://y.qq.com/")
	}
	res, err := s.client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return false
	}
	const limit = 1 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(b) > limit {
		return false
	}
	b = bytes.TrimSpace(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")))
	// Some QQ lyric responses wrap JSON in a callback. Never execute it.
	if req.URL.Hostname() == "c.y.qq.com" {
		start, end := bytes.IndexByte(b, '{'), bytes.LastIndexByte(b, '}')
		if start < 0 || end <= start {
			return false
		}
		b = b[start : end+1]
	}
	return json.Unmarshal(b, dest) == nil
}

func (s *lyricSources) byMID(ctx context.Context, mid string) []Line {
	if !songMID.MatchString(mid) {
		return nil
	}
	q := url.Values{"songmid": {mid}, "format": {"json"}, "g_tk": {"5381"}, "inCharset": {"utf8"}, "outCharset": {"utf-8"}}
	var r struct {
		Code    int
		Retcode int
		Lyric   string
	}
	if !s.fetch(ctx, "https://c.y.qq.com/lyric/fcgi-bin/fcg_query_lyric_new.fcg?"+q.Encode(), nil, &r) || r.Code != 0 || r.Retcode != 0 {
		return nil
	}
	text, err := base64.StdEncoding.DecodeString(strings.TrimSpace(r.Lyric))
	if err != nil || !utf8.Valid(text) || len(text) > 256*1024 {
		return nil
	}
	return parseLines(html.UnescapeString(string(text)))
}

type lyricCandidate struct {
	MID      string  `json:"mid"`
	Title    string  `json:"name"`
	Subtitle string  `json:"subtitle"`
	Duration float64 `json:"interval"`
	Singers  []struct {
		Name string `json:"name"`
	} `json:"singer"`
}

var annotation = regexp.MustCompile(`[(（【\[][^)）】\]]*[)）】\]]`)
var variants = regexp.MustCompile(`(?i)\b(live|remix|acoustic|instrumental|karaoke|demo|cover|remaster(?:ed)?|edit)\b|现场|伴奏|翻唱|纯音乐|国语版|粤语版|演唱会|合唱版|加速版|慢速版|不插电`)

func titleBase(t string) string {
	base := strings.TrimSpace(annotation.ReplaceAllString(t, ""))
	if base == "" {
		return strings.TrimSpace(t)
	}
	return base
}
func compactName(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, s)
}
func (track *maTrack) matches(title, version string, artistNames []string, duration float64) bool {
	if track.Duration <= 0 || duration <= 0 || math.Abs(track.Duration-duration) > 4 {
		return false
	}
	name := compactName(titleBase(track.Title))
	if name == "" || name != compactName(titleBase(title)) {
		return false
	}
	kind := func(s string) string { return strings.ToLower(variants.FindString(s)) }
	if kind(track.Title+" "+track.Version) != kind(title+" "+version) {
		return false
	}
	for _, a := range track.Artists {
		key := compactName(a.Name)
		for _, other := range artistNames {
			if key != "" && key == compactName(other) {
				return true
			}
		}
	}
	return false
}

func (s *lyricSources) searchQQ(ctx context.Context, t *maTrack, skip string) []Line {
	var result struct {
		Code int
		Req  struct {
			Code int
			Data struct {
				Body struct {
					Song struct{ List []lyricCandidate }
				}
			}
		}
	}
	body, _ := json.Marshal(map[string]any{
		"comm": map[string]string{"ct": "19", "cv": "1859", "uin": "0"},
		"req": map[string]any{"module": "music.search.SearchCgiService", "method": "DoSearchForQQMusicDesktop",
			"param": map[string]any{"query": titleBase(t.Title) + " " + t.Artists[0].Name, "num_per_page": 10, "page_num": 1, "search_type": 0, "grp": 1}},
	})
	if !s.fetch(ctx, "https://u.y.qq.com/cgi-bin/musicu.fcg", body, &result) || result.Code != 0 || result.Req.Code != 0 {
		return nil
	}
	best, diff := "", math.Inf(1)
	for _, c := range result.Req.Data.Body.Song.List {
		if c.MID == skip || !songMID.MatchString(c.MID) {
			continue
		}
		var names []string
		for _, a := range c.Singers {
			names = append(names, a.Name)
		}
		if delta := math.Abs(t.Duration - c.Duration); delta < diff && t.matches(c.Title, c.Subtitle, names, c.Duration) {
			best, diff = c.MID, delta
		}
	}
	return s.byMID(ctx, best)
}

type lrcEntry struct {
	Title        string `json:"trackName"`
	Artist       string `json:"artistName"`
	Duration     float64
	Instrumental bool
	Synced       string `json:"syncedLyrics"`
}

func (s *lyricSources) searchLRC(ctx context.Context, t *maTrack) []Line {
	q := url.Values{"track_name": {t.Title}, "artist_name": {t.Artists[0].Name}}
	match := func(item lrcEntry) []Line {
		if item.Instrumental || !t.matches(item.Title, "", []string{item.Artist}, item.Duration) {
			return nil
		}
		return parseLines(item.Synced)
	}
	if t.Album.Name != "" {
		exact := url.Values{"track_name": {t.Title}, "artist_name": {t.Artists[0].Name}, "album_name": {t.Album.Name}, "duration": {strconv.Itoa(int(math.Round(t.Duration)))}}
		var row lrcEntry
		if s.fetch(ctx, "https://lrclib.net/api/get?"+exact.Encode(), nil, &row) {
			if lines := match(row); usableLyrics(lines) {
				return lines
			}
		}
	}
	q.Set("track_name", titleBase(t.Title))
	var rows []lrcEntry
	if !s.fetch(ctx, "https://lrclib.net/api/search?"+q.Encode(), nil, &rows) {
		return nil
	}
	var best []Line
	diff := math.Inf(1)
	for _, row := range rows {
		if d := math.Abs(t.Duration - row.Duration); d < diff {
			if lines := match(row); usableLyrics(lines) {
				best, diff = lines, d
			}
		}
	}
	return best
}

func usableLyrics(lines []Line) bool {
	return len(lines) > 1 && lines[len(lines)-1].At > lines[0].At
}

func (s *lyricSources) lookup(ctx context.Context, t *maTrack) []Line {
	mid := qqMID(t)
	if lines := s.byMID(ctx, mid); usableLyrics(lines) {
		return lines
	}
	if t.Duration <= 0 || len(t.Artists) == 0 || strings.TrimSpace(t.Artists[0].Name) == "" || len(t.Title) > 512 || len(t.Artists[0].Name) > 256 {
		return nil
	}
	if lines := s.searchQQ(ctx, t, mid); usableLyrics(lines) {
		return lines
	}
	if s.lrclib {
		return s.searchLRC(ctx, t)
	}
	return nil
}

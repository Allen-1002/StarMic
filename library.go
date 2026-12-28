package main

// Local, operator-authorized Music Assistant API. No vendor session, audio
// address, or filesystem path is sent to a remote control or accepted from it.
import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const libraryMode = "library"

var (
	errNoLibrary   = errors.New("资料库未连接")
	errNoOutput    = errors.New("电视音频未连接")
	errReconnect   = errors.New("QQ 音乐授权失效")
	errNoProvider  = errors.New("音源未连接")
	errPermission  = errors.New("资料库授权失效")
	errUnavailable = errors.New("歌曲不可播放")
	errStale       = errors.New("列表已更新")
	errLocked      = errors.New("下一首已预载，请调整后面的歌曲")
	errBusy        = errors.New("操作太频繁")
)

type musicLibrary struct {
	baseURL   string
	token     string
	pinHash   string
	domain    string
	label     string
	transport *http.Client
	lyrics    *lyricSources
}

func readCredential(file string) (string, error) {
	if file == "" {
		return "", errors.New("missing private file")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	value := strings.TrimSpace(string(data))
	if value == "" || len(value) > 8192 || strings.ContainsAny(value, "\r\n") {
		return "", errors.New("invalid credential format")
	}
	return value, nil
}

var providerName = regexp.MustCompile("^[a-z0-9_]{2,60}$")

func libraryConfig() (*musicLibrary, error) {
	root := strings.TrimRight(os.Getenv("STARMIC_MA_URL"), "/")
	if root == "" {
		return nil, nil
	}
	if err := validateOrigin(root); err != nil {
		return nil, errors.New("invalid STARMIC_MA_URL")
	}
	pin, err := readCredential(os.Getenv("STARMIC_TV_PIN_FILE"))
	if err != nil || !regexp.MustCompile("^[0-9]{8}$").MatchString(pin) {
		return nil, errors.New("set an 8-digit TV code in STARMIC_TV_PIN_FILE")
	}
	token, err := readCredential(os.Getenv("STARMIC_MA_TOKEN_FILE"))
	if err != nil {
		return nil, errors.New("invalid STARMIC_MA_TOKEN_FILE")
	}
	domain := env("STARMIC_MA_PROVIDER", "qqmusic")
	if !providerName.MatchString(domain) {
		return nil, errors.New("invalid STARMIC_MA_PROVIDER")
	}
	label := "音乐资料库"
	if domain == "qqmusic" {
		label = "QQ 音乐"
	}
	m := &musicLibrary{baseURL: root, token: token, pinHash: digest(pin), domain: domain, label: label,
		transport: &http.Client{Timeout: 9 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}
	if domain == "qqmusic" {
		switch mode := env("STARMIC_LYRICS", "qqmusic"); mode {
		case "library":
		case "qqmusic", "qqmusic+lrclib":
			m.lyrics = newLyricSources()
			m.lyrics.lrclib = mode == "qqmusic+lrclib"
		default:
			return nil, errors.New("invalid STARMIC_LYRICS")
		}
	}
	return m, nil
}
func (m *musicLibrary) allowPIN(pin string) bool {
	return subtle.ConstantTimeCompare([]byte(digest(pin)), []byte(m.pinHash)) == 1
}
func (m *musicLibrary) call(ctx context.Context, command string, args map[string]any, result any) error {
	if args == nil {
		args = map[string]any{}
	}
	b, e := json.Marshal(map[string]any{"message_id": randomID(), "command": command, "args": args})
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, m.baseURL+"/api", bytes.NewReader(b))
	if e != nil {
		return errNoLibrary
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+m.token)
	client := m.transport
	if _, batch := args["media"].([]any); command == "music/playlists/playlist_tracks" || (command == "player_queues/play_media" && batch) {
		extended := *client
		extended.Timeout = 22 * time.Second
		client = &extended
	}
	resp, e := client.Do(req)
	if e != nil {
		return errNoLibrary
	}
	defer resp.Body.Close()
	// Never forward provider error strings or a raw MA response into the UI.
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return errPermission
	}
	if resp.StatusCode == 429 {
		return errBusy
	}
	if resp.StatusCode != 200 {
		if resp.StatusCode >= 500 {
			return errNoLibrary
		}
		return errors.New("资料库未接受操作")
	}
	if result == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 32768))
		return nil
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(result) != nil {
		return errNoLibrary
	}
	return nil
}

type maTrack struct {
	URI      string  `json:"uri"`
	ID       string  `json:"item_id"`
	Provider string  `json:"provider"`
	Title    string  `json:"name"`
	Version  string  `json:"version"`
	Type     string  `json:"media_type"`
	Duration float64 `json:"duration"`
	Playable bool    `json:"is_playable"`
	Album    struct {
		Name string `json:"name"`
	} `json:"album"`
	Artists []struct {
		Name string `json:"name"`
	} `json:"artists"`
	Links []struct {
		ItemID    string `json:"item_id"`
		Domain    string `json:"provider_domain"`
		Instance  string `json:"provider_instance"`
		Available bool   `json:"available"`
	} `json:"provider_mappings"`
	Metadata struct {
		Sync string `json:"lrc_lyrics"`
		Text string `json:"lyrics"`
	} `json:"metadata"`
}

func (m *musicLibrary) accepts(t *maTrack) bool {
	if t == nil || t.Type != "track" || t.Title == "" || t.URI == "" {
		return false
	}
	u, e := url.Parse(t.URI)
	if e != nil || u.Host != "track" || u.User != nil || u.Path == "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	// An MA library item must have a matching provider mapping. Never accept
	// arbitrary locations, including HTTP, from a search hit or browser input.
	if u.Scheme != m.domain && u.Scheme != "library" && !strings.HasPrefix(u.Scheme, m.domain+"--") {
		return false
	}
	allowed := len(t.Links) == 0 && u.Scheme == m.domain
	for _, v := range t.Links {
		if !v.Available {
			continue
		}
		// A library URI is safe to resolve only if every available mapping
		// points at the selected source. Never silently substitute a recording.
		if u.Scheme == "library" && v.Domain != m.domain {
			return false
		}
		if v.Domain == m.domain {
			allowed = true
		}
	}
	return allowed
}
func (t maTrack) display() Song {
	artists := []string{}
	for _, v := range t.Artists {
		if v.Name != "" {
			artists = append(artists, v.Name)
		}
	}
	name := t.Title
	if t.Version != "" && !strings.Contains(name, t.Version) {
		name += " (" + t.Version + ")"
	}
	return Song{ID: digest(t.URI)[:24], Title: name, Artist: strings.Join(artists, " / "), Duration: int64(t.Duration * 1000), Playable: t.Playable, HasLyrics: t.Metadata.Sync != "" || t.Metadata.Text != ""}
}

type ticket struct {
	ref   videoRef
	video string
	track json.RawMessage
	uri   string
	until time.Time
}
type maPlayer struct {
	videoScan   string
	m           *musicLibrary
	h           *hub
	room        *room
	ctx         context.Context
	cancel      context.CancelFunc
	id          string     // stable Sendspin output id. Assigned once, not supplied by clients.
	mu          sync.Mutex // protects player identifiers, actions and queue transitions
	queueID     string
	lastSource  time.Time
	sourceError error
	lastQueue   time.Time
	lastItem    string
	items       []maItem
	locked      int
	lyricsID    string
	stopLyrics  context.CancelFunc
	searchMu    sync.Mutex
	tickets     map[string]ticket
	playlists   map[string]listTicket
}

func (p *maPlayer) search(ctx context.Context, word string, page int) (Results, error) {
	result := Results{Songs: []Song{}}
	word = strings.TrimSpace(word)
	if word == "" {
		return result, nil
	}
	if page < 0 || page > 4 || utf8.RuneCountInString(word) > 96 || strings.Contains(word, "://") {
		return result, errors.New("请输入歌名或歌手")
	}
	p.h.mu.Lock()
	ready := p.room.player == p && p.room.State.OutputReady
	probe := p.canProbeLocked()
	p.h.mu.Unlock()
	if !ready {
		if p.m.domain == "qqmusic" {
			return result, errors.New("QQ 音乐待连接")
		}
		return result, errNoOutput
	}
	const perPage = 20
	limit := (page+1)*perPage + 1
	var data struct {
		Tracks []maTrack `json:"tracks"`
	}
	err := p.m.call(ctx, "music/search", map[string]any{"search_query": word, "media_types": []string{"track"}, "providers": []string{p.m.domain}, "limit": limit}, &data)
	if err != nil {
		return result, err
	}
	now := time.Now()
	p.searchMu.Lock()
	defer p.searchMu.Unlock()
	p.h.mu.Lock()
	current := p.room.player == p && p.room.State.OutputReady && p.room.State.Connected
	p.h.mu.Unlock()
	if !current {
		return result, errNoOutput
	}
	p.trimTickets(now)
	seen := map[string]bool{}
	for _, track := range data.Tracks {
		if !p.m.accepts(&track) || seen[track.URI] {
			continue
		}
		seen[track.URI] = true
		if len(seen) <= page*perPage {
			continue
		}
		if len(result.Songs) == perPage {
			result.HasMore = page < 4
			break
		}
		song := track.display()
		video, _ := p.h.matchVideo(&track)
		song.MVAvailable = video != ""
		if song.Playable {
			p.ticketVideo(&song, &track, ticket{video: video, uri: track.URI, until: now.Add(15 * time.Minute)}, probe)
		}
		result.Songs = append(result.Songs, song)
	}
	return result, nil
}
func (p *maPlayer) currentSource(ctx context.Context) error {
	if time.Since(p.lastSource) < 15*time.Second {
		return p.sourceError
	}
	active, err := p.m.sourceActive(ctx)
	if err != nil {
		return err
	}
	p.lastSource = time.Now()
	p.sourceError = errNoProvider
	if active {
		p.sourceError = nil
	} else if p.m.domain == "qqmusic" {
		if id, e := p.m.qqSource(ctx); e == nil && id != "" {
			p.sourceError = errReconnect
		}
	}
	return p.sourceError
}
func (p *maPlayer) resolvePlayer(ctx context.Context) error {
	var players []struct {
		ID        string `json:"player_id"`
		Enabled   bool   `json:"enabled"`
		Available bool   `json:"available"`
		Protocols []struct {
			ID        string `json:"protocol_id"`
			Domain    string `json:"domain"`
			Available bool   `json:"available"`
		} `json:"protocols"`
	}
	if err := p.m.call(ctx, "players/all", nil, &players); err != nil {
		return err
	}
	for _, v := range players {
		if v.Enabled && v.Available {
			for _, link := range v.Protocols {
				if link.ID == p.id && link.Domain == "sendspin" && link.Available {
					p.queueID = v.ID
					return nil
				}
			}
		}
	}
	return errNoOutput
}

var stamp = regexp.MustCompile(`\[(\d{1,3}):([0-5]?\d)(?:[.:](\d{1,3}))?\]`)
var offsetTag = regexp.MustCompile(`(?i)\[offset:\s*([+-]?\d+)\]`)

func parseLines(raw string) []Line {
	if len(raw) > 256*1024 {
		return nil
	}
	var out []Line
	var shift int64
	if s := offsetTag.FindStringSubmatch(raw); len(s) == 2 {
		shift, _ = strconv.ParseInt(s[1], 10, 32)
	}
	raw = strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n")
	raw = strings.TrimPrefix(raw, "\ufeff")
	for _, line := range strings.Split(raw, "\n") {
		times := stamp.FindAllStringSubmatch(line, 8)
		if len(times) == 0 {
			continue
		}
		v := strings.TrimSpace(stamp.ReplaceAllString(line, ""))
		if v == "" || len(v) > 480 {
			continue
		}
		for _, x := range times {
			m, _ := strconv.Atoi(x[1])
			s, _ := strconv.Atoi(x[2])
			ms, _ := strconv.Atoi((x[3] + "000")[:3])
			at := max(0, int64((m*60+s)*1000+ms)-shift)
			out = append(out, enhancedLine(at, v, shift))
			if len(out) >= 500 {
				break
			}
		}
		if len(out) >= 500 {
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return boundTiming(out)
}
func trackLyrics(t *maTrack) []Line {
	if t == nil {
		return nil
	}
	lines := parseLines(t.Metadata.Sync)
	if !hasWords(lines) {
		if qrc := qrcLines(t.Metadata.Text); len(qrc) > 0 {
			return qrc
		}
		if qrc := qrcLines(t.Metadata.Sync); len(qrc) > 0 {
			return qrc
		}
		if !usableLyrics(lines) || strings.Contains(t.Metadata.Text, "<") {
			plain := parseLines(t.Metadata.Text)
			if len(lines) == 0 || (usableLyrics(plain) && (!usableLyrics(lines) || hasWords(plain))) {
				return plain
			}
		}
	}
	return lines
}

// A library item and a provider item can name the same recording with
// different URIs. Only a shared QQ identifier can bridge those two records.
func (m *musicLibrary) sameRecording(a, b *maTrack) bool {
	if !m.accepts(b) {
		return false
	}
	if a.URI == b.URI {
		return true
	}
	if m.domain != "qqmusic" {
		return false
	}
	mid := qqMID(a)
	return mid != "" && mid == qqMID(b)
}
func (p *maPlayer) resolveLyrics(ctx context.Context, track *maTrack) []Line {
	var detail maTrack
	itemCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	err := p.m.call(itemCtx, "music/item_by_uri", map[string]any{"uri": track.URI, "allow_update_metadata": false}, &detail)
	stop()
	if ctx.Err() != nil || err == errPermission || err == errReconnect {
		return nil
	}
	var partial []Line
	// A mismatching detail must never supply the lyrics or redirect the lookup.
	// The original verified queue item can still identify its own recording.
	if err == nil && p.m.sameRecording(track, &detail) {
		partial = trackLyrics(&detail)
		if usableLyrics(partial) {
			return partial
		}
		if qqMID(track) == "" && qqMID(&detail) != "" {
			track = &detail
		}
	}
	if p.m.domain == "qqmusic" && p.m.accepts(track) {
		sources := p.m.lyrics
		if p.h.admin != nil {
			mode := p.h.preferences().Lyrics
			if mode == "library" {
				return partial
			}
			sources = newLyricSources()
			sources.lrclib = mode == "qqmusic+lrclib"
		}
		if sources == nil {
			return partial
		}
		if lines := sources.lookup(ctx, track); usableLyrics(lines) {
			return lines
		}
	}
	return partial
}
func (p *maPlayer) getLyrics(ctx context.Context, id string, track *maTrack) {
	lines := p.resolveLyrics(ctx, track)
	if len(lines) == 0 {
		return
	}
	p.h.mu.Lock()
	defer p.h.mu.Unlock()
	s := p.room.State
	if ctx.Err() != nil || p.room.player != p || !s.OutputReady || s.Current == nil || s.Current.EntryID != id {
		return
	}
	if usableLyrics(s.Lyrics) || (!usableLyrics(lines) && len(lines) <= len(s.Lyrics)) {
		return
	}
	cur := *s.Current
	cur.HasLyrics = true
	s.Current = &cur
	s.Lyrics = lines
	p.publish(s, p.room.Clock)
}
func (p *maPlayer) status(err error) {
	p.h.mu.Lock()
	defer p.h.mu.Unlock()
	if p.room.player != p {
		return
	}
	s := p.room.State
	msg := "连接中"
	if err != nil {
		msg = err.Error()
		if err == errNoProvider && p.m.domain == "qqmusic" {
			msg = "QQ 音乐待连接"
		}
	}
	if s.OutputReady || s.SourceStatus != msg {
		if err != nil && err != errNoOutput && err != errNoProvider {
			p.h.admin.record("播放连接异常，正在重试")
		}
		s.CanConnect = err == errNoProvider && p.m.domain == "qqmusic"
		s.CanLogout = err == errReconnect
		s.Position = p.room.position(time.Now().UnixMilli())
		s.OutputReady = false
		s.Paused = true
		s.SourceStatus = msg
		p.publish(s, time.Now().UnixMilli())
	}
}
func (p *maPlayer) publish(s State, clock int64) {
	s.Version = p.room.State.Version + 1
	p.room.State = s
	p.room.Clock = clock
	close(p.room.changed)
	p.room.changed = make(chan struct{})
}
func (p *maPlayer) operation(ctx context.Context, a Action, receipt string) (State, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.h.mu.Lock()
	if p.room.player != p || !p.room.State.OutputReady || !p.room.State.Connected || p.queueID == "" {
		p.h.mu.Unlock()
		return State{}, errNoOutput
	}
	for _, seen := range p.room.Requests {
		if seen == receipt {
			out := p.room.snapshot(time.Now().UnixMilli())
			p.h.mu.Unlock()
			return out, nil
		}
	}
	s := p.room.State
	if a.Action == "volume" || a.Action == "vocal" || a.Action == "mv" || a.Action == "lyricOffset" || a.Action == "mvOffset" {
		defer p.h.mu.Unlock()
		next := p.room.Record
		if a.Action == "mvOffset" {
			if s.Current == nil || s.Current.EntryID != a.EntryID || s.MV == "" || a.MVOffset == nil {
				return State{}, errStale
			}
			n := *a.MVOffset
			if n != s.MVBaseOffset && (n < -30000 || n > 30000 || n%100 != 0) {
				return State{}, errors.New("画面偏移无效")
			}
			next.State.MVOffset = n
		} else if a.Action == "lyricOffset" {
			if s.Current == nil || a.EntryID != s.Current.EntryID {
				return State{}, errStale
			}
			if a.LyricOffset == nil || *a.LyricOffset < -3000 || *a.LyricOffset > 3000 || *a.LyricOffset%100 != 0 {
				return State{}, errors.New("歌词偏移无效")
			}
			next.State.LyricOffset = *a.LyricOffset
		} else if a.Action == "mv" {
			next.State.MVStatus = ""
			next.State.MVReady = false
			if s.Current == nil || s.Current.EntryID != a.EntryID || !s.Current.MVAvailable || p.room.videoID == "" || !p.h.preferences().MVEnabled {
				return State{}, errStale
			}
			if s.MV == "" {
				if p.room.selected.mid != "" && !p.canProbeLocked() {
					return State{}, errStale
				}
				next.State.MV = p.room.videoID
				next.State.MVOnline = p.room.selected.mid != ""
				next.State.MVBaseOffset = p.room.videoOffset
				next.State.MVOffset = p.room.displayOffset(a.EntryID)
			} else {
				next.State.MV = ""
				next.State.MVOnline = false
				next.State.MVBaseOffset = 0
				next.State.MVOffset = 0
			}
		} else if a.Action == "volume" {
			if a.Volume == nil || *a.Volume < 0 || *a.Volume > 100 {
				return State{}, errors.New("音量无效")
			}
			next.SavedVolume = a.Volume
			next.State.Volume = *a.Volume
		} else {
			if s.Current == nil || a.EntryID != s.Current.EntryID {
				return State{}, errStale
			}
			if !s.CanReduce {
				return State{}, errors.New("无法消人声")
			}
			next.State.Vocal = !s.Vocal
			if a.Vocal != nil {
				next.State.Vocal = *a.Vocal
			}
		}
		next.Requests = append(append([]string(nil), next.Requests[max(0, len(next.Requests)-127):]...), receipt)
		if err := p.h.commit(p.room, next); err != nil {
			return State{}, errors.New("未能保存控制状态")
		}
		if a.Action == "mvOffset" {
			if p.room.videoOffsets == nil {
				p.room.videoOffsets = make(map[string]int64)
			}
			p.room.videoOffsets[a.EntryID] = next.State.MVOffset
		}
		if a.Action == "mv" {
			p.room.mvRevision++
			if p.room.mvChoices == nil {
				p.room.mvChoices = map[string]bool{}
			}
			p.room.mvChoices[a.EntryID] = next.State.MV != ""
		}
		return p.room.snapshot(time.Now().UnixMilli()), nil
	}
	p.h.mu.Unlock()
	args := map[string]any{"queue_id": p.queueID}
	var cmd, requestedMV string
	var requestedRef videoRef
	movedTo := -1
	switch a.Action {
	case "add", "addMany":
		if len(s.Queue) >= 100 {
			return State{}, errors.New("已点列表已满")
		}
		if a.Action == "addMany" {
			items, err := p.batch(a.IDs, s)
			if err != nil {
				return State{}, err
			}
			args["media"] = items
			args["shuffle"] = false
		} else {
			p.searchMu.Lock()
			key, ok := p.tickets[a.ID]
			p.searchMu.Unlock()
			if !ok || time.Now().After(key.until) {
				return State{}, errors.New("请重新搜索")
			}
			if s.Current != nil && s.Current.ID == a.ID {
				return State{}, errors.New("正在播放")
			}
			for _, item := range s.Queue {
				if item.ID == a.ID {
					return State{}, errors.New("已在队列")
				}
			}
			if a.MV {
				if !p.h.preferences().MVEnabled {
					return State{}, errors.New("MV 已关闭")
				}
				if key.video != "" {
					requestedMV = key.video
				} else if key.ref.vid != "" {
					p.h.mu.Lock()
					allowed := p.canProbeLocked()
					p.h.mu.Unlock()
					if !allowed {
						return State{}, errors.New("请先更新电视端")
					}
					if source, e := p.m.qqSource(ctx); e != nil || source != key.ref.source {
						return State{}, errNoProvider
					}
					requestedRef = key.ref
				} else {
					return State{}, errors.New("暂无片源")
				}
			}
			args["media"] = key.uri
		}
		cmd = "play_media"
		args["option"] = "add"
		if s.Current == nil {
			// A KTV queue must end at the last requested track.
			if err := p.m.call(ctx, "player_queues/autoplay", map[string]any{"queue_id": p.queueID, "autoplay_enabled": false}, nil); err != nil {
				return State{}, err
			}
			args["option"] = "replace"
			args["shuffle"] = false
		}
	case "pause", "resume", "next", "previous", "restart", "seek":
		if s.Current == nil || s.Current.EntryID != a.EntryID {
			return State{}, errStale
		}
		// Check MA's own current entry too. A natural transition may have happened
		// since the last update was shown to the remote.
		q, err := p.loadQueue(ctx)
		if err != nil {
			return State{}, err
		}
		if q.Current == nil || q.Current.Entry != a.EntryID {
			return State{}, errStale
		}
		cmd = map[string]string{"pause": "pause", "resume": "play", "next": "next"}[a.Action]
		switch a.Action {
		case "resume":
			if q.Status == "idle" {
				// The stream no longer exists. Restart the selected entry at
				// its parked position, without replacing the rest of the queue.
				cmd = "play_index"
				args["index"] = a.EntryID
				args["seek_position"] = max(0, s.Position/1000)
			}
		case "next":
			if q.Status == "idle" && q.Index != nil && *q.Index+1 < q.Items {
				cmd = "play_index"
				args["index"] = *q.Index + 1
			}
		case "previous":
			if q.Index == nil || *q.Index < 1 {
				return State{}, errors.New("已经是第一首")
			}
			cmd = "play_index"
			args["index"] = *q.Index - 1
		case "restart":
			cmd = "play_index"
			args["index"] = a.EntryID
			args["seek_position"] = 0
		case "seek":
			if !s.CanSeek || a.Position == nil || *a.Position < 0 || *a.Position > s.Current.Duration {
				return State{}, errors.New("进度无效")
			}
			pos := min(*a.Position/1000, (s.Current.Duration-1)/1000)
			if q.Status == "idle" {
				cmd = "play_index"
				args["index"] = a.EntryID
				args["seek_position"] = pos
			} else {
				cmd = "seek"
				args["position"] = pos
			}
		}
		if cmd == "next" && len(s.Queue) == 0 && ((q.Index != nil && *q.Index+1 >= q.Items) || (q.Index == nil && q.Next == nil)) {
			cmd = "clear"
		}
	case "remove", "top", "move":
		// Resolve both endpoints again under this room's operation lock. Never
		// move a newly started track or a slot from an old remote snapshot.
		if err := p.refresh(ctx, true); err != nil {
			return State{}, err
		}
		p.h.mu.Lock()
		s = p.room.State
		p.h.mu.Unlock()
		if s.Current == nil || len(s.Queue) == 0 {
			return State{}, errStale
		}
		target := a.TargetID
		if a.Action == "top" {
			target = s.Queue[0].EntryID
		}
		if a.Action == "remove" {
			if !slices.ContainsFunc(s.Queue, func(song Song) bool { return song.EntryID == a.EntryID }) {
				return State{}, errStale
			}
			cmd = "delete_item"
			args["item_id_or_index"] = a.EntryID
		} else {
			from, to, err := positions(s.Queue, a.EntryID, target)
			if err != nil {
				return State{}, err
			}
			if len(p.items) != len(s.Queue)+1 || p.items[0].Entry != s.Current.EntryID {
				return State{}, errStale
			}
			if p.locked > min(from, to) {
				return State{}, errLocked
			}
			cmd = "move_item"
			args["queue_item_id"] = a.EntryID
			args["pos_shift"] = to - from
			movedTo = to
		}
	default:
		return State{}, errors.New("该音源不支持此操作")
	}
	if err := p.m.call(ctx, "player_queues/"+cmd, args, nil); err != nil {
		return State{}, err
	}
	p.h.mu.Lock()
	if p.room.player != p {
		p.h.mu.Unlock()
		return State{}, errNoOutput
	}
	if a.Action == "remove" {
		delete(p.room.mvChoices, a.EntryID)
		delete(p.room.videoOffsets, a.EntryID)
		delete(p.room.clips, a.EntryID)
	}
	if (a.Action == "add" || a.Action == "addMany") && s.Current == nil {
		// A replace supersedes any unassigned selection from an earlier one.
		p.room.pendingVideos = nil
	}
	if requestedRef.vid != "" {
		p.rememberVideoLocked(requestedRef)
	}
	if requestedMV != "" {
		if p.room.mvChoices == nil {
			p.room.mvChoices = map[string]bool{}
		}
		p.room.mvChoices["pending:"+requestedMV] = true
	}
	old := p.room.Requests
	p.room.Requests = append(old[max(0, len(old)-127):], receipt)
	p.h.mu.Unlock()
	// MA owns actual playback; never advance the public snapshot speculatively.
	if err := p.refresh(ctx, true); err != nil {
		p.status(err)
		return State{}, err
	}
	p.h.mu.Lock()
	defer p.h.mu.Unlock()
	if movedTo >= 0 && (len(p.room.State.Queue) <= movedTo || p.room.State.Queue[movedTo].EntryID != a.EntryID) {
		return State{}, errStale
	}
	return p.room.snapshot(time.Now().UnixMilli()), nil
}

func (p *maPlayer) trimTickets(now time.Time) {
	for k, v := range p.tickets {
		if now.After(v.until) {
			delete(p.tickets, k)
		}
	}
	// Retain tickets shown by other clients. Only evict the oldest one.
	for len(p.tickets) > 480 {
		var key string
		var oldest time.Time
		for k, v := range p.tickets {
			if key == "" || v.until.Before(oldest) {
				key = k
				oldest = v.until
			}
		}
		delete(p.tickets, key)
	}
}

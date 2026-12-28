package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"slices"
	"strings"
	"time"
)

const (
	demoMode        = "demo"
	disabledMode    = "unavailable"
	pairLifetime    = 5 * time.Minute
	sessionLifetime = 24 * time.Hour
	offlineAfter    = 40 * time.Second
)

type Song struct {
	MVProbe     bool   `json:"mvProbe,omitempty"`
	MVReason    string `json:"mvReason,omitempty"`
	MVAvailable bool   `json:"mvAvailable,omitempty"`
	ID          string `json:"id"`
	EntryID     string `json:"entryId,omitempty"`
	Title       string `json:"title"`
	Artist      string `json:"artist"`
	Duration    int64  `json:"durationMs"`
	Backing     bool   `json:"backing"`
	Playable    bool   `json:"playable"`
	HasLyrics   bool   `json:"hasLyrics"`
}
type Word struct {
	At   int64  `json:"atMs"`
	End  int64  `json:"endMs"`
	Text string `json:"text"`
}
type Line struct {
	Words []Word `json:"words,omitempty"`
	At    int64  `json:"atMs"`
	Text  string `json:"text"`
}
type State struct {
	MVStatus      string `json:"mvStatus,omitempty"`
	MVReady       bool   `json:"mvReady"`
	MVOnline      bool   `json:"mvOnline,omitempty"`
	MVBaseOffset  int64  `json:"mvBaseOffsetMs"`
	LyricOffset   int64  `json:"lyricOffsetMs"`
	MV            string `json:"mv,omitempty"`
	MVOffset      int64  `json:"mvOffsetMs"`
	Volume        int    `json:"volume"`
	HasPrevious   bool   `json:"hasPrevious"`
	CanSeek       bool   `json:"canSeek"`
	CanReduce     bool   `json:"canReduce"`
	RoomName      string `json:"roomName"`
	CanLogout     bool   `json:"canLogout,omitempty"`
	CanConnect    bool   `json:"canConnect,omitempty"`
	ProviderLabel string `json:"providerLabel,omitempty"`
	SourceStatus  string `json:"sourceStatus,omitempty"`
	OutputReady   bool   `json:"outputReady"`
	PlaybackError string `json:"playbackError,omitempty"`
	Version       int64  `json:"version"`
	Mode          string `json:"mode"`
	Connected     bool   `json:"connected"`
	Queue         []Song `json:"queue"`
	Current       *Song  `json:"current"`
	Paused        bool   `json:"paused"`
	Vocal         bool   `json:"vocal"`
	Position      int64  `json:"positionMs"`
	Instance      string `json:"instance"`
	Lyrics        []Line `json:"lyrics"`
}
type Action struct {
	MVOffset    *int64   `json:"mvOffsetMs,omitempty"`
	LyricOffset *int64   `json:"lyricOffsetMs,omitempty"`
	MV          bool     `json:"mv,omitempty"`
	IDs         []string `json:"ids,omitempty"`
	TargetID    string   `json:"targetId,omitempty"`
	Volume      *int     `json:"volume,omitempty"`
	Position    *int64   `json:"positionMs,omitempty"`
	Vocal       *bool    `json:"vocal,omitempty"`
	ID          string   `json:"id"`
	EntryID     string   `json:"entryId"`
	Action      string   `json:"action"`
	Instance    string   `json:"instance"`
	RequestID   string   `json:"requestId"`
}
type Record struct {
	SavedVolume *int   `json:"savedVolume,omitempty"`
	History     []Song `json:"history,omitempty"`
	ID          string
	State       State
	Clock       int64
	Requests    []string
}

func randomID() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func digest(s string) string { d := sha256.Sum256([]byte(s)); return hex.EncodeToString(d[:]) }
func randomCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		panic(err)
	}
	return n.Add(n, big.NewInt(100000)).String()
}

// Demo fixtures contain no audio, catalog identifiers or quoted lyrics.
// The clock exists solely to exercise pairing, state transitions and lyric highlighting.
type Sample struct {
	Song
	initials string
	lines    []string
}

func sample(id, title, artist, initials string, backing, playable bool, seconds int64, lines ...string) Sample {
	return Sample{Song{ID: id, Title: title, Artist: artist, Duration: seconds * 1000, Backing: backing, Playable: playable, HasLyrics: len(lines) > 0}, initials, lines}
}

var fixtures = []Sample{
	sample("aurora", "极光放映室", "林原野", "jgfys jiguangfangyingshi lyy", true, true, 48, "把灯光调暗一点", "让屋顶变成夜空", "一颗星照亮另一颗", "像你正向我走来", "窗外的列车穿过山谷", "我们把时间调慢", "等到天色变浅", "一起推开清晨的窗"),
	sample("ferry", "晚风渡口", "南岸来信", "wfdk wanfengdukou nalx", false, true, 42, "我把信折成了小船", "顺着晚风轻轻放", "岸上的灯一盏盏亮", "河水把夜色拉长", "等你隔岸挥一挥手", "我就知道你在那边"),
	sample("orbit", "月球慢车", "木星旅人", "yqmc yueqiumanche mxlr", true, true, 36, "玻璃上画一颗小行星", "在车窗外安静运行", "银河到了下一站", "月亮还没睡醒", "你把耳朵贴近星云", "听见远方的风铃"),
	sample("blue", "蓝色星期九", "青空乐队", "lsxqj lansexingqijiu qkyd", true, true, 30, "日历里多出一天", "我决定什么都不赶", "把闹钟藏进抽屉", "躺在云朵另一端", "听城市一点点苏醒"),
	sample("rain", "落雨之前", "林原野", "lyzq luoyuzhiqian lyy", false, true, 35, "风翻过两页书", "第一滴雨悬在窗边", "老街还没来得及关灯", "你已撑开那把蓝伞", "我把脚步放慢一点"),
	sample("return", "山海返程", "白昼电台", "shfc shanhaifancheng bzdt", true, true, 40, "公路穿过一层薄雾", "海岸在后视镜里变小", "记忆沿着白线行走", "山谷回响着欢笑", "我们在日落前抵达"),
	sample("tide", "潮汐手记", "南岸来信", "cxsj chaoxishouji nalx", false, true, 29),
	sample("postcard", "风的明信片", "青空乐队", "fdmxp fengdemingxinpian qkyd", false, false, 30),
}

func search(q string) []Song {
	q = strings.ToLower(strings.TrimSpace(q))
	out := []Song{}
	for _, f := range fixtures {
		if strings.Contains(strings.ToLower(f.Title+" "+f.Artist+" "+f.initials), q) {
			out = append(out, f.Song)
		}
	}
	return out
}
func lines(song *Song) []Line {
	out := []Line{}
	if song == nil {
		return out
	}
	for _, f := range fixtures {
		if song.ID == f.ID {
			for i, t := range f.lines {
				out = append(out, Line{At: int64(i) * song.Duration / int64(len(f.lines)), Text: t})
			}
			break
		}
	}
	return out
}
func (r *Record) position(now int64) int64 {
	s := r.State
	if s.Current == nil {
		return 0
	}
	if !s.Paused {
		s.Position += max(0, now-r.Clock)
	}
	if s.Current.Duration <= 0 {
		return s.Position
	}
	return min(s.Position, s.Current.Duration)
}
func (r *Record) snapshot(now int64) State {
	s := r.State
	s.Position = r.position(now)
	if s.Mode == demoMode {
		s.Lyrics = lines(s.Current)
	}
	if s.Mode == libraryMode {
		s.Lyrics = displayLines(s.Lyrics, s.LyricOffset)
	}
	if s.Lyrics == nil {
		s.Lyrics = []Line{}
	}
	if s.Queue == nil {
		s.Queue = []Song{}
	}
	return s
}
func (r *Record) advance(now int64) {
	s := &r.State
	if s.Current != nil {
		r.History = append(slices.Clone(r.History[max(0, len(r.History)-99):]), *s.Current)
	}
	s.Position = 0
	r.Clock = now
	if len(s.Queue) == 0 {
		s.Current = nil
		s.Paused = true
		s.Vocal = false
		s.Instance = ""
		s.CanSeek = false
		s.HasPrevious = false
		return
	}
	v := s.Queue[0]
	s.Queue = s.Queue[1:]
	s.Current = &v
	s.Instance = randomID()
	s.Paused = false
	s.Vocal = !v.Backing
	s.CanSeek = v.Duration > 0
	s.HasPrevious = len(r.History) > 0
}
func (r *Record) apply(a Action, now int64) error {
	s := &r.State
	if s.Mode != demoMode {
		return errors.New("QQ 音乐未接入")
	}
	switch a.Action {
	case "add":
		if len(s.Queue) >= 100 {
			return errors.New("已点列表已满")
		}
		i := slices.IndexFunc(fixtures, func(f Sample) bool { return f.ID == a.ID })
		if i < 0 || !fixtures[i].Playable {
			return errors.New("歌曲不可播放")
		}
		v := fixtures[i].Song
		v.EntryID = randomID()
		s.Queue = append(slices.Clone(s.Queue), v)
		if s.Current == nil {
			r.advance(now)
		}
	case "move":
		from, to, err := positions(s.Queue, a.EntryID, a.TargetID)
		if err != nil {
			return err
		}
		q := slices.Clone(s.Queue)
		song := q[from]
		s.Queue = slices.Insert(slices.Delete(q, from, from+1), to, song)
	case "remove", "top":
		i := slices.IndexFunc(s.Queue, func(v Song) bool { return v.EntryID == a.EntryID })
		if i < 0 {
			return errors.New("已点列表已更新")
		}
		v := s.Queue[i]
		s.Queue = slices.Delete(slices.Clone(s.Queue), i, i+1)
		if a.Action == "top" {
			s.Queue = append([]Song{v}, s.Queue...)
		}
	case "volume":
		if a.Volume == nil || *a.Volume < 0 || *a.Volume > 100 {
			return errors.New("音量无效")
		}
		r.SavedVolume = a.Volume
		s.Volume = *a.Volume
	case "pause", "resume", "vocal", "next", "ended", "previous", "restart", "seek":
		if s.Current == nil || s.Current.EntryID != a.EntryID {
			return errors.New("当前歌曲已切换")
		}
		switch a.Action {
		case "previous":
			if len(r.History) == 0 {
				return errors.New("已经是第一首")
			}
			prev := r.History[len(r.History)-1]
			r.History = r.History[:len(r.History)-1]
			s.Queue = append([]Song{prev, *s.Current}, s.Queue...)
			s.Current = nil
			r.advance(now)
		case "restart", "seek":
			var pos int64
			if a.Action == "seek" {
				if a.Position == nil || *a.Position < 0 || *a.Position > s.Current.Duration || !s.CanSeek {
					return errors.New("进度无效")
				}
				pos = *a.Position
			}
			s.Position = pos
			s.Paused = false
			r.Clock = now
		case "pause":
			s.Position = r.position(now)
			s.Paused = true
		case "resume":
			if !s.Paused {
				return nil
			}
			if !s.Connected {
				return errors.New("电视未连接")
			}
			s.Paused = false
			r.Clock = now
		case "vocal":
			if !s.Current.Backing {
				return errors.New("仅原唱")
			}
			s.Vocal = !s.Vocal
			if a.Vocal != nil {
				s.Vocal = *a.Vocal
			}
		case "next":
			r.advance(now)
		case "ended":
			if s.Instance != a.Instance || s.Paused || r.position(now)+750 < s.Current.Duration {
				return errors.New("播放状态已变化")
			}
			r.advance(now)
		}
	default:
		return errors.New("操作无效")
	}
	return nil
}

// Only a bounded set of opaque operation digests is persisted. Session keys
// and pairing codes are deliberately excluded from this record.
func (r Record) encoded() ([]byte, error) {
	if r.State.Mode == libraryMode {
		// MA owns the live queue. Strip the transient player data, including lyrics.
		r.State = State{Version: r.State.Version, Mode: libraryMode, Paused: true, LyricOffset: r.State.LyricOffset}
		r.Clock = 0
	}
	return json.Marshal(r)
}

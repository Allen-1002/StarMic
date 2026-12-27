package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Only the container header is needed to test safe catalog registration.
var mvHeaderFixture = []byte{
	0, 0, 0, 20, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm',
	0, 0, 0, 0, 'i', 's', 'o', 'm',
}

func writeMVIndex(t *testing.T, dir string, rows ...mvManifestRow) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"videos": rows})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, mvManifestName), data, 0600); err != nil {
		t.Fatal(err)
	}
}

func writeMVHeader(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), mvHeaderFixture, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestMVLoadMatchAndOpen(t *testing.T) {
	dir := t.TempDir()
	for _, dir := range []string{"", dir, filepath.Join(dir, "absent")} {
		empty, err := loadMV(dir)
		if err != nil || empty == nil || empty.count() != 0 {
			t.Fatalf("empty catalog = %v, %v", empty, err)
		}
	}

	const mid = "0123456abcdefg"
	for _, path := range []string{"high.mp4", "low.MP4", "by-title.mp4"} {
		writeMVHeader(t, dir, path)
	}
	writeMVIndex(t, dir,
		mvManifestRow{File: "high.mp4", SongMID: mid, Quality: "1080p", OffsetMs: -1200},
		mvManifestRow{File: "low.MP4", SongMID: mid, Quality: "480p", OffsetMs: 1500},
		mvManifestRow{File: "by-title.mp4", Title: "测试歌曲", Artist: "测试歌手", DurationMs: 253000, Quality: "720p"},
	)
	catalog, err := loadMV(dir)
	if err != nil || catalog.count() != 3 {
		t.Fatalf("catalog = %v, %v", catalog, err)
	}
	track := maTrack{URI: "qqmusic://track/" + mid, Playable: true}
	hi, offset := catalog.match(&track, "auto")
	if !mvMediaID.MatchString(hi) || offset != -1200 {
		t.Fatalf("auto = %q, %d", hi, offset)
	}
	lo, offset := catalog.match(&track, "720p")
	if !mvMediaID.MatchString(lo) || lo == hi || offset != 1500 {
		t.Fatalf("720p = %q, %d", lo, offset)
	}
	if id, _ := catalog.match(&track, "360p"); id != lo {
		t.Fatal("lower preference did not fall back to available quality")
	}
	file, err := catalog.open(hi)
	if err != nil {
		t.Fatal(err)
	}
	got, readErr := io.ReadAll(file)
	file.Close()
	if readErr != nil || string(got) != string(mvHeaderFixture) {
		t.Fatal("open did not start at offset zero")
	}

	for _, id := range []string{"../" + hi, strings.ToUpper(lo), "123456789012345678901234"} {
		f, err := catalog.open(id)
		if f != nil || !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("invalid or unknown ID returned a file: %q", id)
		}
	}
	track.Playable = false
	if id, _ := catalog.match(&track, "480p"); id != "" {
		t.Fatal("unplayable track matched")
	}
	track = maTrack{URI: "library://track/999", ID: "12345678901234", Playable: true, Title: "测试歌曲", Duration: 252.6}
	track.Artists = append(track.Artists, struct {
		Name string `json:"name"`
	}{"测试歌手"})
	id, _ := catalog.match(&track, "auto")
	if id == "" || id == hi || id == lo {
		t.Fatal("full-title, full-artist and duration fallback did not match")
	}
	track.Version = "Live"
	if id, _ := catalog.match(&track, "auto"); id != "" {
		t.Fatal("a live recording matched the original")
	}
	track.Version = ""
	track.Duration = 254.1
	if id, _ := catalog.match(&track, "auto"); id != "" {
		t.Fatal("out-of-range duration matched")
	}
}

func TestMVRejectsUnsafeAndChangedFiles(t *testing.T) {
	dir, other := t.TempDir(), t.TempDir()
	writeMVHeader(t, other, "valid.mp4")
	writeMVHeader(t, dir, "valid.mp4")
	if err := os.WriteFile(filepath.Join(dir, "fake.mp4"), []byte("not a video"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(other, "valid.mp4"), filepath.Join(dir, "link.mp4")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(dir, "outside")); err != nil {
		t.Fatal(err)
	}
	const mid = "0123456abcdefg"
	row := mvManifestRow{SongMID: mid, Quality: "720p"}
	for _, name := range []string{
		"../valid.mp4",
		filepath.Join(other, "valid.mp4"),
		"link.mp4",
		"outside/valid.mp4",
		"fake.mp4",
		"valid.mkv",
	} {
		row.File = name
		writeMVIndex(t, dir, row)
		if result, err := loadMV(dir); err == nil || result != nil {
			t.Fatalf("unsafe manifest entry accepted: %q", name)
		}
	}
	row.File = "valid.mp4"
	writeMVIndex(t, dir, row)
	catalog, err := loadMV(dir)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := catalog.match(&maTrack{URI: "qqmusic://track/" + mid, Playable: true}, "")
	if err := os.Rename(filepath.Join(dir, "valid.mp4"), filepath.Join(dir, "old.mp4")); err != nil {
		t.Fatal(err)
	}
	writeMVHeader(t, dir, "valid.mp4")
	if file, err := catalog.open(id); file != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("replacement file was served")
	}
}

type mvTransport func(*http.Request) (*http.Response, error)

func (f mvTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func mvMockResponse(data string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(data))}
}

func TestMVOfficialMetadataNeverBecomesPlayable(t *testing.T) {
	c := &Catalog{key: "fixture-key"}
	c.client = &http.Client{Transport: mvTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "a.y.qq.com" || req.URL.Path != "/discover/search" || req.Header.Get("Authorization") != "Bearer fixture-key" {
			t.Fatalf("unexpected request: %s", req.URL.Host)
		}
		var data map[string]map[string]any
		if err := json.NewDecoder(req.Body).Decode(&data); err != nil {
			t.Fatal(err)
		}
		if data["params"]["type"] != "3" || data["params"]["page"] != float64(1) {
			t.Fatalf("unexpected request data: %#v", data)
		}
		return mvMockResponse(`{"ret":0,"hasMore":true,"mvs":[{"mvVid":"video1","mvName":"测试 MV","singerName":"歌手甲","mvUrl":"https://example.invalid/never-used"}]}`), nil
	})}
	result, err := searchMVMetadata(context.Background(), c, "  测试  ", 1)
	if err != nil || len(result.Songs) != 1 || !result.HasMore {
		t.Fatalf("unexpected result: %#v, %v", result, err)
	}
	if s := result.Songs[0]; s.Playable || s.MVAvailable || s.Title != "测试 MV" || !strings.HasPrefix(s.ID, "mv-") {
		t.Fatalf("metadata row is incorrect: %#v", s)
	}
	body, _ := json.Marshal(result)
	if strings.Contains(string(body), "never-used") {
		t.Fatal("upstream link survived projection")
	}
}

func TestMVPublicMetadataIsAnonymousAndPaginated(t *testing.T) {
	client := &http.Client{Transport: mvTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "u.y.qq.com" || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
			t.Fatal("public metadata request cannot carry credentials")
		}
		var data struct {
			Req struct {
				Param map[string]any
			}
		}
		if err := json.NewDecoder(req.Body).Decode(&data); err != nil {
			t.Fatal(err)
		}
		if data.Req.Param["search_type"] != float64(4) || data.Req.Param["page_num"] != float64(2) {
			t.Fatalf("unexpected request data: %#v", data)
		}
		return mvMockResponse(`{"code":0,"req":{"code":0,"data":{"meta":{"nextpage":3},"body":{"mv":{"list":[{"v_id":"vid1","mv_name":"测试","singer_name":"匿名","duration":180}]}}}}}`), nil
	})}
	rows, more, err := publicMVMetadata(context.Background(), client, "测试", 1)
	if err != nil || len(rows) != 1 || rows[0].duration != 180000 || !more {
		t.Fatalf("unexpected result: %#v, %v, %v", rows, more, err)
	}
}

func TestMVMergeKeepsOnlyPlayableMatchesAndMetadata(t *testing.T) {
	r := combineMVResults(
		Results{Songs: []Song{
			{ID: "track1", Title: "歌曲甲", Artist: "同一歌手", Playable: true, MVAvailable: true},
			{ID: "track2", Title: "歌曲乙", Artist: "同一歌手", MVAvailable: true},
			{ID: "track3", Title: "歌曲丙", Artist: "同一歌手", Playable: true},
		}},
		Results{HasMore: true, Songs: []Song{
			{ID: "mv-a", Title: "歌曲甲", Artist: "同一歌手"},
			{ID: "mv-d", Title: "歌曲丁", Artist: "同一歌手"},
		}},
	)
	if len(r.Songs) != 2 || r.Songs[0].ID != "track1" || r.Songs[1].ID != "mv-d" || !r.HasMore {
		t.Fatalf("unexpected merged results: %#v", r)
	}
}

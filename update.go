package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type tvVersion struct {
	Package   string `json:"packageName"`
	Code      int    `json:"versionCode"`
	Name      string `json:"versionName"`
	Size      int64  `json:"size"`
	Hash      string `json:"sha256"`
	Signature string `json:"signature"`
}

var validHash = regexp.MustCompile("^[a-f0-9]{64}$")
var validVersion = regexp.MustCompile("^[0-9][A-Za-z0-9.+-]{0,47}$")

func readVersion(path string) (tvVersion, error) {
	var v tvVersion
	f, err := os.Open(path)
	if err != nil {
		return v, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil || len(b) > 4096 || json.Unmarshal(b, &v) != nil || v.Package != "app.starmic.tv" ||
		v.Code < 1 || v.Code > 2147483647 || !validVersion.MatchString(v.Name) || v.Size <= 0 || v.Size > 32<<20 ||
		!validHash.MatchString(v.Hash) || len(v.Signature) < 128 {
		return tvVersion{}, os.ErrInvalid
	}
	return v, nil
}

// New TV-only releases are published by atomically replacing a small manifest.
// The immutable digest-named file is opened once, hashed and served on that fd.
func tvPackage(bundled, dir string) (tvVersion, *os.File, error) {
	var v tvVersion
	var err error
	if bundled == "" {
		return v, nil, os.ErrNotExist
	}
	path := bundled
	if dir != "" {
		v, err = readVersion(filepath.Join(dir, "StarMic-TV.json"))
		if err == nil {
			// A manual server installation can also include a newer TV build.
			baked, e := readVersion(strings.TrimSuffix(bundled, ".apk") + ".json")
			if e != nil || baked.Code <= v.Code {
				path = filepath.Join(dir, v.Hash+".apk")
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return v, nil, err
		}
	}
	if path == bundled {
		v, err = readVersion(strings.TrimSuffix(bundled, ".apk") + ".json")
		if err != nil {
			return v, nil, err
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return v, nil, err
	}
	sum := sha256.New()
	n, err := io.Copy(sum, io.LimitReader(f, v.Size+1))
	if err != nil || n != v.Size || hex.EncodeToString(sum.Sum(nil)) != v.Hash {
		f.Close()
		return v, nil, os.ErrInvalid
	}
	if _, err = f.Seek(0, 0); err != nil {
		f.Close()
		return v, nil, err
	}
	return v, f, nil
}

func (h *hub) tvUpdates(m *http.ServeMux, apk string) {
	dir := os.Getenv("STARMIC_UPDATE_DIR")
	serve := func(w http.ResponseWriter, r *http.Request) {
		if h.lan.prefix.IsValid() && !h.lan.local(r) {
			fail(w, 403, "仅限家庭网络")
			return
		}
		v, f, err := tvPackage(apk, dir)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		if r.URL.Path == "/api/tv/update" {
			reply(w, v)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.android.package-archive")
		w.Header().Set("Content-Disposition", "attachment; filename=StarMic-TV.apk")
		w.Header().Set("ETag", `"`+v.Hash+`"`)
		st, err := f.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, "StarMic-TV.apk", st.ModTime(), f)
	}
	m.HandleFunc("GET /api/tv/update", serve)
	m.HandleFunc("GET /download/StarMic-TV.apk", serve)
}

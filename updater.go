package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const releasesURL = "https://github.com/Allen-1002/StarMic/releases/"
const serverAsset = "StarMic-Server-amd64.tar.gz"
const apkAsset = "StarMic-TV.apk"
const tvAsset = "StarMic-TV.json"

//go:embed deploy/release.pub
var publisherPEM []byte
var releaseVersion = regexp.MustCompile(`^(0|[1-9][0-9]{0,6})\.(0|[1-9][0-9]{0,6})\.(0|[1-9][0-9]{0,6})$`)

func compareVersion(a, b string) int {
	if !releaseVersion.MatchString(a) || !releaseVersion.MatchString(b) {
		return 0
	}
	aa, bb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		x, _ := strconv.Atoi(aa[i])
		y, _ := strconv.Atoi(bb[i])
		if x != y {
			return x - y
		}
	}
	return 0
}

type releaseFile struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}
type releaseInfo struct {
	Version  string                 `json:"version"`
	Notes    string                 `json:"notes"`
	Server   string                 `json:"serverVersion"`
	Binary   string                 `json:"binarySha256"`
	TV       string                 `json:"tvVersion"`
	Code     int                    `json:"tvCode"`
	Minimum  string                 `json:"minServer"`
	Protocol int                    `json:"protocol"`
	Assets   map[string]releaseFile `json:"assets"`
}
type signedRelease struct {
	releaseInfo
	body, sig []byte
}

func verifyRelease(b, sig []byte) (signedRelease, error) {
	var r signedRelease
	block, _ := pem.Decode(publisherPEM)
	invalid := errors.New("发布清单验证失败")
	if block == nil {
		return r, invalid
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	key, ok := pub.(ed25519.PublicKey)
	if err != nil || !ok || len(b) > 32768 || !ed25519.Verify(key, b, sig) || json.Unmarshal(b, &r.releaseInfo) != nil {
		return r, invalid
	}
	if r.Protocol != 1 || !releaseVersion.MatchString(r.Version) || !releaseVersion.MatchString(r.Server) || !releaseVersion.MatchString(r.Minimum) || compareVersion(r.Server, r.Minimum) < 0 || !validVersion.MatchString(r.TV) || r.Code <= 0 || !validHash.MatchString(r.Binary) || len(r.Notes) > 8192 {
		return r, invalid
	}
	for file, limit := range map[string]int64{serverAsset: 96 << 20, apkAsset: 32 << 20, tvAsset: 4096} {
		a := r.Assets[file]
		if !validHash.MatchString(a.SHA256) || a.Size <= 0 || a.Size > limit {
			return r, invalid
		}
	}
	r.body, r.sig = b, sig
	return r, nil
}
func hashBytes(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }
func atomicFile(name string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(name), ".staging-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), name); err != nil {
		return err
	}
	if dir, e := os.Open(filepath.Dir(name)); e == nil {
		defer dir.Close()
		_ = dir.Sync()
	}
	return nil
}
func releaseClient() *http.Client {
	return &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || r.URL.Scheme != "https" || r.URL.User != nil || r.URL.Port() != "" {
			return http.ErrUseLastResponse
		}
		switch r.URL.Hostname() {
		case "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com":
			return nil
		}
		return http.ErrUseLastResponse
	}}
}

type updateStatus struct {
	Enabled     bool   `json:"enabled"`
	Latest      string `json:"latest"`
	Available   bool   `json:"available"`
	Notes       string `json:"notes"`
	Phase       string `json:"phase"`
	Progress    int    `json:"progress"`
	Error       string `json:"error"`
	Checked     string `json:"checkedAt"`
	TVVersion   string `json:"tvVersion"`
	LatestTV    string `json:"latestTV"`
	TVAvailable bool   `json:"tvAvailable"`
}
type updateManager struct {
	mu              sync.Mutex
	h               *hub
	dir, tvDir, apk string
	client          *http.Client
	state           updateStatus
	target          signedRelease
	code            int
	busy            bool
	lastCheck       time.Time
}

func newUpdater(h *hub) *updateManager {
	u := &updateManager{h: h, dir: os.Getenv("STARMIC_RELEASE_DIR"), tvDir: os.Getenv("STARMIC_UPDATE_DIR"), apk: os.Getenv("STARMIC_APK"), client: releaseClient()}
	u.state.Phase = "idle"
	u.state.Enabled = u.dir != "" && u.tvDir != "" && os.Getenv("STARMIC_SUPERVISE") == "1" && os.Getenv("STARMIC_WORKER") == "1"
	if v, f, e := tvPackage(u.apk, u.tvDir); e == nil {
		f.Close()
		u.state.TVVersion = v.Name
		u.code = v.Code
	}
	return u
}
func (u *updateManager) status() updateStatus { u.mu.Lock(); defer u.mu.Unlock(); return u.state }
func (u *updateManager) get(ctx context.Context, url string, maxSize int64, progress bool) ([]byte, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "StarMic-Updater/"+version)
	res, e := u.client.Do(req)
	if e != nil {
		return nil, errors.New("无法连接 GitHub")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.ContentLength > maxSize {
		return nil, errors.New("无法获取发布文件")
	}
	var data bytes.Buffer
	buf := make([]byte, 64<<10)
	for {
		n, err := res.Body.Read(buf)
		if int64(data.Len()+n) > maxSize {
			return nil, errors.New("下载超出清单大小")
		}
		data.Write(buf[:n])
		if progress {
			u.mu.Lock()
			u.state.Progress = int(int64(data.Len()) * 95 / maxSize)
			u.mu.Unlock()
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("下载中断")
		}
	}
	return data.Bytes(), nil
}
func (r signedRelease) url(name string) string {
	return releasesURL + "download/v" + r.Version + "/" + name
}
func (u *updateManager) fetch(ctx context.Context, r signedRelease, name string) ([]byte, error) {
	a := r.Assets[name]
	b, e := u.get(ctx, r.url(name), a.Size, name == serverAsset || name == apkAsset)
	if e != nil {
		return nil, e
	}
	if int64(len(b)) != a.Size || hashBytes(b) != a.SHA256 {
		return nil, errors.New("安装包校验失败")
	}
	return b, nil
}
func (u *updateManager) latest(ctx context.Context) (signedRelease, error) {
	b, e := u.get(ctx, releasesURL+"latest/download/release.json", 32768, false)
	var hint signedRelease
	if e != nil {
		return hint, e
	}
	if json.Unmarshal(b, &hint.releaseInfo) != nil || !releaseVersion.MatchString(hint.Version) {
		return hint, errors.New("发布版本无效")
	}
	sig, e := u.get(ctx, hint.url("release.sig"), ed25519.SignatureSize, false)
	if e != nil {
		return hint, e
	}
	return verifyRelease(b, sig)
}
func validateTV(r signedRelease, b []byte) (tvVersion, error) {
	var v tvVersion
	a := r.Assets[apkAsset]
	if json.Unmarshal(b, &v) != nil || v.Hash != a.SHA256 || v.Code != r.Code || v.Name != r.TV || v.Package != "app.starmic.tv" || v.Size != a.Size || len(v.Signature) < 128 || hashBytes(b) != r.Assets[tvAsset].SHA256 {
		return v, errors.New("电视清单不匹配")
	}
	return v, nil
}
func publishTV(dir string, r signedRelease, meta, apk []byte) error {
	v, e := validateTV(r, meta)
	if e != nil {
		return e
	}
	if hashBytes(apk) != v.Hash || int64(len(apk)) != v.Size {
		return errors.New("电视包校验失败")
	}
	current := filepath.Join(dir, tvAsset)
	if old, err := readVersion(current); err == nil {
		if old.Code > v.Code {
			return nil
		}
		if old.Code == v.Code && old.Hash != v.Hash {
			return errors.New("电视版本号冲突")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if e = atomicFile(filepath.Join(dir, v.Hash+".apk"), apk, 0600); e != nil {
		return e
	}
	return atomicFile(current, meta, 0600)
}
func (u *updateManager) syncTV(ctx context.Context, r signedRelease) error {
	if compareVersion(r.Minimum, version) > 0 {
		return errors.New("请先升级服务端")
	}
	meta, e := u.fetch(ctx, r, tvAsset)
	if e != nil {
		return e
	}
	if _, e = validateTV(r, meta); e != nil {
		return e
	}
	apk, e := u.fetch(ctx, r, apkAsset)
	if e != nil {
		return e
	}
	if e = publishTV(u.tvDir, r, meta, apk); e != nil {
		return e
	}
	u.mu.Lock()
	u.code = r.Code
	u.state.TVVersion = r.TV
	u.state.TVAvailable = false
	u.mu.Unlock()
	u.h.admin.record("电视包已同步 " + r.TV)
	return nil
}

// Only extract the three allowlisted regular files. No archive paths become
// filesystem paths and downloaded scripts or Compose files are never run.
func stagePackage(root string, r signedRelease, data []byte) error {
	if hashBytes(data) != r.Assets[serverAsset].SHA256 || int64(len(data)) != r.Assets[serverAsset].Size {
		return errors.New("服务端摘要不匹配")
	}
	z, e := gzip.NewReader(bytes.NewReader(data))
	if e != nil {
		return e
	}
	defer z.Close()
	tr := tar.NewReader(io.LimitReader(z, 128<<20))
	wanted := map[string]string{"starmic": r.Binary, tvAsset: r.Assets[tvAsset].SHA256, apkAsset: r.Assets[apkAsset].SHA256}
	stage, e := os.MkdirTemp(root, ".incoming-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(stage)
	for {
		f, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		digest, ok := wanted[f.Name]
		if !ok {
			continue
		}
		if f.Typeflag != tar.TypeReg || f.Size < 1 || f.Size > 64<<20 {
			return errors.New("安装包结构错误")
		}
		b, err := io.ReadAll(tr)
		if err != nil || hashBytes(b) != digest {
			return errors.New("发布文件不匹配")
		}
		if f.Name == tvAsset {
			if _, err = validateTV(r, b); err != nil {
				return err
			}
		}
		mode := os.FileMode(0600)
		if f.Name == "starmic" {
			mode = 0700
		}
		if err = atomicFile(filepath.Join(stage, f.Name), b, mode); err != nil {
			return err
		}
		delete(wanted, f.Name)
	}
	if len(wanted) > 0 {
		return errors.New("缺少必要文件")
	}
	for name, b := range map[string][]byte{"release.json": r.body, "release.sig": r.sig} {
		if e = atomicFile(filepath.Join(stage, name), b, 0600); e != nil {
			return e
		}
	}
	target := filepath.Join(root, r.Version)
	if old, err := verifiedSlot(root, r.Version); err == nil && bytes.Equal(old.body, r.body) {
		return nil
	}
	if _, err := os.Stat(target); err == nil {
		return errors.New("已有冲突版本")
	}
	return os.Rename(stage, target)
}
func (u *updateManager) action(action string) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if !u.state.Enabled {
		return errors.New("未启用更新服务")
	}
	if action == "cancel" && u.state.Phase == "waiting" {
		u.state.Phase = "ready"
		u.h.admin.record("已取消等待更新")
		return nil
	}
	if u.busy || u.state.Phase == "waiting" || u.state.Phase == "installing" {
		if action == "check" {
			return nil
		}
		return errors.New("正在处理更新")
	}
	switch action {
	case "check":
		if time.Since(u.lastCheck) < 30*time.Second {
			return nil
		}
		u.lastCheck = time.Now()
		u.state.Phase = "checking"
	case "download":
		if !u.state.Available {
			return errors.New("没有可用更新")
		}
		u.state.Phase = "downloading"
	case "tv":
		if !u.state.TVAvailable {
			return errors.New("没有兼容的电视更新")
		}
		u.state.Phase = "downloading"
	case "install":
		if u.state.Phase != "ready" || !u.state.Available {
			return errors.New("请先下载")
		}
		u.state.Phase = "waiting"
		u.h.admin.record("等待歌房空闲后升级")
		return nil
	default:
		return errors.New("操作无效")
	}
	u.busy = true
	u.state.Progress = 0
	u.state.Error = ""
	go u.perform(action, u.target)
	return nil
}
func (u *updateManager) perform(action string, r signedRelease) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	var err error
	if action == "check" {
		r, err = u.latest(ctx)
		if err == nil {
			u.mu.Lock()
			if v, e := readVersion(filepath.Join(u.tvDir, tvAsset)); e == nil && v.Code > u.code {
				u.code = v.Code
				u.state.TVVersion = v.Name
			}
			u.target = r
			u.state.Latest = r.Server
			u.state.LatestTV = r.TV
			u.state.Notes = r.Notes
			u.state.Checked = time.Now().UTC().Format(time.RFC3339)
			u.state.Available = compareVersion(r.Server, version) > 0
			u.state.TVAvailable = r.Code > u.code && compareVersion(r.Minimum, version) <= 0
			auto := u.state.TVAvailable && u.h.preferences().AutoTV
			if auto {
				u.state.Phase = "downloading"
			}
			u.mu.Unlock()
			if auto {
				err = u.syncTV(ctx, r)
			}
		}
	} else if action == "tv" {
		err = u.syncTV(ctx, r)
	} else {
		var data []byte
		data, err = u.fetch(ctx, r, serverAsset)
		if err == nil {
			err = stagePackage(u.dir, r, data)
		}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.busy = false
	if err != nil {
		u.state.Phase = "failed"
		u.state.Error = "更新失败，请检查网络与发布文件"
		u.h.admin.record(u.state.Error)
		return
	}
	u.state.Progress = 100
	u.state.Phase = "current"
	if u.state.Available {
		u.state.Phase = "idle"
		if slot, e := verifiedSlot(u.dir, r.Version); e == nil && bytes.Equal(r.body, slot.body) {
			u.state.Phase = "ready"
		}
	}
	if action == "download" {
		u.h.admin.record("服务端下载校验完成 " + r.Server)
	}
}
func (h *hub) idleForUpdate(ctx context.Context) bool {
	h.mu.Lock()
	free := h.roomIdleLocked()
	h.mu.Unlock()
	if !free {
		return false
	}
	if h.library != nil {
		var qs []struct {
			Status    string `json:"state"`
			Items     int    `json:"items"`
			Available bool   `json:"available"`
			Active    bool   `json:"active"`
			Ended     bool   `json:"ended"`
		}
		if h.library.call(ctx, "player_queues/all", nil, &qs) != nil || qs == nil {
			return false
		}
		for _, q := range qs {
			if q.Status != "idle" || q.Active && q.Available && q.Items > 0 && !q.Ended {
				return false
			}
		}
	}
	return true
}
func (h *hub) roomIdleLocked() bool {
	if h.writing != 0 || h.upgrading {
		return false
	}
	for _, room := range h.rooms {
		if room.State.Connected && (room.State.Current != nil || len(room.State.Queue) > 0) {
			return false
		}
	}
	return true
}
func (u *updateManager) loop(ctx context.Context, stop context.CancelFunc) {
	if !u.state.Enabled {
		return
	}
	ticks := time.NewTicker(3 * time.Second)
	defer ticks.Stop()
	checks := time.NewTicker(6 * time.Hour)
	defer checks.Stop()
	var idle time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-checks.C:
			_ = u.action("check")
		case <-ticks.C:
			if u.status().Phase != "waiting" || !u.h.idleForUpdate(ctx) {
				idle = time.Time{}
				continue
			}
			if idle.IsZero() {
				idle = time.Now()
				continue
			}
			if time.Since(idle) < 90*time.Second {
				continue
			}
			u.mu.Lock()
			if u.state.Phase != "waiting" {
				u.mu.Unlock()
				continue
			}
			u.h.mu.Lock()
			if !u.h.roomIdleLocked() {
				idle = time.Time{}
				u.h.mu.Unlock()
				u.mu.Unlock()
				continue
			}
			pending := u.target.Version
			if !u.h.preferences().AutoTV {
				pending += ":server"
			}
			if e := atomicFile(filepath.Join(u.dir, "pending"), []byte(pending), 0600); e != nil {
				u.state.Phase = "failed"
				u.state.Error = "无法保存升级任务"
			} else {
				u.state.Phase = "installing"
				u.h.upgrading = true
			}
			done := u.h.upgrading
			u.h.mu.Unlock()
			u.mu.Unlock()
			if done {
				stop()
				return
			}
		}
	}
}

package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// The launcher is the original, read-only container entrypoint. It supervises
// exactly one unprivileged StarMic process. It needs no Docker socket or shell.
func verifiedSlot(root, v string) (signedRelease, error) {
	var r signedRelease
	if !releaseVersion.MatchString(v) {
		return r, os.ErrInvalid
	}
	dir := filepath.Join(root, v)
	b, err := os.ReadFile(filepath.Join(dir, "release.json"))
	if err != nil {
		return r, err
	}
	sig, err := os.ReadFile(filepath.Join(dir, "release.sig"))
	if err != nil {
		return r, err
	}
	r, err = verifyRelease(b, sig)
	if err != nil || r.Version != v {
		return r, os.ErrInvalid
	}
	for name, hash := range map[string]string{"starmic": r.Binary, tvAsset: r.Assets[tvAsset].SHA256, apkAsset: r.Assets[apkAsset].SHA256} {
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<20 {
			return r, os.ErrInvalid
		}
		data, err := os.ReadFile(path)
		if err != nil || hashBytes(data) != hash {
			return r, os.ErrInvalid
		}
		if name == tvAsset {
			if _, err := validateTV(r, data); err != nil {
				return r, err
			}
		}
	}
	return r, nil
}

func copyDB(from, to string) error {
	src, e := os.Open(from)
	if e != nil {
		return e
	}
	defer src.Close()
	tmp, e := os.CreateTemp(filepath.Dir(to), ".backup-")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	if _, e = io.Copy(tmp, src); e == nil {
		e = tmp.Sync()
	}
	if err := tmp.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(tmp.Name(), to)
}
func snapshotDB(root, slot, db string) error {
	if db == "" || db == ":memory:" {
		return errors.New("persistent database required")
	}
	dir := filepath.Join(root, slot, "backup")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := copyDB(db, filepath.Join(dir, "room.sqlite")); err != nil {
		return err
	}
	wal := filepath.Join(dir, "room.sqlite-wal")
	if err := copyDB(db+"-wal", wal); errors.Is(err, os.ErrNotExist) {
		_ = os.Remove(wal)
	} else if err != nil {
		return err
	}
	return nil
}
func restoreDB(root, slot, db string) error {
	path := filepath.Join(root, slot, "backup", "room.sqlite")
	if err := copyDB(path, db); err != nil {
		return err
	}
	for _, ext := range []string{"-wal", "-shm"} {
		if err := os.Remove(db + ext); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := copyDB(path+"-wal", db+"-wal"); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
func pruneReleases(root, current string) {
	all, _ := os.ReadDir(root)
	var versions []string
	for _, d := range all {
		if d.IsDir() && releaseVersion.MatchString(d.Name()) && d.Name() != current {
			versions = append(versions, d.Name())
		}
	}
	sort.Slice(versions, func(i, j int) bool { return compareVersion(versions[i], versions[j]) > 0 })
	for i, v := range versions {
		if i >= 2 && slotRetirable(root, v) {
			_ = os.RemoveAll(filepath.Join(root, v))
		}
	}
}
func startWorker(path string) (*exec.Cmd, chan error, error) {
	cmd := exec.Command(path, "serve")
	cmd.Env = append(os.Environ(), "STARMIC_WORKER=1")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e := cmd.Start(); e != nil {
		return nil, nil, e
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	return cmd, done, nil
}
func stopWorker(cmd *exec.Cmd, done chan error) {
	_ = cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-done:
	case <-time.After(6 * time.Second):
		_ = cmd.Process.Kill()
		<-done
	}
}
func healthVersion(origin, expected string) bool {
	c := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := c.Get(origin + "/api/health")
	if e != nil {
		return false
	}
	defer res.Body.Close()
	var h struct {
		Version string
		APK     bool
	}
	return res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&h) == nil && h.Version == expected && h.APK
}
func activateTV(root string, r signedRelease) error {
	meta, e := os.ReadFile(filepath.Join(root, r.Version, tvAsset))
	if e != nil {
		return e
	}
	apk, e := os.ReadFile(filepath.Join(root, r.Version, apkAsset))
	if e != nil {
		return e
	}
	return publishTV(os.Getenv("STARMIC_UPDATE_DIR"), r, meta, apk)
}
func supervise() int {
	root := os.Getenv("STARMIC_RELEASE_DIR")
	db := os.Getenv("STARMIC_DB")
	origin := strings.TrimRight(os.Getenv("STARMIC_ORIGIN"), "/")
	builtin, err := os.Executable()
	if err != nil || root == "" || origin == "" || os.MkdirAll(root, 0700) != nil || os.MkdirAll(os.Getenv("STARMIC_UPDATE_DIR"), 0700) != nil {
		log.Print("invalid updater configuration")
		return 1
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, os.Interrupt)
	defer signal.Stop(sig)
	read := func(key string) string { b, _ := os.ReadFile(filepath.Join(root, key)); return string(b) }
	write := func(key, value string) error { return atomicFile(filepath.Join(root, key), []byte(value), 0600) }
	// Interrupted installation: restore before serving the previous version.
	if old := read("transaction"); old != "" {
		if !releaseVersion.MatchString(old) {
			return 1
		}
		if old != read("active") {
			if restoreDB(root, old, db) != nil {
				return 1
			}
			_ = write("last-result", "中断的安装已回退")
		}
		if os.Remove(filepath.Join(root, "transaction")) != nil {
			return 1
		}
	}
	current := read("active")
	executable, live := builtin, version
	if current != "" {
		if r, e := verifiedSlot(root, current); e == nil && compareVersion(r.Server, version) > 0 {
			executable = filepath.Join(root, current, "starmic")
			live = r.Server
		}
	}
	var candidate string
	var serverOnly bool
	for {
		path := executable
		var next signedRelease
		if candidate != "" {
			next, err = verifiedSlot(root, candidate)
			if err != nil || compareVersion(next.Server, live) <= 0 || snapshotDB(root, candidate, db) != nil || write("transaction", candidate) != nil {
				_ = write("last-result", "更新校验或数据库备份失败")
				candidate = ""
				continue
			}
			path = filepath.Join(root, candidate, "starmic")
		}
		cmd, done, startErr := startWorker(path)
		if candidate != "" {
			healthy, exited, shutdown := false, startErr != nil, false
			for i := 0; i < 25 && !exited && !shutdown; i++ {
				select {
				case <-sig:
					shutdown = true
				case <-done:
					exited = true
				case <-time.After(500 * time.Millisecond):
					healthy = healthVersion(origin, next.Server)
				}
				if healthy {
					break
				}
			}
			if !healthy || write("active", candidate) != nil {
				if !exited {
					stopWorker(cmd, done)
				}
				if restoreDB(root, candidate, db) != nil {
					return 1
				}
				if os.Remove(filepath.Join(root, "transaction")) != nil {
					return 1
				}
				_ = write("last-result", "新版本启动失败，已回退至 "+live)
				candidate = ""
				if shutdown {
					return 0
				}
				continue
			}
			executable, live = path, next.Server
			if os.Remove(filepath.Join(root, "transaction")) != nil {
				stopWorker(cmd, done)
				return 1
			}
			if !serverOnly && activateTV(root, next) != nil {
				_ = write("last-result", "服务端已更新，电视包待同步")
			} else {
				_ = write("last-result", "已更新至 "+live)
			}
			pruneReleases(root, candidate)
			candidate = ""
		} else if startErr != nil {
			log.Print("unable to start worker")
			return 1
		}
		select {
		case <-sig:
			stopWorker(cmd, done)
			return 0
		case result := <-done:
			if result == nil {
				return 0
			}
			var status *exec.ExitError
			if !errors.As(result, &status) || status.ExitCode() != 42 {
				return 1
			}
			candidate, serverOnly = strings.CutSuffix(read("pending"), ":server")
			_ = os.Remove(filepath.Join(root, "pending"))
		}
	}
}

func slotRetirable(root, slot string) bool {
	_, err := verifiedSlot(root, slot)
	return err == nil
}

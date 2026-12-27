package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type adminCredentials struct {
	mu                             sync.Mutex
	setupCode, bootstrapHash, path string
	salt, verifier                 []byte
}

func (c *adminCredentials) load(db *sql.DB, initial string) error {
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS admin_password(id INTEGER PRIMARY KEY CHECK(id=1),salt BLOB NOT NULL,verifier BLOB NOT NULL)"); err != nil {
		return err
	}
	err := db.QueryRow("SELECT salt,verifier FROM admin_password WHERE id=1").Scan(&c.salt, &c.verifier)
	if err == nil {
		if len(c.salt) != 16 || len(c.verifier) != 32 {
			return errors.New("invalid admin verifier")
		}
		return nil
	}
	if err != sql.ErrNoRows {
		return err
	}
	// The initial deployment secret is only accepted to enroll the first password.
	// The shorter, single-use code is never available through the web API.
	c.bootstrapHash = digest(initial)
	dir := filepath.Dir(os.Getenv("STARMIC_DB"))
	if os.Getenv("STARMIC_DB") == "" || os.Getenv("STARMIC_DB") == ":memory:" {
		dir = filepath.Dir(os.Getenv("STARMIC_ADMIN_PASSWORD_FILE"))
	}
	c.path = filepath.Join(dir, "admin-setup-code")
	b, err := os.ReadFile(c.path)
	if os.IsNotExist(err) {
		n, e := rand.Int(rand.Reader, big.NewInt(100000000))
		if e != nil {
			return e
		}
		b = []byte(fmt.Sprintf("%08d", n.Int64()))
		if err = atomicFile(c.path, b, 0600); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	code := strings.TrimSpace(string(b))
	if len(code) != 8 || strings.Trim(code, "0123456789") != "" {
		return errors.New("invalid admin setup code")
	}
	c.setupCode = digest(code)
	return nil
}
func derivePassword(password string, salt []byte) []byte {
	b, err := pbkdf2.Key(sha256.New, password, salt, 600000, 32)
	if err != nil {
		return nil
	}
	return b
}
func (c *adminCredentials) matches(pw string) bool {
	return len(c.verifier) == 32 && subtle.ConstantTimeCompare(derivePassword(pw, c.salt), c.verifier) == 1
}

func (h *hub) passwordAPI(w http.ResponseWriter, r *http.Request, action string) {
	a := h.admin
	c := &a.credentials
	if action == "bootstrap" {
		c.mu.Lock()
		setup := len(c.verifier) == 0
		c.mu.Unlock()
		reply(w, map[string]bool{"setup": setup})
		return
	}
	now := time.Now()
	h.mu.Lock()
	allowed := !h.upgrading && h.take("admin:"+peer(r), 12, now.UnixMilli()) && h.take("admin-total", 40, now.UnixMilli())
	if allowed {
		h.writing++
	}
	h.mu.Unlock()
	if !allowed {
		fail(w, 429, "请稍后再试")
		return
	}
	defer func() { h.mu.Lock(); h.writing--; h.mu.Unlock() }()
	var input struct {
		Password string `json:"password"`
		Current  string `json:"current"`
		Code     string `json:"code"`
	}
	if !readBody(w, r, &input) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch action {
	case "login":
		if !c.matches(input.Password) {
			fail(w, 401, "密码错误")
			return
		}
	case "setup":
		if len(c.verifier) > 0 {
			fail(w, 409, "管理密码已设置，请登录")
			return
		}
		key := []byte(digest(strings.TrimSpace(input.Code)))
		if subtle.ConstantTimeCompare(key, []byte(c.setupCode))|subtle.ConstantTimeCompare(key, []byte(c.bootstrapHash)) != 1 {
			fail(w, 400, "设置码错误")
			return
		}
	case "password":
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		a.mu.Lock()
		valid := ok && len(token) == 32 && time.Now().Before(a.sessions[digest(token)])
		a.mu.Unlock()
		if !valid {
			fail(w, 401, "请登录")
			return
		}
		if !c.matches(input.Current) {
			fail(w, 400, "当前密码错误")
			return
		}
	default:
		fail(w, 404, "操作不存在")
		return
	}
	if action != "login" {
		n := utf8.RuneCountInString(input.Password)
		if n < 8 || n > 128 || strings.TrimSpace(input.Password) == "" || strings.ContainsAny(input.Password, "\r\n\x00") {
			fail(w, 400, "密码须为 8 至 128 个字符")
			return
		}
		if input.Password == input.Current || digest(input.Password) == c.setupCode || digest(input.Password) == c.bootstrapHash {
			fail(w, 400, "请换一个新密码")
			return
		}
		salt := make([]byte, 16)
		rand.Read(salt)
		hash := derivePassword(input.Password, salt)
		if len(hash) != 32 {
			fail(w, 500, "密码生成失败")
			return
		}
		if _, err := h.db.Exec("INSERT OR REPLACE INTO admin_password(id,salt,verifier) VALUES(1,?,?)", salt, hash); err != nil {
			fail(w, 500, "密码保存失败")
			return
		}
		c.salt, c.verifier = salt, hash
		if action == "setup" {
			c.setupCode, c.bootstrapHash = "", ""
			_ = os.Remove(c.path)
			a.record("已设置管理密码")
		} else {
			a.record("管理密码已更改，旧会话已失效")
		}
	}
	a.mu.Lock()
	if action != "login" {
		clear(a.sessions)
	}
	for k, exp := range a.sessions {
		if !now.Before(exp) {
			delete(a.sessions, k)
		}
	}
	if len(a.sessions) >= 32 {
		a.mu.Unlock()
		fail(w, 429, "后台会话已满")
		return
	}
	token := randomID()
	a.sessions[digest(token)] = time.Now().Add(8 * time.Hour)
	a.mu.Unlock()
	reply(w, map[string]string{"token": token})
}

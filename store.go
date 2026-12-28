package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	_ "modernc.org/sqlite"
	"sync"
	"time"
)

type room struct {
	videoRoom
	tvVersion   string
	mvChoices   map[string]bool
	videoID     string
	videoOffset int64
	player      *maPlayer
	Record
	code      string
	codeUntil int64
	lastTV    int64
	expires   int64
	changed   chan struct{}
}
type access struct {
	room    *room
	tv      bool
	expires int64
}
type bucket struct {
	n     int
	reset int64
}
type hub struct {
	admin      *adminState
	mv         *mvCatalog
	upgrading  bool
	writing    int
	lan        homeNetwork
	enrollment setupFlow
	library    *musicLibrary
	catalog    *Catalog
	mu         sync.Mutex
	db         *sql.DB
	rooms      map[string]*room
	sessions   map[string]access
	limits     map[string]bucket
	origin     string
	demo       bool
}

func openHub(path, origin string, demo bool) (*hub, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// One writer. NORMAL keeps each LAN action from waiting on disk flush;
	// the transient queue may lose the last transactions on NAS power failure.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	h := &hub{db: db, rooms: map[string]*room{}, sessions: map[string]access{}, limits: map[string]bucket{}, origin: origin, demo: demo}
	if err = h.load(); err != nil {
		db.Close()
		return nil, err
	}
	return h, nil
}
func (h *hub) load() error {
	now := time.Now().UnixMilli()
	_, err := h.db.Exec(`PRAGMA journal_mode=WAL; PRAGMA synchronous=NORMAL; PRAGMA busy_timeout=3000; PRAGMA foreign_keys=ON;
 CREATE TABLE IF NOT EXISTS rooms(id TEXT PRIMARY KEY, record BLOB NOT NULL, expires INTEGER NOT NULL);
 CREATE TABLE IF NOT EXISTS sessions(digest TEXT PRIMARY KEY, room TEXT REFERENCES rooms(id) ON DELETE CASCADE, tv INTEGER NOT NULL, expires INTEGER NOT NULL);`)
	if err != nil {
		return err
	}
	if _, err = h.db.Exec("DELETE FROM rooms WHERE expires<=?", now); err != nil {
		return err
	}
	rows, err := h.db.Query("SELECT record,expires FROM rooms")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var b []byte
		r := &room{changed: make(chan struct{})}
		if err = rows.Scan(&b, &r.expires); err != nil {
			return err
		}
		if err = json.Unmarshal(b, &r.Record); err != nil {
			return err
		}
		if !h.demo && r.State.Mode == demoMode {
			continue
		}
		r.State.RoomName = r.listing().Name
		r.State.Volume = 100
		if r.SavedVolume != nil {
			r.State.Volume = *r.SavedVolume
		}
		r.State.Paused = true
		r.State.Connected = false
		r.State.Version++
		h.rooms[r.ID] = r
	}
	if err = rows.Err(); err != nil {
		return err
	}
	rows.Close()
	sessions, err := h.db.Query("SELECT digest,room,tv,expires FROM sessions WHERE expires>?", now)
	if err != nil {
		return err
	}
	defer sessions.Close()
	for sessions.Next() {
		var key, id string
		var a access
		if err = sessions.Scan(&key, &id, &a.tv, &a.expires); err != nil {
			return err
		}
		if a.room = h.rooms[id]; a.room != nil {
			h.sessions[key] = a
		}
	}
	return sessions.Err()
}
func (h *hub) issueCode(r *room, now int64) {
	for {
		code := randomCode()
		if h.findCode(code, now) == nil {
			r.code = code
			break
		}
	}
	r.codeUntil = now + pairLifetime.Milliseconds()
}
func (h *hub) findCode(code string, now int64) *room {
	if len(code) != 6 {
		return nil
	}
	for _, r := range h.rooms {
		if r.code == code && now < r.codeUntil && now < r.expires {
			return r
		}
	}
	return nil
}
func (h *hub) create(demo bool, now int64) (*room, string, error) {
	if len(h.rooms) >= 128 {
		return nil, "", errors.New("room limit")
	}
	mode := h.providerMode()
	if demo {
		mode = demoMode
	}
	r := &room{Record: Record{ID: randomID(), State: State{Volume: h.preferences().Volume, Version: 1, Mode: mode, Connected: true, Paused: true}}, changed: make(chan struct{}), lastTV: now, expires: now + 7*sessionLifetime.Milliseconds()}
	if mode == libraryMode {
		r.State.ProviderLabel = h.library.label
		r.State.SourceStatus = "连接中"
	}
	r.State.RoomName = r.listing().Name
	h.issueCode(r, now)
	token := randomID()
	key := digest(token)
	data, err := r.encoded()
	if err != nil {
		return nil, "", err
	}
	tx, err := h.db.Begin()
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("INSERT INTO rooms VALUES(?,?,?)", r.ID, data, r.expires); err != nil {
		return nil, "", err
	}
	if _, err = tx.Exec("INSERT INTO sessions VALUES(?,?,1,?)", key, r.ID, r.expires); err != nil {
		return nil, "", err
	}
	if err = tx.Commit(); err != nil {
		return nil, "", err
	}
	h.rooms[r.ID] = r
	if !demo {
		h.admin.record("电视已注册 " + r.State.RoomName)
	}
	h.sessions[key] = access{r, true, r.expires}
	return r, token, nil
}
func (h *hub) join(r *room, now int64) (string, error) {
	token := randomID()
	key := digest(token)
	until := min(r.expires, now+sessionLifetime.Milliseconds())
	if _, err := h.db.Exec("INSERT INTO sessions VALUES(?,?,0,?)", key, r.ID, until); err != nil {
		return "", err
	}
	h.sessions[key] = access{r, false, until}
	return token, nil
}

// Mutate a copy, publish it only after SQLite accepted the full transition.
// Queue advancement and idempotency receipts live in the same atomic row.
func (h *hub) commit(r *room, next Record) error {
	next.State.Version = r.State.Version + 1
	b, err := next.encoded()
	if err != nil {
		return err
	}
	if _, err = h.db.Exec("UPDATE rooms SET record=? WHERE id=?", b, r.ID); err != nil {
		return err
	}
	r.Record = next
	close(r.changed)
	r.changed = make(chan struct{})
	return nil
}
func (h *hub) tvSeen(r *room, now int64) {
	r.lastTV = now
	if !r.State.Connected {
		v := r.Record
		v.State.Connected = true
		if err := h.commit(r, v); err != nil {
			log.Print("TV reconnect: ", err)
		}
	}
}
func (h *hub) tick(now int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, r := range h.rooms {
		if now >= r.expires {
			if _, err := h.db.Exec("DELETE FROM rooms WHERE id=?", id); err == nil {
				if r.player != nil {
					r.player.cancel()
					r.player = nil
				}
				delete(h.rooms, id)
				close(r.changed)
			}
			continue
		}
		if !r.State.Connected {
			continue
		}
		v := r.Record
		if now-r.lastTV > offlineAfter.Milliseconds() {
			v.State.Position = v.position(now)
			if r.player != nil {
				r.player.cancel()
				r.player = nil
			}
			v.State.OutputReady = false
			v.State.MVReady = false
			v.State.Connected = false
			v.State.Paused = true
		} else if v.State.Mode == demoMode && v.State.Current != nil && !v.State.Paused && v.position(now) >= v.State.Current.Duration && now-v.Clock+v.State.Position >= v.State.Current.Duration+1500 {
			v.advance(now)
		} else {
			continue
		}
		if err := h.commit(r, v); err != nil {
			log.Print("state: ", err)
		}
	}
	for k, a := range h.sessions {
		if now >= a.expires {
			delete(h.sessions, k)
		}
	}
	for k, b := range h.limits {
		if now >= b.reset {
			delete(h.limits, k)
		}
	}
}
func (h *hub) take(key string, n int, now int64) bool {
	b := h.limits[key]
	if now >= b.reset {
		b = bucket{0, now + 60000}
	}
	b.n++
	h.limits[key] = b
	return b.n <= n
}
func (h *hub) codeInfo(r *room, now int64) map[string]any {
	if r.codeUntil <= now {
		h.issueCode(r, now)
	}
	return map[string]any{"demoEnabled": h.demo, "code": r.code, "expiresIn": (r.codeUntil - now + 999) / 1000, "joinUrl": fmt.Sprintf("%s/#join=%s", h.origin, r.code)}
}

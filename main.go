package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

const version = "0.8.1"

//go:embed web/* stage/* LICENSE THIRD_PARTY_NOTICES.txt
var ui embed.FS

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
func main() {
	if os.Getenv("STARMIC_SUPERVISE") == "1" && len(os.Args) == 1 {
		os.Exit(supervise())
	}
	if runServer() {
		os.Exit(42)
	}
}
func runServer() bool {
	origin := strings.TrimRight(env("STARMIC_ORIGIN", "http://127.0.0.1:9321"), "/")
	if err := validateOrigin(origin); err != nil {
		log.Fatal(err)
	}
	h, err := openHub(env("STARMIC_DB", "starmic.sqlite"), origin, env("STARMIC_DEMO", "1") == "1")
	if err != nil {
		log.Fatal(err)
	}
	defer h.db.Close()
	h.lan, err = parseHomeNetwork(os.Getenv("STARMIC_LAN_CIDR"), origin)
	if err != nil {
		log.Fatal(err)
	}
	h.library, err = libraryConfig()
	if err != nil {
		log.Fatal(err)
	}
	key := os.Getenv("QQMUSIC_API_KEY")
	if file := os.Getenv("STARMIC_SEARCH_KEY_FILE"); file != "" {
		value, e := os.ReadFile(file)
		if e != nil {
			log.Fatal("cannot read search credentials")
		}
		key = string(value)
	}
	h.catalog = newCatalog(strings.TrimSpace(key))
	for id, rm := range h.rooms {
		if rm.State.Mode == demoMode {
			continue
		}
		// A preview session must never acquire library permissions after an upgrade.
		if (rm.State.Mode == libraryMode) != (h.library != nil) {
			delete(h.rooms, id)
			continue
		}
		rm.State.Mode = h.providerMode()
		if h.library != nil {
			rm.State.ProviderLabel = h.library.label
			rm.State.SourceStatus = "连接中"
		}
	}
	for k, a := range h.sessions {
		if h.rooms[a.room.ID] == nil {
			delete(h.sessions, k)
		}
	}
	h.mv, err = loadMV(os.Getenv("STARMIC_MV_DIR"))
	if err != nil {
		log.Print("MV catalog unavailable, using audio only")
		h.mv, _ = loadMV("")
	}
	h.admin, err = newAdmin(h)
	if err != nil {
		log.Fatal(err)
	}
	files, _ := fs.Sub(ui, "web")
	stage, _ := fs.Sub(ui, "stage")
	srv := &http.Server{Addr: env("STARMIC_ADDR", "127.0.0.1:9321"), Handler: h.routes(files, stage, os.Getenv("STARMIC_APK")), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 55 * time.Second, MaxHeaderBytes: 16 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	if h.admin != nil {
		go h.admin.updates.loop(ctx, stop)
	}
	go h.lan.advertise(ctx)
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case t := <-ticker.C:
				h.tick(t.UnixMilli())
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		<-ctx.Done()
		c, end := context.WithTimeout(context.Background(), 3*time.Second)
		defer end()
		_ = srv.Shutdown(c)
	}()
	log.Printf("StarMic %s %s", version, srv.Addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.upgrading
}

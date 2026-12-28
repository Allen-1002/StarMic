package main

// StarMic is a software output for the private Music Assistant server.
// Authentication is against MA's /sendspin endpoint, never a public CDN.
// Only real-time PCM is relayed, over the authenticated TV session. Audio
// never goes through SQLite, a file, a browser control client or a log.
import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type spinMessage struct {
	Type    string `json:"type"`
	Payload struct {
		ClientTX    int64    `json:"client_transmitted"`
		ServerRX    int64    `json:"server_received"`
		ServerTX    int64    `json:"server_transmitted"`
		Roles       []string `json:"roles"`
		ActiveRoles []string `json:"active_roles"`
		Player      *struct {
			Codec    string `json:"codec"`
			Rate     uint32 `json:"sample_rate"`
			Channels int    `json:"channels"`
			Depth    int    `json:"bit_depth"`
		} `json:"player"`
	} `json:"payload"`
}
type audioSocket struct {
	w        http.ResponseWriter
	response *http.ResponseController
}

func (out *audioSocket) send(kind byte, b []byte) error {
	if len(b) > 65536 {
		return errors.New("packet too large")
	}
	_ = out.response.SetWriteDeadline(time.Now().Add(5 * time.Second))
	var header [5]byte
	header[0] = kind
	binary.BigEndian.PutUint32(header[1:], uint32(len(b)))
	if _, err := out.w.Write(header[:]); err != nil {
		return err
	}
	if len(b) > 0 {
		if _, err := out.w.Write(b); err != nil {
			return err
		}
	}
	if err := out.response.Flush(); err != nil {
		return err
	}
	_ = out.response.SetWriteDeadline(time.Time{})
	return nil
}
func (h *hub) playToTV(w http.ResponseWriter, r *http.Request, room *room, expires int64) {
	ctx, cancel := context.WithDeadline(r.Context(), time.UnixMilli(expires))
	defer cancel()
	p := &maPlayer{h: h, room: room, m: h.library, ctx: ctx, cancel: cancel, id: "starmic_" + digest(room.ID)[:20], tickets: make(map[string]ticket)}
	h.mu.Lock()
	if old := room.player; old != nil {
		old.cancel()
	}
	room.player = p
	now := time.Now().UnixMilli()
	v := room.State
	v.Position = room.position(now)
	v.ProviderLabel = p.m.label
	v.MVReady = false
	v.MVStatus = ""
	v.SourceStatus = "连接中"
	v.OutputReady = false
	v.Paused = true
	p.publish(v, now)
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if room.player != p {
			return
		}
		room.player = nil
		v := room.State
		v.Connected = false
		v.MVReady = false
		v.OutputReady = false
		v.Paused = true
		v.SourceStatus = "电视音频未连接"
		v.Position = room.position(time.Now().UnixMilli())
		p.publish(v, time.Now().UnixMilli())
	}()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	response := http.NewResponseController(w)
	_ = response.SetWriteDeadline(time.Now().Add(6 * time.Second))
	if _, err := io.WriteString(w, "SM01"); err != nil {
		return
	}
	if response.Flush() != nil {
		return
	}
	_ = response.SetWriteDeadline(time.Time{})
	out := audioSocket{w, response}
	if err := p.runAudio(&out); err != nil && ctx.Err() == nil {
		p.status(errNoLibrary)
	}
}
func writeWS(ctx context.Context, c *websocket.Conn, v any) error {
	sub, end := context.WithTimeout(ctx, 4*time.Second)
	defer end()
	return wsjson.Write(sub, c, v)
}
func (p *maPlayer) runAudio(out *audioSocket) error {
	target, err := url.Parse(p.m.baseURL + "/sendspin")
	if err != nil {
		return err
	}
	if target.Scheme == "https" {
		target.Scheme = "wss"
	} else {
		target.Scheme = "ws"
	}
	ctx := p.ctx
	handshake, end := context.WithTimeout(ctx, 7*time.Second)
	defer end()
	c, resp, e := websocket.Dial(handshake, target.String(), &websocket.DialOptions{HTTPClient: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}})
	if e != nil {
		if resp != nil {
			resp.Body.Close()
		}
		return e
	}
	defer c.CloseNow()
	c.SetReadLimit(128 << 10)
	if e = writeWS(handshake, c, map[string]string{"type": "auth", "token": p.m.token}); e != nil {
		return e
	}
	var ack struct {
		Type string `json:"type"`
	}
	if wsjson.Read(handshake, c, &ack) != nil || ack.Type != "auth_ok" {
		return errPermission
	}
	send := func(name string, payload any) error {
		return writeWS(ctx, c, map[string]any{"type": name, "payload": payload})
	}
	formats := []map[string]any{}
	for _, rate := range []int{48000, 44100} {
		formats = append(formats, map[string]any{"codec": "pcm", "sample_rate": rate, "channels": 2, "bit_depth": 16})
	}
	if err = send("client/hello", map[string]any{"client_id": p.id, "name": "StarMic " + p.id[len(p.id)-5:], "version": 1, "supported_roles": []string{"player@v1"}, "player@v1_support": map[string]any{"buffer_capacity": 384000, "supported_formats": formats}}); err != nil {
		return err
	}
	var hello spinMessage
	if wsjson.Read(handshake, c, &hello) != nil || hello.Type != "server/hello" || !forPlayer(hello.Payload.ActiveRoles) {
		return errNoOutput
	}
	end()
	if err = send("client/state", map[string]any{"available": true, "player": map[string]any{"supported_commands": []string{}, "output_delay_ms": 105, "required_lead_time_ms": 215, "min_buffer_ms": 135}}); err != nil {
		return err
	}
	zero := time.Now()
	mono := func() int64 { return time.Since(zero).Microseconds() }
	syncTime := func() error { return send("client/time", map[string]int64{"client_transmitted": mono()}) }
	if err = syncTime(); err != nil {
		return err
	}
	type event struct {
		kind     websocket.MessageType
		data     []byte
		received int64
		err      error
	}
	events := make(chan event, 16)
	go func() {
		for {
			k, b, e := c.Read(ctx)
			select {
			case events <- event{k, b, mono(), e}:
			case <-ctx.Done():
				return
			}
			if e != nil {
				return
			}
		}
	}()
	go p.watch()
	syncTick := time.NewTimer(300 * time.Millisecond)
	defer syncTick.Stop()
	heartbeat := time.NewTicker(5 * time.Second)
	defer heartbeat.Stop()
	// Keep the audio queue bounded and discard it on every discontinuity.
	type chunk struct {
		target int64
		data   []byte
	}
	var pending []chunk
	var queued, rate, samples int
	var mixer *roomMixer
	var offset int64
	var synced bool
	lastClock := time.Now()
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		var play <-chan time.Time
		if len(pending) > 0 {
			d := max(0, pending[0].target-mono())
			timer.Reset(time.Duration(d) * time.Microsecond)
			play = timer.C
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-play:
			item := pending[0]
			pending[0] = chunk{}
			pending = pending[1:]
			queued -= len(item.data)
			p.h.mu.Lock()
			st := p.room.State
			active := p.room.player == p
			p.h.mu.Unlock()
			if !active {
				return context.Canceled
			}
			if mixer == nil {
				return errNoOutput
			}
			mixer.process(item.data, st.Volume, st.CanReduce && !st.Vocal)
			if err := out.send(2, item.data); err != nil {
				return err
			}
		case <-syncTick.C:
			if e := syncTime(); e != nil {
				return e
			}
			if samples < 4 {
				syncTick.Reset(500 * time.Millisecond)
			} else {
				syncTick.Reset(5 * time.Second)
			}
		case <-heartbeat.C:
			if time.Since(lastClock) > 20*time.Second {
				return errNoLibrary
			}
			if err := out.send(0, nil); err != nil {
				return err
			}
		case ev := <-events:
			if ev.err != nil {
				return ev.err
			}
			if ev.kind == websocket.MessageBinary {
				b := ev.data
				// MA 2.11's authenticated legacy player@v1 transports a 9-byte header.
				if len(b) == 0 || b[0] != 4 {
					continue
				}
				if rate == 0 || len(b) <= 9 || len(b) > 65536+9 || (len(b)-9)%4 != 0 {
					return errors.New("unexpected PCM frame")
				}
				target := int64(binary.BigEndian.Uint64(b[1:9])) - offset - 115000 - int64(windowSize*1000000/rate)
				if !synced || target > ev.received+3500000 || target < ev.received-1000000 {
					target = ev.received
				}
				if len(pending) > 255 || queued+len(b)-9 > 640000 {
					return errors.New("output fell behind")
				}
				pending = append(pending, chunk{target, b[9:]})
				queued += len(b) - 9
				continue
			}
			var msg spinMessage
			if json.Unmarshal(ev.data, &msg) != nil {
				return errNoOutput
			}
			switch msg.Type {
			case "server/time":
				x := msg.Payload
				if x.ServerTX >= x.ServerRX && x.ClientTX >= 0 && ev.received >= x.ClientTX && ev.received-x.ClientTX < 350000 {
					diff := ((x.ServerRX - x.ClientTX) + (x.ServerTX - ev.received)) / 2
					if !synced {
						offset = diff
					} else {
						offset = (offset*3 + diff) / 4
					}
					samples++
					synced = true
					lastClock = time.Now()
				}
			case "stream/start":
				cfg := msg.Payload.Player
				if cfg == nil {
					continue
				}
				if cfg.Codec != "pcm" || cfg.Channels != 2 || cfg.Depth != 16 || (cfg.Rate != 44100 && cfg.Rate != 48000) {
					return errNoOutput
				}
				pending = nil
				queued = 0
				rate = int(cfg.Rate)
				mixer = newMixer(rate)
				config := []byte{0, 0, 0, 0, 2, 16}
				binary.BigEndian.PutUint32(config, cfg.Rate)
				if err := out.send(1, config); err != nil {
					return err
				}
			case "stream/clear", "stream/end":
				if !forPlayer(msg.Payload.Roles) {
					continue
				}
				pending = nil
				queued = 0
				var kind byte = 3
				if rate > 0 {
					mixer = newMixer(rate)
				}
				if msg.Type == "stream/end" {
					kind = 4
					rate = 0
				}
				if err := out.send(kind, nil); err != nil {
					return err
				}
			case "server/goodbye", "server/error":
				return fmt.Errorf("server closed output")
			}
		}
	}
}
func forPlayer(roles []string) bool {
	if len(roles) == 0 {
		return true
	}
	for _, role := range roles {
		if role == "player" || role == "player@v1" {
			return true
		}
	}
	return false
}

package main

// Display the consent screen supplied by the operator's Music Assistant
// instance. The phone remote can never read it. The gateway never accepts
// third-party passwords, cookies, access tokens or callback URLs.
import (
	"bytes"
	"context"
	"encoding/base64"
	"image/png"
	"strings"
	"sync"
	"time"
)

type setupFlow struct {
	mu        sync.Mutex
	owner, id string
	expires   time.Time
	timer     *time.Timer
}
type setupStep struct {
	ID    string `json:"flow_id"`
	Type  string `json:"type"`
	Step  string `json:"step_id"`
	Image string `json:"image"`
}
type connectResult struct {
	Status  string `json:"status"`
	Image   string `json:"image,omitempty"`
	Message string `json:"message,omitempty"`
	Expires int    `json:"expiresIn,omitempty"`
}

func connectionError(msg string) connectResult { return connectResult{Status: "error", Message: msg} }
func (s *setupFlow) clear() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.owner = ""
	s.id = ""
	s.expires = time.Time{}
}
func (s *setupFlow) abort(m *musicLibrary) {
	if s.id == "" {
		return
	}
	ctx, stop := context.WithTimeout(context.Background(), 4*time.Second)
	defer stop()
	_ = m.call(ctx, "config/flows/abort", map[string]any{"flow_id": s.id}, nil)
	s.clear()
}
func (m *musicLibrary) sourceActive(ctx context.Context) (bool, error) {
	var providers []struct {
		Domain    string `json:"domain"`
		Available bool   `json:"available"`
	}
	if err := m.call(ctx, "providers", nil, &providers); err != nil {
		return false, err
	}
	for _, v := range providers {
		if v.Domain == m.domain && v.Available {
			return true, nil
		}
	}
	return false, nil
}
func scanPNG(uri string) string {
	head, data, ok := strings.Cut(uri, ",")
	if !ok || len(data) > 280000 || !strings.HasPrefix(strings.ToLower(head), "data:image/") || !strings.HasSuffix(strings.ToLower(head), ";base64") {
		return ""
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return ""
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width < 32 || cfg.Height < 32 || cfg.Width > 1600 || cfg.Height > 1600 {
		return ""
	}
	return data
}
func (s *setupFlow) process(ctx context.Context, m *musicLibrary, owner, action string) connectResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.expires.IsZero() && !time.Now().Before(s.expires) {
		s.abort(m)
	}
	if s.owner != "" && s.owner != owner {
		return connectionError("其他设备正在连接")
	}
	if action == "cancel" {
		s.abort(m)
		return connectResult{Status: "cancelled"}
	}
	var step setupStep
	var err error
	switch action {
	case "start":
		ok, check := m.sourceActive(ctx)
		if check != nil {
			return connectionError("资料库未连接")
		}
		if ok {
			s.abort(m)
			return connectResult{Status: "connected"}
		}
		if s.id != "" {
			s.abort(m)
		}
		err = m.call(ctx, "config/providers/setup", map[string]any{"provider_domain": m.domain}, &step)
		if err == nil && step.ID != "" {
			s.id = step.ID
			s.owner = owner
			s.expires = time.Now().Add(120 * time.Second)
			id := step.ID
			s.timer = time.AfterFunc(120*time.Second, func() {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.id == id {
					s.abort(m)
				}
			})
		}
	case "poll":
		if s.id == "" {
			return connectResult{Status: "expired"}
		}
		err = m.call(ctx, "config/flows/get", map[string]any{"flow_id": s.id}, &step)
	default:
		return connectionError("操作无效")
	}
	if err != nil || step.Type == "finish" {
		active, verify := m.sourceActive(ctx)
		if verify == nil && active {
			s.clear()
			return connectResult{Status: "connected"}
		}
		if step.Type == "finish" {
			s.clear()
			return connectResult{Status: "connected", Message: "正在同步"}
		}
		s.abort(m)
		return connectionError("连接失败，请重试")
	}
	switch step.Type {
	case "progress":
		if s.id == "" || step.ID != s.id {
			s.abort(m)
			return connectionError("会话无效")
		}
		data := ""
		if step.Image != "" {
			if step.Step != "scan_qr" {
				s.abort(m)
				return connectionError("不支持的授权方式")
			}
			data = scanPNG(step.Image)
			if data == "" {
				s.abort(m)
				return connectionError("二维码格式无效")
			}
		}
		return connectResult{Status: "waiting", Image: data, Expires: max(1, int(time.Until(s.expires).Seconds()))}
	case "abort", "error":
		s.clear()
		return connectResult{Status: "expired", Message: "授权已结束"}
	default:
		s.abort(m)
		return connectionError("请在资料库确认")
	}
}

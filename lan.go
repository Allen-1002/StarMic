package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type homeNetwork struct {
	prefix  netip.Prefix
	host    string
	address netip.Addr
	port    int
}

func parseHomeNetwork(cidr, origin string) (homeNetwork, error) {
	if cidr == "" {
		return homeNetwork{}, nil
	}
	prefix, err := netip.ParsePrefix(cidr)
	u, parseErr := url.Parse(origin)
	if err != nil || parseErr != nil || !prefix.Addr().Is4() || !prefix.Addr().IsPrivate() || prefix.Bits() < 16 || prefix.Bits() > 30 || prefix.Masked() != prefix || u.Scheme != "http" {
		return homeNetwork{}, errors.New("STARMIC_LAN_CIDR requires a private IPv4 network and direct HTTP origin")
	}
	addr, err := netip.ParseAddr(u.Hostname())
	port, e := strconv.Atoi(u.Port())
	if err != nil || !prefix.Contains(addr) || e != nil || port <= 0 || port > 65535 {
		return homeNetwork{}, errors.New("STARMIC_ORIGIN must be an address and port on the trusted subnet")
	}
	return homeNetwork{prefix, u.Host, addr, port}, nil
}

func (n homeNetwork) local(r *http.Request) bool {
	if !n.prefix.IsValid() || r.Host != n.host {
		return false
	}
	for _, k := range []string{"Forwarded", "X-Forwarded-For", "X-Real-IP", "X-Forwarded-Host"} {
		if r.Header.Get(k) != "" {
			return false
		}
	}
	ip, e := netip.ParseAddr(peer(r))
	return e == nil && n.prefix.Contains(ip.Unmap())
}

func (n homeNetwork) target() *net.UDPAddr {
	ip := n.prefix.Addr().As4()
	mask := net.CIDRMask(n.prefix.Bits(), 32)
	for i := range ip {
		ip[i] |= ^mask[i]
	}
	return &net.UDPAddr{IP: ip[:], Port: 39321}
}

// One-way announcement. No inbound UDP socket or access-bearing data.
func (n homeNetwork) advertise(ctx context.Context) {
	if !n.prefix.IsValid() {
		return
	}
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	target := n.target()
	msg := []byte(fmt.Sprintf("STARMIC/1 %d", n.port))
	warned := false
	for {
		c, err := net.DialUDP("udp4", &net.UDPAddr{IP: n.address.AsSlice()}, target)
		if err == nil {
			_ = c.SetWriteDeadline(time.Now().Add(time.Second))
			_, err = c.Write(msg)
			_ = c.Close()
		}
		if err != nil && !warned {
			log.Print("LAN announcement unavailable: ", err)
			warned = true
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

type roomListing struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (r *room) listing() roomListing {
	id := digest("lan-room:" + r.ID)
	return roomListing{id[:24], "电视 · " + strings.ToUpper(id[:4])}
}
func (r *room) online(now int64) bool {
	return r.State.Connected && r.expires > now && now-r.lastTV <= offlineAfter.Milliseconds() && r.State.Mode != demoMode && (r.State.Mode != libraryMode || r.player != nil)
}

func (h *hub) discover(w http.ResponseWriter, r *http.Request) {
	available := h.lan.local(r)
	rooms := []roomListing{}
	if available {
		h.mu.Lock()
		now := time.Now().UnixMilli()
		for _, rm := range h.rooms {
			if rm.online(now) {
				rooms = append(rooms, rm.listing())
			}
		}
		h.mu.Unlock()
		sort.Slice(rooms, func(i, j int) bool { return rooms[i].Name < rooms[j].Name })
	}
	reply(w, map[string]any{"lanJoin": available, "rooms": rooms})
}

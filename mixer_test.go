package main

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"testing"
)

func TestDryAndSilence(t *testing.T) {
	src := make([]byte, 44000)
	for i := range src {
		src[i] = byte(rand.Uint32())
	}
	d := newMixer(48000)
	for start := 0; start < len(src); {
		length := min(4*(1+rand.IntN(1000)), len(src)-start)
		block := append([]byte(nil), src[start:start+length]...)
		d.process(block, 100, false)
		for i, x := range block {
			expected := byte(0)
			if idx := start + i - 4*windowSize; idx >= 0 {
				expected = src[idx]
			}
			if x != expected {
				t.Fatalf("dry path changed byte %d", start+i)
			}
		}
		start += length
	}
	d.process(src, 0, true)
	for _, b := range src[4*256:] {
		if b != 0 {
			t.Fatal("mute not silent")
		}
	}
}
func TestReductionAndBypass(t *testing.T) {
	for _, rate := range []int{44100, 48000} {
		d := newMixer(rate)
		data := make([]byte, rate*4)
		for i := 0; i < rate; i++ {
			mid := 10000 * math.Sin(2*math.Pi*1100*float64(i)/float64(rate))
			side := 1200 * math.Sin(2*math.Pi*85*float64(i)/float64(rate))
			binary.LittleEndian.PutUint16(data[i*4:], pcm16(mid+side))
			binary.LittleEndian.PutUint16(data[i*4+2:], pcm16(mid-side))
		}
		d.process(data, 100, true)
		var m, s float64
		for i := rate / 2; i < rate; i++ {
			l := float64(int16(binary.LittleEndian.Uint16(data[4*i:])))
			r := float64(int16(binary.LittleEndian.Uint16(data[4*i+2:])))
			m += (l + r) * (l + r)
			s += (l - r) * (l - r)
		}
		if math.Sqrt(m/float64(rate)) > 1200 || math.Abs(math.Sqrt(s/float64(rate))-1200) > 2 {
			t.Errorf("%d stereo separation: %f %f", rate, m, s)
		}
	}
}
func TestDemoTimelineAndVolume(t *testing.T) {
	r := Record{State: State{Mode: demoMode, Connected: true}}
	for _, id := range []string{"rain", "orbit"} {
		if err := r.apply(Action{Action: "add", ID: id}, 0); err != nil {
			t.Fatal(err)
		}
	}
	old := r.State.Current.EntryID
	if r.apply(Action{Action: "previous", EntryID: old}, 0) == nil {
		t.Fatal("previous on first")
	}
	if err := r.apply(Action{Action: "next", EntryID: old}, 100); err != nil {
		t.Fatal(err)
	}
	v := 0
	if err := r.apply(Action{Action: "volume", Volume: &v}, 100); err != nil || r.State.Volume != 0 {
		t.Fatal("mute")
	}
	if err := r.apply(Action{Action: "previous", EntryID: r.State.Current.EntryID}, 7000); err != nil || r.State.Current.EntryID != old || r.State.HasPrevious {
		t.Fatal("previous")
	}
	pos := int64(9000)
	if err := r.apply(Action{Action: "seek", EntryID: old, Position: &pos}, 8000); err != nil || r.position(9500) != 10500 {
		t.Fatal("seek")
	}
	if err := r.apply(Action{Action: "restart", EntryID: old}, 9600); err != nil || r.position(9600) != 0 {
		t.Fatal("restart")
	}
}
func TestRoomVolumeSurvivesReload(t *testing.T) {
	f := setup(t)
	tv, phone := f.pairTV(t, true)
	n := 0
	f.check(t, "/api/control", phone.Token, Action{Action: "volume", Volume: &n, RequestID: "muted"}, 200, nil)
	f.check(t, "/api/control", phone.Token, Action{Action: "volume", RequestID: "absent"}, 409, nil)
	n = 101
	f.check(t, "/api/control", phone.Token, Action{Action: "volume", Volume: &n, RequestID: "high"}, 409, nil)
	if e := f.load(); e != nil {
		t.Fatal(e)
	}
	if f.sessions[digest(tv.Token)].room.State.Volume != 0 {
		t.Fatal("zero lost on restart")
	}
}
func BenchmarkReduce25ms(b *testing.B) {
	m := newMixer(48000)
	block := make([]byte, 4800)
	for b.Loop() {
		m.process(block, 100, true)
	}
}

func TestLibraryMixerGuards(t *testing.T) {
	f := setup(t)
	tv, remote := f.pairTV(t, false)
	r := f.sessions[digest(tv.Token)].room
	r.State.Mode = libraryMode
	r.State.OutputReady = true
	r.State.Current = &Song{EntryID: "live1", Duration: 36000}
	r.State.CanReduce = true
	r.State.Vocal = true
	r.player = &maPlayer{room: r, h: f.hub, queueID: "q"}
	send := func(a Action, code int) State {
		var s State
		f.check(t, "/api/control", remote.Token, a, code, &s)
		return s
	}
	for i, level := range []int{-1, 101} {
		send(Action{Action: "volume", RequestID: string(rune('a' + i)), Volume: &level}, 409)
	}
	send(Action{Action: "volume", RequestID: "no-volume"}, 409)
	send(Action{Action: "vocal", EntryID: "other", RequestID: "old"}, 409)
	send(Action{Action: "previous", EntryID: "other", RequestID: "old-previous"}, 409)
	send(Action{Action: "seek", EntryID: "other", RequestID: "old-seek"}, 409)
	d := false
	v := send(Action{Action: "vocal", Vocal: &d, EntryID: "live1", RequestID: "reduce"}, 200)
	if v.Vocal || v.Volume != 100 {
		t.Fatal("bad vocal change")
	}
	d = true
	replay := send(Action{Action: "vocal", Vocal: &d, EntryID: "live1", RequestID: "reduce"}, 200)
	if replay.Vocal || replay.Version != v.Version {
		t.Fatal("duplicate action reapplied")
	}
	level := 0
	s := send(Action{Action: "volume", Volume: &level, RequestID: "silence"}, 200)
	if s.Volume != 0 || s.Vocal {
		t.Fatal("mute must not change mix")
	}
}

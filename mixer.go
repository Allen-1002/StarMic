package main

import (
	"encoding/binary"
	"math"
	"math/cmplx"
)

// Process the already-authorized room's live stereo output, not a catalog
// URL. No storage or second source. The dry and reduced paths share one delay.
const windowSize = 1024
const hop = windowSize / 2

type roomMixer struct {
	window, band      [windowSize]float64
	roots             [hop]complex128
	history, spectrum [windowSize]complex128
	attenuation       [hop]float64
	overlap, removed  [hop]float64
	pos               int
	gain, mix         float64
	rate              int
	initialized       bool
}

func newMixer(rate int) *roomMixer {
	m := &roomMixer{rate: rate}
	for i := 0; i < windowSize; i++ {
		m.window[i] = math.Sin(math.Pi * (float64(i) + 0.5) / windowSize)
		if i < hop {
			m.roots[i] = cmplx.Rect(1, -2*math.Pi*float64(i)/windowSize)
			hz := float64(i*rate) / windowSize
			// Preserve most of the bass, kick and high-frequency ambience.
			m.band[i] = min(1, max(0, (hz-105)/135), max(0, (9700-hz)/3000))
		}
	}
	return m
}
func (m *roomMixer) fft(inv bool) {
	a := m.spectrum[:]
	for i, j := 1, 0; i < windowSize; i++ {
		bit := hop
		for j&bit != 0 {
			j ^= bit
			bit >>= 1
		}
		j ^= bit
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	for n := 2; n <= windowSize; n *= 2 {
		for offset := 0; offset < windowSize; offset += n {
			for j := 0; j < n/2; j++ {
				w := m.roots[j*(windowSize/n)]
				if inv {
					w = cmplx.Conj(w)
				}
				u, v := a[offset+j], w*a[offset+j+n/2]
				a[offset+j], a[offset+j+n/2] = u+v, u-v
			}
		}
	}
}
func power(v complex128) float64 { return real(v)*real(v) + imag(v)*imag(v) }
func (m *roomMixer) analyze() {
	// Pack mid and side into the real and imaginary channels of one FFT.
	for i := range m.history {
		x := m.history[(m.pos+i)%windowSize]
		m.spectrum[i] = complex(real(x)+imag(x), real(x)-imag(x)) * complex(m.window[i]*0.5, 0)
	}
	m.fft(false)
	m.spectrum[0], m.spectrum[hop] = 0, 0
	for k := 1; k < hop; k++ {
		a, b := m.spectrum[k], cmplx.Conj(m.spectrum[windowSize-k])
		mid, side := (a+b)*0.5, (a-b)*0.5
		midPower, sidePower := power(mid), power(side)
		center := max(0, (midPower-sidePower)/(midPower+3*sidePower+1e-10))
		target := 0.91 * m.band[k] * center
		alpha := 0.58
		if target < m.attenuation[k] {
			alpha = 0.34
		}
		m.attenuation[k] += alpha * (target - m.attenuation[k])
		subtract := mid * complex(m.attenuation[k], 0)
		m.spectrum[k], m.spectrum[windowSize-k] = subtract, cmplx.Conj(subtract)
	}
	m.fft(true)
	for i := range m.removed {
		m.removed[i] = m.overlap[i] + real(m.spectrum[i])*m.window[i]/windowSize
		m.overlap[i] = real(m.spectrum[i+hop]) * m.window[i+hop] / windowSize
	}
}
func pcm16(x float64) uint16 { return uint16(int16(math.Round(min(32767, max(-32768, x))))) }
func (m *roomMixer) process(b []byte, volume int, reduce bool) {
	gain := float64(max(0, min(100, volume))) / 100
	mix := 0.0
	if reduce {
		mix = 1
	}
	if !m.initialized {
		m.gain = gain
		m.mix = mix
		m.initialized = true
	}
	for i := 0; i+4 <= len(b); i += 4 {
		left, right := float64(int16(binary.LittleEndian.Uint16(b[i:]))), float64(int16(binary.LittleEndian.Uint16(b[i+2:])))
		old := m.history[m.pos]
		m.history[m.pos] = complex(left, right)
		m.gain += min(1.0/256, max(-1.0/256, gain-m.gain))
		m.mix += min(1.0/1024, max(-1.0/1024, mix-m.mix))
		common := m.removed[m.pos%hop] * m.mix
		binary.LittleEndian.PutUint16(b[i:], pcm16((real(old)-common)*m.gain))
		binary.LittleEndian.PutUint16(b[i+2:], pcm16((imag(old)-common)*m.gain))
		m.pos = (m.pos + 1) % windowSize
		if m.pos%hop == 0 {
			if m.mix > 0 || reduce {
				m.analyze()
			} else {
				clear(m.overlap[:])
				clear(m.removed[:])
				clear(m.attenuation[:])
			}
		}
	}
}

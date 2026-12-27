package main

import (
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Convert absolute timestamps from linked library metadata and QQ timed text.
var enhancedStamp = regexp.MustCompile(`<([0-9]{1,3}):([0-5][0-9])(?:[.:]([0-9]{1,3}))?>`)
var qrcHeader = regexp.MustCompile(`^\[(\d{1,8}),(\d{1,6})\]`)
var qrcStamp = regexp.MustCompile(`\((\d{1,8}),(\d{1,6})(?:,\d+)?\)`)

func number(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }
func hasWords(lines []Line) bool {
	for _, line := range lines {
		if len(line.Words) > 0 {
			return true
		}
	}
	return false
}
func enhancedLine(at int64, text string, shift int64) Line {
	matches := enhancedStamp.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return Line{At: at, Text: text}
	}
	line := Line{At: at, Text: enhancedStamp.ReplaceAllString(text, "")}
	cursor, start := 0, at
	for _, m := range matches {
		frac := ""
		if m[6] >= 0 {
			frac = text[m[6]:m[7]]
		}
		end := max(0, (60*number(text[m[2]:m[3]])+number(text[m[4]:m[5]]))*1000+number((frac + "000")[:3])-shift)
		if cursor < m[0] {
			line.Words = append(line.Words, Word{start, end, text[cursor:m[0]]})
		}
		start, cursor = end, m[1]
	}
	if cursor < len(text) {
		line.Words = append(line.Words, Word{start, 0, text[cursor:]})
	}
	return line
}
func qrcLines(raw string) []Line {
	if len(raw) > 256*1024 || !strings.Contains(raw, "(") {
		return nil
	}
	// QQ timed text may be wrapped in an XML LyricContent attribute. Only
	// take the primary lyric track, not translations or romanization.
	if _, body, ok := strings.Cut(raw, `LyricContent="`); ok {
		text, _, closed := strings.Cut(body, `"`)
		if !closed {
			return nil
		}
		raw = html.UnescapeString(text)
	}
	raw = strings.ReplaceAll(raw, "\r", "\n")
	var lines []Line
	var shift int64
	if s := offsetTag.FindStringSubmatch(raw); len(s) == 2 {
		shift = number(s[1])
	}
	for _, part := range strings.Split(raw, "\n") {
		part = strings.TrimSpace(part)
		h := qrcHeader.FindStringSubmatch(part)
		if h == nil || len(part) > 8192 {
			continue
		}
		line := Line{At: max(0, number(h[1])-shift)}
		cursor := len(h[0])
		pending := ""
		for _, pair := range qrcStamp.FindAllStringSubmatchIndex(part, 161) {
			if pair[0] > cursor {
				start := number(part[pair[2]:pair[3]]) - shift
				text := part[cursor:pair[0]]
				line.Text += text
				end := start + number(part[pair[4]:pair[5]])
				start = max(0, start)
				// Spaces, punctuation and joined glyphs can have zero duration.
				// Preserve their text without throwing away the entire line.
				if end <= start {
					pending += text
				} else {
					line.Words = append(line.Words, Word{start, end, pending + text})
					pending = ""
				}
			}
			cursor = pair[1]
		}
		if pending != "" && len(line.Words) > 0 {
			line.Words[len(line.Words)-1].Text += pending
		}
		if cursor == len(part) && len(line.Text) > 0 && len(line.Text) <= 480 {
			lines = append(lines, line)
		}
		if len(lines) >= 500 {
			break
		}
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].At < lines[j].At })
	return boundTiming(lines)
}

// Keep the state response below the TV's receive limit. Bad timings degrade
// locally to a line with no word markers, never to a broken playback clock.
func boundTiming(lines []Line) []Line {
	remaining := 5500
	out := lines[:0]
	for i, line := range lines {
		if strings.TrimSpace(line.Text) == "" {
			continue
		}
		until := line.At + 60000
		if i+1 < len(lines) {
			until = min(until, lines[i+1].At)
		}
		last := line.At
		if len(line.Words) > min(remaining, 160) {
			line.Words = nil
		}
		for j := range line.Words {
			w := &line.Words[j]
			if w.End == 0 && j == len(line.Words)-1 {
				w.End = min(until, w.At+900)
			}
			if j > 0 && w.At < last && w.At > line.Words[j-1].At {
				// A previous sustained note may overlap the onset of the next.
				line.Words[j-1].End = w.At
				last = w.At
			}
			if w.At < last || w.At >= until || w.End <= w.At {
				line.Words = nil
				break
			}
			w.End = min(w.End, until)
			last = w.End
		}
		remaining -= len(line.Words)
		out = append(out, line)
	}
	return out
}

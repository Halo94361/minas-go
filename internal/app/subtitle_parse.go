package app

import (
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// SubtitleCue 是一条已解码的字幕时间段与纯文本。
type SubtitleCue struct {
	Start time.Duration
	End   time.Duration
	Text  string
}

var (
	reSubOverrideTag = regexp.MustCompile(`\{[^}]*\}`)
	reSubHTMLTag     = regexp.MustCompile(`<[^>]*>`)
	reSubBRTag       = regexp.MustCompile(`(?i)<br\s*/?>`)
)

// ParseSubtitleCues 解析 SRT、WebVTT 与 ASS/SSA 文本，返回按开始时间升序排列的非空字幕条目。
func ParseSubtitleCues(text string) []SubtitleCue {
	text = strings.TrimPrefix(text, "\uFEFF")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil
	}
	if isASSText(trimmed) {
		return sortSubtitleCues(parseASSCues(text))
	}
	return sortSubtitleCues(parseBlockCues(text))
}

// SubtitleTextAt 返回播放位置加上时间偏移后应显示的字幕文本（支持重叠条目多行拼接）。
func SubtitleTextAt(cues []SubtitleCue, pos, offset time.Duration) string {
	t := pos + offset
	if t < 0 {
		return ""
	}
	var active []string
	for _, c := range cues {
		if c.Start > t {
			break
		}
		if t < c.End && c.Text != "" {
			active = append(active, c.Text)
		}
	}
	return strings.Join(active, "\n")
}

func isASSText(s string) bool {
	upper := strings.ToUpper(s)
	return strings.Contains(upper, "[SCRIPT INFO]") ||
		strings.Contains(upper, "DIALOGUE:") ||
		strings.Contains(upper, "[EVENTS]")
}

func parseBlockCues(text string) []SubtitleCue {
	lines := strings.Split(text, "\n")
	cues := make([]SubtitleCue, 0, len(lines)/4)
	for i := 0; i < len(lines); {
		line := strings.TrimSpace(lines[i])
		switch {
		case line == "":
			i++
			continue
		case strings.HasPrefix(line, "WEBVTT"):
			i++
			continue
		case strings.HasPrefix(line, "NOTE"):
			i++
			for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
				i++
			}
			continue
		case line == "STYLE" || line == "REGION" || strings.HasPrefix(line, "STYLE "):
			i++
			for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
				i++
			}
			continue
		}
		if !strings.Contains(line, "-->") {
			i++
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			i++
			continue
		}
		start, okStart := parseSubtitleTime(fields[0])
		end, okEnd := parseSubtitleTime(fields[2])
		j := i + 1
		var body []string
		for j < len(lines) {
			next := strings.TrimSpace(lines[j])
			if next == "" || strings.Contains(next, "-->") {
				break
			}
			if isAllDigits(next) && j+1 < len(lines) && strings.Contains(lines[j+1], "-->") {
				break
			}
			body = append(body, lines[j])
			j++
		}
		if okStart && okEnd && end > start {
			if cleaned := cleanSubtitleText(strings.Join(body, "\n"), false); cleaned != "" {
				cues = append(cues, SubtitleCue{Start: start, End: end, Text: cleaned})
			}
		}
		i = j
	}
	return cues
}

func parseASSCues(text string) []SubtitleCue {
	lines := strings.Split(text, "\n")
	inEvents := true
	fieldCount, startIdx, endIdx, textIdx := 10, 1, 2, 9
	cues := make([]SubtitleCue, 0, len(lines)/2)
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inEvents = strings.EqualFold(line, "[Events]")
			continue
		}
		if !inEvents {
			continue
		}
		if strings.HasPrefix(strings.ToLower(line), "format:") {
			parts := strings.Split(strings.TrimSpace(line[len("Format:"):]), ",")
			count := len(parts)
			si, ei, ti := -1, -1, -1
			for idx, p := range parts {
				switch strings.ToLower(strings.TrimSpace(p)) {
				case "start":
					si = idx
				case "end":
					ei = idx
				case "text":
					ti = idx
				}
			}
			if si >= 0 && ei >= 0 && ti >= 0 {
				fieldCount, startIdx, endIdx, textIdx = count, si, ei, ti
			}
			continue
		}
		if !strings.HasPrefix(line, "Dialogue:") {
			continue
		}
		payload := strings.TrimSpace(line[len("Dialogue:"):])
		parts := strings.SplitN(payload, ",", fieldCount)
		if len(parts) < fieldCount || startIdx >= len(parts) || endIdx >= len(parts) || textIdx >= len(parts) {
			continue
		}
		start, okStart := parseSubtitleTime(parts[startIdx])
		end, okEnd := parseSubtitleTime(parts[endIdx])
		if !okStart || !okEnd || end <= start {
			continue
		}
		cleaned := cleanSubtitleText(parts[textIdx], true)
		if cleaned != "" {
			cues = append(cues, SubtitleCue{Start: start, End: end, Text: cleaned})
		}
	}
	return cues
}

func parseSubtitleTime(s string) (time.Duration, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	if s == "" {
		return 0, false
	}
	parts := strings.Split(s, ":")
	var hours, mins float64
	var secs float64
	var err error
	switch len(parts) {
	case 3:
		if hours, err = strconv.ParseFloat(strings.TrimSpace(parts[0]), 64); err != nil {
			return 0, false
		}
		if mins, err = strconv.ParseFloat(strings.TrimSpace(parts[1]), 64); err != nil {
			return 0, false
		}
		secs, err = strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
	case 2:
		if mins, err = strconv.ParseFloat(strings.TrimSpace(parts[0]), 64); err != nil {
			return 0, false
		}
		secs, err = strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	default:
		return 0, false
	}
	if err != nil || hours < 0 || mins < 0 || secs < 0 || secs >= 60 || mins >= 60 {
		return 0, false
	}
	d := time.Duration(hours*3600*float64(time.Second) + mins*60*float64(time.Second) + secs*float64(time.Second) + 0.5)
	return d, true
}

func cleanSubtitleText(s string, ass bool) string {
	if ass {
		s = strings.ReplaceAll(s, `\N`, "\n")
		s = strings.ReplaceAll(s, `\n`, "\n")
		s = strings.ReplaceAll(s, `\h`, " ")
	}
	s = reSubOverrideTag.ReplaceAllString(s, "")
	s = reSubBRTag.ReplaceAllString(s, "\n")
	s = reSubHTMLTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\uFEFF", "")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func sortSubtitleCues(cues []SubtitleCue) []SubtitleCue {
	sort.SliceStable(cues, func(i, j int) bool { return cues[i].Start < cues[j].Start })
	return cues
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

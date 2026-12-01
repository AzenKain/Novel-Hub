package defaultcover

import (
	"fmt"
	"hash/fnv"
	"strings"
)

// AudioChapterPreview represents one chapter item shown in the AudioCard preview list.
type AudioChapterPreview struct {
	Title   string
	StartMs int64
}

// AudioCardSpec describes metadata and stream properties rendered into an audio fallback SVG cover.
// Core elements remain centered within y=80..480 so both 3:4 library cards and 1:1 audio player crops frame cleanly.
type AudioCardSpec struct {
	Format          string
	Title           string
	Author          string
	Series          string
	DurationSeconds float64
	SampleRate      int
	Channels        int
	Codec           string
	Chapters        []AudioChapterPreview
}

// RenderAudioCard generates a studio-themed 400x560 SVG cover for audiobooks and audio files lacking embedded art.
func RenderAudioCard(spec AudioCardSpec) []byte {
	badge := strings.ToUpper(TruncateRunes(spec.Format, 8))
	if badge == "" {
		badge = "AUDIO"
	}
	badgeWidth := max(54, min(110, len([]rune(badge))*9+20))
	badgeCenterX := 44 + badgeWidth/2

	title := SanitizeText(spec.Title)
	if title == "" {
		title = "Audiobook"
	}
	titleLines := WrapLines(title, 25, 2)
	if len(titleLines) == 0 {
		titleLines = []string{"Audiobook"}
	}

	author := SanitizeText(spec.Author)
	if author == "" {
		author = SanitizeText(spec.Series)
	}
	subtitle := buildAudioSubtitle(author, len(spec.Chapters), spec.DurationSeconds)

	techChip := buildAudioTechChip(spec.DurationSeconds, spec.Codec, spec.SampleRate)
	var techChipSVG string
	if techChip != "" {
		chipX := 44 + badgeWidth + 8
		chipText := TruncateRunes(techChip, 24)
		chipW := min(356-chipX, max(78, len([]rune(chipText))*7+18))
		if chipW >= 56 {
			techChipSVG = fmt.Sprintf(
				`<rect x="%d" y="92" width="%d" height="24" rx="6" fill="#1E1B4B" stroke="#4C1D95" stroke-width="1"/>`+
					`<text x="%d" y="108" text-anchor="middle" font-family="system-ui,-apple-system,sans-serif" font-size="10.5" font-weight="600" fill="#DDD6FE">%s</text>`,
				chipX, chipW, chipX+chipW/2, EscapeXML(chipText),
			)
		}
	}

	var titleSVG strings.Builder
	subY := 172
	if len(titleLines) == 1 {
		fmt.Fprintf(&titleSVG,
			`<text x="44" y="148" font-family="system-ui,-apple-system,sans-serif" font-size="19.5" font-weight="700" fill="#F8FAFC">%s</text>`,
			EscapeXML(titleLines[0]))
	} else {
		fmt.Fprintf(&titleSVG,
			`<text x="44" y="142" font-family="system-ui,-apple-system,sans-serif" font-size="17" font-weight="700" fill="#F8FAFC">%s</text>`+
				`<text x="44" y="163" font-family="system-ui,-apple-system,sans-serif" font-size="17" font-weight="700" fill="#F8FAFC">%s</text>`,
			EscapeXML(titleLines[0]), EscapeXML(titleLines[1]))
		subY = 183
	}

	subSVG := fmt.Sprintf(
		`<text x="44" y="%d" font-family="system-ui,-apple-system,sans-serif" font-size="12" fill="#C4B5FD">%s</text>`,
		subY, EscapeXML(TruncateRunes(subtitle, 42)),
	)

	waveformSVG := renderAudioWaveformPanel(title + "|" + badge)
	lowerPreviewSVG := renderAudioLowerPreview(spec)

	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 560" width="400" height="560">
  <defs>
    <linearGradient id="ac-bg" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0%%" stop-color="#6D28D9"/>
      <stop offset="100%%" stop-color="#3B0764"/>
    </linearGradient>
    <linearGradient id="ac-wave" x1="0" y1="0" x2="1" y2="0">
      <stop offset="0%%" stop-color="#A78BFA"/>
      <stop offset="55%%" stop-color="#818CF8"/>
      <stop offset="100%%" stop-color="#38BDF8"/>
    </linearGradient>
    <clipPath id="ac-card-clip">
      <rect x="24" y="24" width="352" height="512" rx="12"/>
    </clipPath>
    <clipPath id="ac-center-clip">
      <rect x="40" y="88" width="320" height="390"/>
    </clipPath>
  </defs>
  <rect width="400" height="560" rx="16" fill="url(#ac-bg)"/>
  <rect x="24" y="24" width="352" height="512" rx="12" fill="#0F172A" stroke="#4C1D95" stroke-width="1"/>
  <g clip-path="url(#ac-card-clip)">
    <rect x="24" y="24" width="352" height="48" fill="#1E1B4B" opacity="0.72"/>
    <circle cx="48" cy="48" r="4" fill="#A78BFA"/>
    <circle cx="60" cy="48" r="4" fill="#38BDF8" opacity="0.75"/>
    <text x="74" y="52" font-family="system-ui,-apple-system,sans-serif" font-size="10.5" font-weight="700" letter-spacing="1.4" fill="#C4B5FD">AUDIOBOOK STUDIO</text>
  </g>
  <g clip-path="url(#ac-center-clip)">
    <rect x="44" y="92" width="%d" height="24" rx="6" fill="#A78BFA"/>
    <text x="%d" y="108" text-anchor="middle" font-family="system-ui,-apple-system,sans-serif" font-size="12" font-weight="700" fill="#1E1B4B">%s</text>
    %s
    %s
    %s
    %s
    %s
  </g>
  <text x="200" y="512" text-anchor="middle" font-family="system-ui,-apple-system,sans-serif" font-size="11" fill="#64748B">NovelHub WaxFlow Engine</text>
</svg>`,
		badgeWidth, badgeCenterX, EscapeXML(badge),
		techChipSVG,
		titleSVG.String(),
		subSVG,
		waveformSVG,
		lowerPreviewSVG,
	)

	return []byte(svg)
}

func renderAudioWaveformPanel(seed string) string {
	var b strings.Builder
	b.WriteString(`<rect x="44" y="202" width="312" height="106" rx="10" fill="#1E293B" stroke="#334155" stroke-width="1"/>`)
	// Minimal vinyl + play emblem on left
	b.WriteString(`<circle cx="92" cy="255" r="30" fill="#0F172A" stroke="#7C3AED" stroke-width="2"/>`)
	b.WriteString(`<circle cx="92" cy="255" r="20" fill="none" stroke="#475569" stroke-width="1" stroke-dasharray="6 3"/>`)
	b.WriteString(`<circle cx="92" cy="255" r="13" fill="#6D28D9"/>`)
	b.WriteString(`<polygon points="89,249 89,261 99,255" fill="#F8FAFC"/>`)

	// Deterministic acoustic waveform bars
	h := fnv.New32a()
	_, _ = h.Write([]byte(seed))
	state := h.Sum32()
	if state == 0 {
		state = 0x9e3779b9
	}

	const barCount = 28
	const startX = 140
	const barW = 4
	const gap = 3
	const midY = 255

	for i := 0; i < barCount; i++ {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		// Envelope tapers smoothly near both ends for an organic waveform silhouette
		edgeDist := min(i, barCount-1-i)
		maxHalf := 28
		if edgeDist < 4 {
			maxHalf = 12 + edgeDist*4
		}
		halfH := 7 + int(state%uint32(maxHalf))
		x := startX + i*(barW+gap)
		y := midY - halfH
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" rx="2" fill="url(#ac-wave)" opacity="0.92"/>`,
			x, y, barW, halfH*2)
	}
	return b.String()
}

func renderAudioLowerPreview(spec AudioCardSpec) string {
	var b strings.Builder
	if len(spec.Chapters) > 0 {
		b.WriteString(`<text x="44" y="330" font-family="system-ui,-apple-system,sans-serif" font-size="10.5" font-weight="600" letter-spacing="0.8" fill="#94A3B8">CHAPTER PREVIEW</text>`)
		limit := min(3, len(spec.Chapters))
		y := 340
		for i := 0; i < limit; i++ {
			ch := spec.Chapters[i]
			chTitle := SanitizeText(ch.Title)
			if chTitle == "" {
				chTitle = fmt.Sprintf("Chapter %d", i+1)
			}
			ts := formatTimestampMs(ch.StartMs)
			rowFill := "#1E293B"
			if i%2 == 1 {
				rowFill = "#162032"
			}
			fmt.Fprintf(&b, `<rect x="44" y="%d" width="312" height="34" rx="6" fill="%s" stroke="#334155" stroke-width="1"/>`, y, rowFill)
			fmt.Fprintf(&b, `<rect x="52" y="%d" width="48" height="20" rx="4" fill="#312E81"/>`, y+7)
			fmt.Fprintf(&b, `<text x="76" y="%d" text-anchor="middle" font-family="ui-monospace,SFMono-Regular,Menlo,monospace" font-size="10" font-weight="600" fill="#C4B5FD">%s</text>`,
				y+21, EscapeXML(ts))
			fmt.Fprintf(&b, `<text x="110" y="%d" font-family="system-ui,-apple-system,sans-serif" font-size="11" font-weight="500" fill="#E2E8F0">%s</text>`,
				y+21, EscapeXML(TruncateRunes(chTitle, 27)))
			y += 40
		}
		return b.String()
	}

	b.WriteString(`<text x="44" y="330" font-family="system-ui,-apple-system,sans-serif" font-size="10.5" font-weight="600" letter-spacing="0.8" fill="#94A3B8">AUDIO STREAM</text>`)
	rows := buildAudioStreamRows(spec)
	y := 340
	for i, row := range rows {
		if i >= 3 {
			break
		}
		rowFill := "#1E293B"
		if i%2 == 1 {
			rowFill = "#162032"
		}
		fmt.Fprintf(&b, `<rect x="44" y="%d" width="312" height="34" rx="6" fill="%s" stroke="#334155" stroke-width="1"/>`, y, rowFill)
		fmt.Fprintf(&b, `<text x="56" y="%d" font-family="system-ui,-apple-system,sans-serif" font-size="10.5" font-weight="600" fill="#94A3B8">%s</text>`,
			y+21, EscapeXML(row[0]))
		fmt.Fprintf(&b, `<text x="344" y="%d" text-anchor="end" font-family="system-ui,-apple-system,sans-serif" font-size="11" font-weight="600" fill="#E2E8F0">%s</text>`,
			y+21, EscapeXML(TruncateRunes(row[1], 24)))
		y += 40
	}
	return b.String()
}

func buildAudioStreamRows(spec AudioCardSpec) [][2]string {
	var rows [][2]string
	dur := formatAudioDuration(spec.DurationSeconds)
	if dur != "" {
		rows = append(rows, [2]string{"Duration", dur})
	} else {
		rows = append(rows, [2]string{"Type", "Audio Track"})
	}

	codec := strings.ToUpper(SanitizeText(spec.Codec))
	if codec == "" {
		codec = strings.ToUpper(SanitizeText(spec.Format))
	}
	if codec == "" {
		codec = "Audio"
	}
	rows = append(rows, [2]string{"Codec", codec})

	if spec.SampleRate > 0 {
		chLabel := ""
		switch spec.Channels {
		case 1:
			chLabel = " · Mono"
		case 2:
			chLabel = " · Stereo"
		default:
			if spec.Channels > 2 {
				chLabel = fmt.Sprintf(" · %d ch", spec.Channels)
			}
		}
		rows = append(rows, [2]string{"Quality", fmt.Sprintf("%.1f kHz%s", float64(spec.SampleRate)/1000.0, chLabel)})
	} else if series := SanitizeText(spec.Series); series != "" {
		rows = append(rows, [2]string{"Album / Series", series})
	} else {
		rows = append(rows, [2]string{"Playback", "Native Stream"})
	}
	return rows
}

func buildAudioSubtitle(author string, chapterCount int, durationSeconds float64) string {
	var parts []string
	if author != "" {
		parts = append(parts, TruncateRunes(author, 22))
	}
	if chapterCount > 0 {
		chWord := "chapters"
		if chapterCount == 1 {
			chWord = "chapter"
		}
		parts = append(parts, fmt.Sprintf("%d %s", chapterCount, chWord))
	} else if dur := formatAudioDuration(durationSeconds); dur != "" {
		parts = append(parts, dur)
	}
	if len(parts) == 0 {
		return "Audio Track"
	}
	return strings.Join(parts, " · ")
}

func buildAudioTechChip(durationSeconds float64, codec string, sampleRate int) string {
	var parts []string
	if dur := formatAudioDuration(durationSeconds); dur != "" {
		parts = append(parts, dur)
	}
	if c := strings.ToUpper(SanitizeText(codec)); c != "" {
		parts = append(parts, c)
	} else if sampleRate > 0 {
		parts = append(parts, fmt.Sprintf("%.1f kHz", float64(sampleRate)/1000.0))
	}
	return strings.Join(parts, " · ")
}

func formatAudioDuration(seconds float64) string {
	if seconds <= 0 {
		return ""
	}
	totalSec := int(seconds + 0.5)
	if totalSec <= 0 {
		return "<1s"
	}
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	s := totalSec % 60
	if h > 0 {
		return fmt.Sprintf("%dh %02dm", h, m)
	}
	if m > 0 {
		return fmt.Sprintf("%dm %02ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func formatTimestampMs(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	totalSec := ms / 1000
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	s := totalSec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

package defaultcover

import (
	"encoding/xml"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestGenerateSVG_WordWrap(t *testing.T) {
	title := "0: Introducing Artsy Engineering Radio"
	author := "Artsy Engineering"

	svgBytes := GenerateSVG(title, author)
	svgStr := string(svgBytes)

	if !strings.Contains(svgStr, "<?xml") {
		t.Error("expected XML header in SVG output")
	}

	if !strings.Contains(svgStr, "0: Introducing Artsy") {
		t.Error("expected first wrapped title line in SVG output")
	}
	if !strings.Contains(svgStr, "Engineering Radio") {
		t.Error("expected second wrapped title line in SVG output")
	}

	if !strings.Contains(svgStr, "Artsy Engineering") {
		t.Error("expected author name in SVG output")
	}
}

func TestGenerateSVG_ShortTitle(t *testing.T) {
	title := "Short"
	author := "Author"

	svgBytes := GenerateSVG(title, author)
	svgStr := string(svgBytes)

	if !strings.Contains(svgStr, "Short") {
		t.Error("expected short title in SVG output")
	}
}

func TestGenerateSVG_VietnameseRuneWrapping(t *testing.T) {
	title := "Báo cáo thực tập tốt nghiệp về công nghệ phần mềm và trí tuệ nhân tạo"
	author := "Nguyễn Văn Minh Nhật Hoàng Sơn"

	lines := wrapText(title, 24)
	for _, ln := range lines {
		if len([]rune(ln)) > 24 {
			t.Fatalf("wrapped line exceeds 24 runes: %q (%d runes)", ln, len([]rune(ln)))
		}
	}

	svgStr := string(GenerateSVG(title, author))
	if !strings.Contains(svgStr, "Báo cáo thực tập") {
		t.Fatalf("expected Vietnamese words preserved without mid-rune slicing: %s", svgStr)
	}
}

func TestRenderCardProducesValidXMLAndUTF8(t *testing.T) {
	svg := RenderCard(CardSpec{
		Theme: CardTheme{
			IDPrefix:  "tc",
			BgTop:     "#147A40",
			BgBottom:  "#0D572D",
			HeaderBg:  "#147A40",
			BadgeBg:   "#22C55E",
			BadgeText: "#052E16",
			SubColor:  "#BBF7D0",
		},
		Badge:        "xlsx",
		Title:        "Báo cáo Tổng hợp Chi phí Q4 & Kế hoạch\x00\x0b 2026 — Phòng Tài chính",
		Subtitle:     "3 sheets · 22 rows × 6 cols",
		SectionLabel: "WORKSHEET PREVIEW",
		BodySVG:      RenderSkeletonBody("#22C55E", "#E6F4EA", "#0F5132", "Summary"),
	})

	if !utf8.Valid(svg) {
		t.Fatal("RenderCard produced invalid UTF-8")
	}
	var parsed any
	if err := xml.Unmarshal(svg, &parsed); err != nil {
		t.Fatalf("RenderCard produced invalid XML: %v\n%s", err, string(svg))
	}
	str := string(svg)
	if !strings.Contains(str, "XLSX") || !strings.Contains(str, "Báo cáo Tổng hợp") {
		t.Fatalf("missing badge or title in SVG:\n%s", str)
	}
	if strings.Contains(str, "NovelHub") {
		t.Fatalf("unexpected NovelHub footer watermark in card:\n%s", str)
	}
	if strings.ContainsRune(str, '\x00') || strings.ContainsRune(str, '\x0b') {
		t.Fatalf("control bytes leaked into SVG")
	}
}

func TestWrapLinesAndDocumentPreviewBody(t *testing.T) {
	lines := WrapLines("SuperLongSingleTokenWithoutSpaces1234567890", 12, 2)
	if len(lines) != 2 || !strings.HasSuffix(lines[1], "...") {
		t.Fatalf("unexpected wrapped token lines: %#v", lines)
	}

	body := RenderDocumentPreviewBody("#2563EB", "#EFF6FF", "#1E3A8A", []PreviewBlock{
		{Text: "Chapter 1: Architecture & Design", IsHeading: true},
		{Text: "First body paragraph with crisp text wrapping across lines."},
	}, "Empty")
	if !strings.Contains(body, "Chapter 1:") || !strings.Contains(body, "#EFF6FF") {
		t.Fatalf("expected heading tint and text in preview body: %s", body)
	}

	fallback := RenderDocumentPreviewBody("#2563EB", "#EFF6FF", "#1E3A8A", nil, "Empty Document")
	if !strings.Contains(fallback, "Empty Document") {
		t.Fatalf("expected empty fallback label, got: %s", fallback)
	}
}

func TestRenderAudioCard_ChaptersAndStreamFallback(t *testing.T) {
	// Case 1: Chaptered audiobook (M4B) renders chapter preview inside 1:1 safe crop.
	chaptered := RenderAudioCard(AudioCardSpec{
		Format:          "m4b",
		Title:           "Project Hail Mary: Unabridged Edition",
		Author:          "Andy Weir",
		DurationSeconds: 16*3600 + 10*60,
		SampleRate:      44100,
		Channels:        2,
		Codec:           "aac",
		Chapters: []AudioChapterPreview{
			{Title: "Opening Log", StartMs: 0},
			{Title: "Chapter 1: Tau Ceti", StartMs: 125_000},
			{Title: "Chapter 2: Rocky & Grace", StartMs: 3_725_000},
			{Title: "Ignored 4th Chapter", StartMs: 4_000_000},
		},
	})
	if !utf8.Valid(chaptered) {
		t.Fatalf("chaptered audio SVG is not valid UTF-8")
	}
	var parsed any
	if err := xml.Unmarshal(chaptered, &parsed); err != nil {
		t.Fatalf("chaptered audio SVG is invalid XML: %v\n%s", err, string(chaptered))
	}
	chapteredStr := string(chaptered)
	for _, want := range []string{
		"AUDIOBOOK STUDIO",
		"M4B",
		"16h 10m · AAC",
		"Project Hail Mary",
		"Andy Weir · 4 chapters",
		"CHAPTER PREVIEW",
		"00:00",
		"02:05",
		"1:02:05",
		"Rocky &amp; Grace",
		`id="ac-center-clip"`,
	} {
		if !strings.Contains(chapteredStr, want) {
			t.Errorf("expected chaptered audio SVG to contain %q\n%s", want, chapteredStr)
		}
	}
	if strings.Contains(chapteredStr, "NovelHub WaxFlow Engine") {
		t.Errorf("unexpected WaxFlow watermark in audio SVG")
	}
	if strings.Contains(chapteredStr, "Ignored 4th Chapter") {
		t.Errorf("expected at most 3 preview chapters in audio cover card")
	}

	// Case 2: Chapterless audio stream (FLAC) renders stream specs and sanitizes XML/control chars.
	streamOnly := RenderAudioCard(AudioCardSpec{
		Format:          "flac",
		Title:           "Symphony & Sound\x00\x0b",
		Series:          "Vault <HD>",
		DurationSeconds: 195,
		SampleRate:      44100,
		Channels:        2,
		Codec:           "flac",
	})
	if !utf8.Valid(streamOnly) {
		t.Fatalf("stream audio SVG is not valid UTF-8")
	}
	if err := xml.Unmarshal(streamOnly, &parsed); err != nil {
		t.Fatalf("stream audio SVG is invalid XML: %v\n%s", err, string(streamOnly))
	}
	streamStr := string(streamOnly)
	if strings.ContainsRune(streamStr, '\x00') || strings.ContainsRune(streamStr, '\x0b') {
		t.Fatalf("control bytes leaked into audio SVG")
	}
	for _, want := range []string{
		"FLAC",
		"3m 15s · FLAC",
		"Symphony &amp; Sound",
		"Vault &lt;HD&gt; · 3m 15s",
		"AUDIO STREAM",
		"3m 15s",
		"44.1 kHz · Stereo",
	} {
		if !strings.Contains(streamStr, want) {
			t.Errorf("expected stream audio SVG to contain %q\n%s", want, streamStr)
		}
	}

	// Case 3: Minimal empty spec falls back cleanly without crashing or blank fields.
	minimal := RenderAudioCard(AudioCardSpec{})
	if !utf8.Valid(minimal) {
		t.Fatalf("minimal audio SVG is not valid UTF-8")
	}
	if err := xml.Unmarshal(minimal, &parsed); err != nil {
		t.Fatalf("minimal audio SVG is invalid XML: %v\n%s", err, string(minimal))
	}
	minimalStr := string(minimal)
	for _, want := range []string{
		"AUDIO",
		"Audiobook",
		"Audio Track",
		"AUDIO STREAM",
		"Native Stream",
	} {
		if !strings.Contains(minimalStr, want) {
			t.Errorf("expected minimal audio SVG to contain %q\n%s", want, minimalStr)
		}
	}
}

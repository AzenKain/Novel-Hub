package deckdoc

import (
	"encoding/xml"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDeckDocRenderCoverSVG(t *testing.T) {
	deck := NewDeck(FormatPPTX)
	deck.Metadata.Title = "Quarterly Architecture Review"
	deck.Metadata.Author = "Allppt.com"
	deck.Slides = []Slide{
		{
			Number:     1,
			Title:      "System Overview",
			Background: &Fill{Kind: "solid", Color: "#0F172A", Opacity: 1},
			Elements: []Element{
				{
					Kind:     ElementShape,
					X:        60,
					Y:        80,
					Width:    840,
					Height:   140,
					ViewBoxW: 840,
					ViewBoxH: 140,
					SVGPath:  "M0,0 L840,0 L840,140 L0,140 Z",
					Fill: &Fill{
						Kind:     "linear",
						AngleDeg: 0,
						Stops: []GradientStop{
							{Position: 0, Color: "#EE9E13", Opacity: 1},
							{Position: 1, Color: "#19A695", Opacity: 1},
						},
					},
					Text: &TextBody{
						VertAlign: "middle",
						Paragraphs: []TextParagraph{
							{Align: "center", Runs: []TextRun{{Text: "System Overview", FontSizePt: 44, Bold: true, Color: "#FFFFFF"}}},
							{Align: "center", BulletType: "auto", Runs: []TextRun{{Text: "Zero-dependency Go parsers", FontSizePt: 20}}},
						},
					},
				},
			},
		},
		{Number: 2, Title: "Storage Layer"},
		{Number: 3, Title: "Reader Pipeline"},
		{Number: 4, Title: "Security"},
		{Number: 5, Title: "Roadmap"},
	}

	svg := deck.RenderCoverSVG()
	if !utf8.Valid(svg) {
		t.Fatal("RenderCoverSVG produced invalid UTF-8")
	}
	var parsed any
	if err := xml.Unmarshal(svg, &parsed); err != nil {
		t.Fatalf("RenderCoverSVG produced invalid XML: %v\n%s", err, string(svg))
	}
	s := string(svg)
	for _, want := range []string{
		`viewBox="0 0 400 560"`,
		"PPTX",
		"Quarterly Architecture",
		"5 slides",
		"SLIDE DECK PREVIEW",
		"linearGradient",
		"#EE9E13",
		"#19A695",
		`text-anchor="middle"`,
		"System Overview",
		"Zero-dependency Go parsers",
		"SLIDE 2",
		"+2 MORE",
		"16:9",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("expected %q in deckdoc SVG cover:\n%s", want, s)
		}
	}
	if strings.Contains(s, "NovelHub DeckCraft Engine") {
		t.Fatalf("unexpected engine watermark in deckdoc cover:\n%s", s)
	}

	fb := RenderFallbackCoverSVG("odp", "Corrupt Deck", "")
	if err := xml.Unmarshal(fb, &parsed); err != nil {
		t.Fatalf("RenderFallbackCoverSVG invalid XML: %v", err)
	}
	if !strings.Contains(string(fb), "ODP") || !strings.Contains(string(fb), "Corrupt Deck") {
		t.Fatalf("unexpected fallback cover: %s", string(fb))
	}
}

func TestExtractSlideTitlePrefersDisplayHeadingOverURLFooter(t *testing.T) {
	elems := []Element{
		{
			Kind: ElementShape,
			Y:    510,
			Text: &TextBody{
				Paragraphs: []TextParagraph{{
					Align: "center",
					Runs:  []TextRun{{Text: "http://www.free-powerpoint-templates-design.com", FontSizePt: 10}},
				}},
			},
		},
		{
			Kind: ElementShape,
			Y:    340,
			Text: &TextBody{
				Paragraphs: []TextParagraph{{
					Align: "center",
					Runs:  []TextRun{{Text: "Industry 4.0 Overview", FontSizePt: 48, Bold: true}},
				}},
			},
		},
	}
	if got := extractSlideTitle(elems); got != "Industry 4.0 Overview" {
		t.Fatalf("extractSlideTitle = %q, want %q", got, "Industry 4.0 Overview")
	}
}

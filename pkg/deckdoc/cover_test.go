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
					X:        40,
					Y:        40,
					Width:    300,
					Height:   120,
					ViewBoxW: 300,
					ViewBoxH: 120,
					SVGPath:  "M0,0 L300,0 L300,120 L0,120 Z",
					Fill:     &Fill{Kind: "solid", Color: "#EA580C", Opacity: 1},
					Text: &TextBody{
						Paragraphs: []TextParagraph{
							{Runs: []TextRun{{Text: "System Overview"}}},
							{BulletType: "auto", Runs: []TextRun{{Text: "Zero-dependency Go parsers"}}},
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
		"SLIDE 1",
		"System Overview",
		"Zero-dependency Go parsers",
		"SLIDE 2",
		"+2 MORE",
		"NovelHub DeckCraft Engine",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("expected %q in deckdoc SVG cover:\n%s", want, s)
		}
	}

	fb := RenderFallbackCoverSVG("odp", "Corrupt Deck", "")
	if err := xml.Unmarshal(fb, &parsed); err != nil {
		t.Fatalf("RenderFallbackCoverSVG invalid XML: %v", err)
	}
	if !strings.Contains(string(fb), "ODP") || !strings.Contains(string(fb), "Corrupt Deck") {
		t.Fatalf("unexpected fallback cover: %s", string(fb))
	}
}

package deckdoc_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"novelhub/pkg/deckdoc"
)

func samplePresentationPath(t *testing.T, name string) string {
	t.Helper()
	p := filepath.Join("..", "..", "sample_file", name)
	if _, err := os.Stat(p); err != nil {
		t.Skipf("sample file missing (%s): %v", p, err)
	}
	return p
}

func TestRealSamplePresentations(t *testing.T) {
	t.Run("pptx_sample5", func(t *testing.T) {
		p := samplePresentationPath(t, "sample-5.pptx")
		deck, err := deckdoc.Open(p)
		if err != nil {
			t.Fatalf("Open(pptx): %v", err)
		}
		if len(deck.Slides) != 7 {
			t.Fatalf("slide count = %d, want 7", len(deck.Slides))
		}
		if deck.SlideWidthPt <= 0 || deck.SlideHeightPt <= 0 {
			t.Fatalf("invalid slide dims: %vx%v", deck.SlideWidthPt, deck.SlideHeightPt)
		}
		if len(deck.Assets) == 0 {
			t.Fatalf("expected embedded images in sample-5.pptx")
		}
		for i, sl := range deck.Slides {
			t.Logf("PPTX slide[%d]: title=%q bg=%+v elements=%d notesLen=%d", i+1, sl.Title, sl.Background, len(sl.Elements), len(sl.Notes))
			if len(sl.Elements) == 0 {
				t.Errorf("slide %d has 0 elements", i+1)
			}
		}
		html := deck.RenderSlideHTML(0, deckdoc.RenderOptions{ImagePrefix: "/assets/", IncludeNotes: true})
		if !strings.Contains(html, "Your Company") {
			t.Fatalf("expected slide 1 company title in HTML: %s", html)
		}
	})

	t.Run("ppt_1MB", func(t *testing.T) {
		p := samplePresentationPath(t, "file_example_PPT_1MB.ppt")
		deck, err := deckdoc.Open(p)
		if err != nil {
			t.Fatalf("Open(ppt): %v", err)
		}
		if len(deck.Slides) < 2 {
			t.Fatalf("expected multiple slides in file_example_PPT_1MB.ppt, got %d", len(deck.Slides))
		}
		t.Logf("PPT 1MB: dims=%.1fx%.1f slides=%d assets=%d", deck.SlideWidthPt, deck.SlideHeightPt, len(deck.Slides), len(deck.Assets))
		wantTitles := []string{"Lorem ipsum", "Chart", "Table", "Photo"}
		for i, sl := range deck.Slides {
			t.Logf("PPT slide[%d]: title=%q elements=%d", i+1, sl.Title, len(sl.Elements))
			if len(sl.Elements) == 0 {
				t.Errorf("PPT slide %d has 0 elements", i+1)
			}
			if strings.Contains(sl.Title, "Click to edit") {
				t.Errorf("PPT slide %d leaked master prompt text into title: %q", i+1, sl.Title)
			}
			if i < len(wantTitles) && sl.Title != wantTitles[i] {
				t.Errorf("PPT slide %d title = %q, want %q", i+1, sl.Title, wantTitles[i])
			}
		}
		dto := deck.ToRenderDTO("/api/v1/reader/b/asset", "f1")
		if dto.SlideCount != len(deck.Slides) {
			t.Fatalf("DTO slide count mismatch")
		}
	})

	t.Run("odp_1MB", func(t *testing.T) {
		p := samplePresentationPath(t, "file_example_ODP_1MB.odp")
		deck, err := deckdoc.Open(p)
		if err != nil {
			t.Fatalf("Open(odp): %v", err)
		}
		if len(deck.Slides) != 4 {
			t.Fatalf("expected 4 slides in file_example_ODP_1MB.odp, got %d", len(deck.Slides))
		}
		// Must be landscape slide dimensions (~793x595pt for 28x21cm), not portrait handout!
		if deck.SlideWidthPt <= deck.SlideHeightPt {
			t.Fatalf("expected landscape ODP dimensions, got %.1fx%.1f", deck.SlideWidthPt, deck.SlideHeightPt)
		}
		var chartCount, tableCount int
		for i, sl := range deck.Slides {
			for _, el := range sl.Elements {
				if el.Kind == deckdoc.ElementChart {
					chartCount++
				}
				if el.Kind == deckdoc.ElementTable {
					tableCount++
				}
			}
			t.Logf("ODP slide[%d]: title=%q elements=%d", i+1, sl.Title, len(sl.Elements))
		}
		if chartCount == 0 || tableCount == 0 {
			t.Fatalf("expected embedded chart and tables in ODP 1MB, got charts=%d tables=%d", chartCount, tableCount)
		}
		svg := deck.RenderCoverSVG()
		if !strings.Contains(string(svg), "<svg") {
			t.Fatalf("expected valid SVG cover")
		}
	})
}

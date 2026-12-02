package presentation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"novelhub/pkg/deckdoc"
)

func TestPresentationParserWithRealFiles(t *testing.T) {
	parser := NewParser()

	pptxPath := filepath.Join("..", "..", "..", "sample_file", "sample-5.pptx")
	if _, err := os.Stat(pptxPath); err == nil {
		meta, err := parser.ParseMetadata(pptxPath)
		if err != nil {
			t.Fatalf("PPTX ParseMetadata: %v", err)
		}
		if meta.Title == "" {
			t.Errorf("expected PPTX title")
		}
		if meta.CoverType != "image/svg+xml" || !strings.Contains(string(meta.CoverData), "SLIDE DECK PREVIEW") || strings.Contains(string(meta.CoverData), "NovelHub DeckCraft Engine") {
			t.Errorf("expected DeckCraft SVG cover without watermark for sample-5.pptx, got type=%q", meta.CoverType)
		}
		if plain, err := parser.ExtractPlainTextChapters(pptxPath); err != nil || len(plain) == 0 {
			t.Errorf("ExtractPlainTextChapters: err=%v len=%d", err, len(plain))
		}

		spine, err := parser.ParseSpine(pptxPath)
		if err != nil || len(spine) == 0 {
			t.Fatalf("PPTX ParseSpine: %v (len %d)", err, len(spine))
		}

		slide1, err := parser.GetChapterContent(pptxPath, spine[0].ContentPath)
		if err != nil {
			t.Fatalf("PPTX GetChapterContent: %v", err)
		}
		if !strings.Contains(slide1, "<article") {
			t.Errorf("expected article in slide content, got: %s", slide1)
		}

		images, err := parser.ListImages(pptxPath)
		if err != nil {
			t.Fatalf("PPTX ListImages: %v", err)
		}
		if len(images) == 0 {
			t.Errorf("expected images in sample-5.pptx")
		}
	}

	odpPath := filepath.Join("..", "..", "..", "sample_file", "file_example_ODP_1MB.odp")
	if _, err := os.Stat(odpPath); err == nil {
		meta, err := parser.ParseMetadata(odpPath)
		if err != nil {
			t.Fatalf("ODP ParseMetadata: %v", err)
		}
		if meta.Title == "" {
			t.Errorf("expected ODP title")
		}

		spine, err := parser.ParseSpine(odpPath)
		if err != nil || len(spine) == 0 {
			t.Fatalf("ODP ParseSpine: %v (len %d)", err, len(spine))
		}

		content, err := parser.GetChapterContent(odpPath, spine[0].ContentPath)
		if err != nil {
			t.Fatalf("ODP GetChapterContent: %v", err)
		}
		if !strings.Contains(content, "<article") {
			t.Errorf("expected article in odp content, got: %s", content)
		}
	}

	pptPath := filepath.Join("..", "..", "..", "sample_file", "file_example_PPT_1MB.ppt")
	if _, err := os.Stat(pptPath); err == nil {
		meta, err := parser.ParseMetadata(pptPath)
		if err != nil {
			t.Fatalf("PPT ParseMetadata: %v", err)
		}
		if meta.Title == "" {
			t.Errorf("expected PPT title")
		}

		spine, err := parser.ParseSpine(pptPath)
		if err != nil || len(spine) == 0 {
			t.Fatalf("PPT ParseSpine: %v (len %d)", err, len(spine))
		}

		content, err := parser.GetChapterContent(pptPath, spine[0].ContentPath)
		if err != nil {
			t.Fatalf("PPT GetChapterContent: %v", err)
		}
		if !strings.Contains(content, "<article") {
			t.Errorf("expected article in ppt content, got: %s", content)
		}
	}
}

func TestPresentationMediaRendering(t *testing.T) {
	deck := deckdoc.NewDeck(deckdoc.FormatPPTX)
	deck.Slides = []deckdoc.Slide{{
		Number: 1,
		Title:  "Media Slide",
		Elements: []deckdoc.Element{
			{Kind: deckdoc.ElementMedia, MediaKind: "audio", AssetPath: "ppt/media/soundtrack.mp3"},
			{Kind: deckdoc.ElementMedia, MediaKind: "video", AssetPath: "ppt/media/clip.mp4"},
			{Kind: deckdoc.ElementPicture, MediaKind: "image", AssetPath: "ppt/media/chart.png", AltText: "Chart"},
		},
	}}
	out := deck.RenderSlideHTML(0, deckdoc.RenderOptions{ImagePrefix: "/assets/"})
	if !strings.Contains(out, "<audio controls") || !strings.Contains(out, "soundtrack.mp3") {
		t.Errorf("expected audio element, got: %s", out)
	}
	if !strings.Contains(out, "<video controls") || !strings.Contains(out, "clip.mp4") {
		t.Errorf("expected video element, got: %s", out)
	}
	if !strings.Contains(out, "<img src=") || !strings.Contains(out, "chart.png") {
		t.Errorf("expected image element, got: %s", out)
	}

	parser := NewParser()
	pptxPath := filepath.Join("..", "..", "..", "sample_file", "sample-5.pptx")
	if _, err := os.Stat(pptxPath); err == nil {
		imgs, _ := parser.ListImages(pptxPath)
		if len(imgs) > 0 {
			data, err := parser.GetAsset(pptxPath, imgs[0])
			if err != nil || len(data) == 0 {
				t.Errorf("GetAsset fast-path(%s) failed: err=%v len=%d", imgs[0], err, len(data))
			}
		}
	}
}

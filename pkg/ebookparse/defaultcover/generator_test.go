package defaultcover

import (
	"strings"
	"testing"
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

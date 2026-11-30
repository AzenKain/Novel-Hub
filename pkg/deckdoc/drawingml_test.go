package deckdoc

import (
	"strings"
	"testing"
)

func TestDrawingMLColorResolutionAndTransforms(t *testing.T) {
	theme := Theme{
		Colors:   defaultThemeColors(),
		ColorMap: defaultColorMap(),
	}
	theme.Colors["accent1"] = "#4472C4"
	theme.Colors["lt1"] = "#FFFFFF"
	theme.Colors["dk1"] = "#112233"

	// Basic schemeClr through colorMap bg1 -> lt1
	col, op := ResolveThemeColor("schemeClr", "bg1", "", theme, nil, nil)
	if col != "#FFFFFF" || op != 1 {
		t.Fatalf("bg1 got (%s, %v), want (#FFFFFF, 1)", col, op)
	}

	// lumMod + lumOff + alpha
	col2, op2 := ResolveThemeColor("schemeClr", "accent1", "", theme, nil, []ColorTransform{
		{Name: "lumMod", Value: 50000},
		{Name: "lumOff", Value: 20000},
		{Name: "alpha", Value: 60000},
	})
	if col2 == "" || col2 == "#4472C4" || op2 < 0.59 || op2 > 0.61 {
		t.Fatalf("accent1 modified got (%s, %v)", col2, op2)
	}

	// srgb + tint
	colT, _ := ResolveThemeColor("srgbClr", "0000FF", "", theme, nil, []ColorTransform{{Name: "tint", Value: 50000}})
	if colT == "#0000FF" || !strings.HasPrefix(colT, "#") {
		t.Fatalf("tinted blue unexpected: %s", colT)
	}

	// prstClr
	colP, _ := ResolveThemeColor("prstClr", "crimson", "", theme, nil, nil)
	if colP != "#DC143C" {
		t.Fatalf("crimson prstClr got %s, want #DC143C", colP)
	}
}

func TestPresetGeomAndGroupTransform(t *testing.T) {
	shapes := []string{"rect", "roundRect", "ellipse", "triangle", "diamond", "rightArrow", "star5", "cloud", "heart", "bentConnector3", "flowChartDecision"}
	for _, s := range shapes {
		d := PresetGeomSVGPath(s, 120, 80, nil)
		if !strings.HasPrefix(d, "M ") || len(d) < 6 {
			t.Errorf("PresetGeomSVGPath(%q) invalid: %q", s, d)
		}
	}

	x, y, w, h := composeGroupBox(100, 50, 200, 100, 1000, 2000, 400, 200, 1100, 2050, 100, 50)
	if x != 150 || y != 75 || w != 50 || h != 25 {
		t.Fatalf("composeGroupBox = (%.1f, %.1f, %.1f, %.1f), want (150, 75, 50, 25)", x, y, w, h)
	}

	if v, ok := ParseCSSLengthPt("2.54cm"); !ok || v < 71.9 || v > 72.1 {
		t.Fatalf("ParseCSSLengthPt(2.54cm) = (%v, %v), want 72pt", v, ok)
	}
}

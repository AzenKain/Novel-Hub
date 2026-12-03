package deckdoc

import (
	"fmt"
	"math"
	"strings"
)

func extraPresetGeomSVGPath(prst string, w, h float64, adj func(string, float64) float64) (string, bool) {
	m := math.Min(w, h)
	f := func(x, y float64) string {
		var buf [32]byte
		return string(appendPt(buf[:0], x, y))
	}

	switch prst {
	case "lineInv":
		return fmt.Sprintf("M 0 %.2f L %.2f 0", h, w), true

	case "decagon":
		return regularPolyPath(10, w, h, -math.Pi/2), true
	case "dodecagon":
		return regularPolyPath(12, w, h, 0), true

	case "nonIsoscelesTrapezoid":
		maxA := 50000.0 * w / math.Max(1e-9, m)
		v1 := clampRange(adj("adj1", 25000.0), 0, maxA)
		v2 := clampRange(adj("adj2", 25000.0), 0, maxA)
		d1, d2 := m*v1/100000.0, m*v2/100000.0
		return fmt.Sprintf("M %s L %s L %s L %s Z", f(d1, 0), f(w-d2, 0), f(w, h), f(0, h)), true

	case "diagStripe":
		d := clamp01(adj("adj", 50000.0)/100000.0) * m
		return fmt.Sprintf("M 0 0 L %s L 0 %s Z M %s L %s L %s L 0 %s Z",
			f(d, 0), f(0, d), f(w, 0), f(w, 0), f(w, d), f(d, h)), true

	case "cornerTabs":
		d := math.Min(math.Hypot(w, h)/20.0, m*0.5)
		return fmt.Sprintf("M 0 0 L %s L 0 %s Z M %s L %s L %s Z M %s L %s L %s Z M %s L %s L 0 %s Z",
			f(d, 0), f(0, d),
			f(w-d, 0), f(w, 0), f(w, d),
			f(w, h-d), f(w, h), f(w-d, h),
			f(0, h-d), f(d, h), f(0, h)), true

	case "squareTabs":
		d := math.Min(math.Hypot(w, h)/20.0, m*0.5)
		return fmt.Sprintf("M 0 0 L %s L %s L 0 %s Z M %s L %s L %s L %s Z M %s L %s L %s L %s Z M %s L %s L %s L 0 %s Z",
			f(d, 0), f(d, d), f(0, d),
			f(w-d, 0), f(w, 0), f(w, d), f(w-d, d),
			f(w-d, h-d), f(w, h-d), f(w, h), f(w-d, h),
			f(0, h-d), f(d, h-d), f(d, h), f(0, h)), true

	case "plaqueTabs":
		d := math.Min(math.Hypot(w, h)/20.0, m*0.5)
		if d <= 0 {
			return fmt.Sprintf("M 0 0 L %s L %s L %s Z", f(w, 0), f(w, h), f(0, h)), true
		}
		return fmt.Sprintf("M 0 0 L %s A %.2f %.2f 0 0 1 0 %.2f Z M %s L %s A %.2f %.2f 0 0 1 %s Z M %s L %s A %.2f %.2f 0 0 1 %s Z M %s L 0 %.2f A %.2f %.2f 0 0 1 %s Z",
			f(d, 0), d, d, d,
			f(w, 0), f(w, d), d, d, f(w-d, 0),
			f(w, h), f(w-d, h), d, d, f(w, h-d),
			f(0, h), h-d, d, d, f(d, h)), true

	case "gear9":
		return gearPolyPath(9, w, h, adj("adj1", 10000.0), adj("adj2", 1763.0)), true

	case "funnel":
		return fmt.Sprintf("M 0 0 L %s L %s L %s L %s L %s L %s Z",
			f(w, 0), f(w*0.65, h*0.48), f(w*0.65, h), f(w*0.35, h), f(w*0.35, h*0.48), f(0, 0)), true

	case "chartX":
		return fmt.Sprintf("M 0 0 L %s L %s L %s Z M 0 0 L %s M %s L 0 %s",
			f(w, 0), f(w, h), f(0, h), f(w, h), f(w, 0), f(0, h)), true
	case "chartStar":
		return fmt.Sprintf("M 0 0 L %s L %s L %s Z M 0 0 L %s M %s L 0 %s M %s L %s",
			f(w, 0), f(w, h), f(0, h), f(w, h), f(w, 0), f(0, h), f(w/2, 0), f(w/2, h)), true
	case "chartPlus":
		return fmt.Sprintf("M 0 0 L %s L %s L %s Z M %s L %s M 0 %s L %s",
			f(w, 0), f(w, h), f(0, h), f(w/2, 0), f(w/2, h), f(h/2, h/2), f(w, h/2)), true

	case "star7":
		return starPolyPath(7, w, h, clamp01(adj("adj", 34601.0)/50000.0)), true
	case "star10":
		return starPolyPath(10, w, h, clamp01(adj("adj", 42533.0)/50000.0)), true
	case "star12":
		return starPolyPath(12, w, h, clamp01(adj("adj", 37500.0)/50000.0)), true

	case "bentArrow":
		shaftW := m * clamp01(adj("adj1", 25000.0)/100000.0)
		headW := m * clamp01(adj("adj2", 25000.0)/100000.0)
		headH := math.Min(w*0.5, m*clamp01(adj("adj3", 25000.0)/100000.0))
		rBend := m * clampRange(adj("adj4", 43750.0), 0, 50000.0) / 100000.0
		yTop := math.Max(0, headW-shaftW*0.5)
		return fmt.Sprintf("M 0 %s L 0 %s Q 0 %s %s L %s L %s L %s L %s L %s L %s Q %s %s %s Z",
			f(0, h), f(0, yTop+rBend), f(0, yTop), f(rBend, yTop),
			f(w-headH, yTop), f(w-headH, 0), f(w, headW), f(w-headH, 2*headW), f(w-headH, yTop+shaftW),
			f(shaftW, yTop+shaftW), f(shaftW, yTop+shaftW), f(shaftW, h), f(shaftW, h)), true

	case "uturnArrow":
		shaftW := m * clamp01(adj("adj1", 25000.0)/100000.0)
		headHalf := m * clamp01(adj("adj2", 25000.0)/100000.0)
		headH := math.Min(h*0.5, m*clamp01(adj("adj3", 25000.0)/100000.0))
		yTurn := h * clampRange(adj("adj5", 75000.0), 40000.0, 95000.0) / 100000.0
		xR := w - headHalf
		return fmt.Sprintf("M 0 %.2f L 0 %.2f A %.2f %.2f 0 0 1 %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f A %.2f %.2f 0 0 0 %.2f %.2f L %.2f %.2f Z",
			h, h*0.45, w*0.45, h*0.45, xR+shaftW*0.5, h*0.45,
			xR+shaftW*0.5, yTurn-headH, w, yTurn-headH, xR, yTurn, xR-headHalf, yTurn-headH, xR-shaftW*0.5, yTurn-headH, xR-shaftW*0.5, h*0.45,
			math.Max(1, w*0.45-shaftW), math.Max(1, h*0.45-shaftW), shaftW, h*0.45, shaftW, h), true

	case "leftUpArrow":
		shaftW := m * clamp01(adj("adj1", 25000.0)/100000.0)
		headW := m * clamp01(adj("adj2", 25000.0)/100000.0)
		headL := m * clamp01(adj("adj3", 25000.0)/100000.0)
		cx := w - headW
		cy := h - headW
		return svgPolyPts(
			[2]float64{0, cy}, [2]float64{headL, cy - headW}, [2]float64{headL, cy - shaftW*0.5}, [2]float64{cx - shaftW*0.5, cy - shaftW*0.5},
			[2]float64{cx - shaftW*0.5, headL}, [2]float64{cx - headW, headL}, [2]float64{cx, 0}, [2]float64{w, headL},
			[2]float64{cx + shaftW*0.5, headL}, [2]float64{cx + shaftW*0.5, cy + shaftW*0.5}, [2]float64{headL, cy + shaftW*0.5}, [2]float64{headL, h},
		), true

	case "bentUpArrow":
		shaftW := m * clamp01(adj("adj1", 25000.0)/100000.0)
		headW := m * clamp01(adj("adj2", 25000.0)/100000.0)
		headL := m * clamp01(adj("adj3", 25000.0)/100000.0)
		cx := w - headW
		return svgPolyPts(
			[2]float64{0, h}, [2]float64{0, h - shaftW}, [2]float64{cx - shaftW*0.5, h - shaftW}, [2]float64{cx - shaftW*0.5, headL},
			[2]float64{cx - headW, headL}, [2]float64{cx, 0}, [2]float64{w, headL}, [2]float64{cx + shaftW*0.5, headL}, [2]float64{cx + shaftW*0.5, h},
		), true

	case "stripedRightArrow":
		headW := math.Min(w*0.7, m*clamp01(adj("adj2", 50000.0)/100000.0))
		shaftH := h * clamp01(adj("adj1", 50000.0)/100000.0)
		yT, yB := (h-shaftH)/2, (h+shaftH)/2
		x1, x2, x3, x4 := w*0.04, w*0.10, w*0.16, w*0.24
		return fmt.Sprintf("M 0 %.2f H %.2f V %.2f H 0 Z M %.2f %.2f H %.2f V %.2f H %.2f Z M %.2f %.2f L %s L %s L %s L %s L %s L %.2f %.2f Z",
			yT, x1, yB,
			x2, yT, x3, yB, x2,
			x4, yT, f(w-headW, yT), f(w-headW, 0), f(w, h/2), f(w-headW, h), f(w-headW, yB), x4, yB), true

	case "swooshArrow":
		tailW := h * clamp01(adj("adj1", 25000.0)/100000.0)
		headL := w * clamp01(adj("adj2", 16667.0)/100000.0)
		return fmt.Sprintf("M 0 %.2f Q %.2f %.2f %.2f %.2f L %.2f 0 L %.2f %.2f L %.2f %.2f L %.2f %.2f Q %.2f %.2f 0 %.2f Z",
			h, w*0.35, h*0.18, w-headL, h*0.2,
			w-headL, w, h*0.36, w-headL, h*0.72, w-headL, h*0.52,
			w*0.42, h*0.45+tailW*0.3, h), true

	case "curvedRightArrow", "curvedLeftArrow", "curvedUpArrow", "curvedDownArrow":
		return curvedArrowSVGPath(prst, w, h, adj("adj1", 25000.0), adj("adj2", 50000.0), adj("adj3", 25000.0)), true

	case "circularArrow", "leftCircularArrow", "leftRightCircularArrow":
		return circularArrowSVGPath(prst, w, h, adj("adj1", 12500.0), adj("adj2", 1142319.0), adj("adj3", 20457681.0), adj("adj4", 10800000.0), adj("adj5", 12500.0)), true

	case "ribbon":
		fold := h * clampRange(adj("adj1", 16667.0), 0, 33333.0) / 100000.0
		cw := w * clampRange(adj("adj2", 50000.0), 25000.0, 75000.0) / 100000.0
		x0, x1, ear := (w-cw)/2, (w+cw)/2, w/8
		return svgPolyPts([2]float64{0, 0}, [2]float64{x0 + ear*0.5, 0}, [2]float64{x0 + ear*0.5, h - fold}, [2]float64{0, h - fold}, [2]float64{ear, (h - fold) / 2}) + " " +
			svgPolyPts([2]float64{x1 - ear*0.5, 0}, [2]float64{w, 0}, [2]float64{w - ear, (h - fold) / 2}, [2]float64{w, h - fold}, [2]float64{x1 - ear*0.5, h - fold}) + " " +
			svgPolyPts([2]float64{x0, fold}, [2]float64{x1, fold}, [2]float64{x1, h}, [2]float64{x0, h}), true

	case "ribbon2":
		fold := h * clampRange(adj("adj1", 16667.0), 0, 33333.0) / 100000.0
		cw := w * clampRange(adj("adj2", 50000.0), 25000.0, 75000.0) / 100000.0
		x0, x1, ear := (w-cw)/2, (w+cw)/2, w/8
		return svgPolyPts([2]float64{0, fold}, [2]float64{x0 + ear*0.5, fold}, [2]float64{x0 + ear*0.5, h}, [2]float64{0, h}, [2]float64{ear, (fold + h) / 2}) + " " +
			svgPolyPts([2]float64{x1 - ear*0.5, fold}, [2]float64{w, fold}, [2]float64{w - ear, (fold + h) / 2}, [2]float64{w, h}, [2]float64{x1 - ear*0.5, h}) + " " +
			svgPolyPts([2]float64{x0, 0}, [2]float64{x1, 0}, [2]float64{x1, h - fold}, [2]float64{x0, h - fold}), true

	case "ellipseRibbon", "ellipseRibbon2":
		cy := h * 0.25
		if prst == "ellipseRibbon2" {
			cy = h * 0.75
		}
		return fmt.Sprintf("M 0 %.2f Q %.2f %.2f %.2f %.2f L %.2f %.2f Q %.2f %.2f %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Z",
			h*0.3, w*0.5, cy, w, h*0.3, w*0.88, h*0.8, w*0.5, cy+h*0.45, w*0.12, h*0.8,
			0.0, h*0.7, w*0.1, h*0.5, 0.0, h*0.3), true

	case "leftRightRibbon":
		r1 := w * clampRange(adj("adj1", 50000.0), 20000.0, 80000.0) / 100000.0
		return fmt.Sprintf("M 0 %.2f L %.2f 0 V %.2f H %.2f V %.2f L %.2f %.2f Z",
			h*0.3, r1*0.35, h*0.85, w-r1*0.35, h, w*0.5, h*0.7), true

	case "verticalScroll":
		r := math.Min(m*clampRange(adj("adj", 12500.0), 0, 25000.0)/100000.0/2, m*0.12)
		if r < 2 {
			r = m * 0.08
		}
		return fmt.Sprintf("M %.2f %.2f H %.2f V %.2f H %.2f Z M 0 %.2f A %.2f %.2f 0 1 0 %.2f %.2f",
			r, r*2, w-r, h-r, r, r, w*0.5, r, w, r), true

	case "horizontalScroll":
		r := math.Min(m*clampRange(adj("adj", 12500.0), 0, 25000.0)/100000.0/2, m*0.12)
		if r < 2 {
			r = m * 0.08
		}
		return fmt.Sprintf("M %.2f %.2f H %.2f V %.2f H %.2f Z M %.2f 0 A %.2f %.2f 0 1 0 %.2f %.2f",
			r*2, r, w-r, h-r, r*2, r, r, h*0.5, r, h), true

	case "flowChartAlternateProcess":
		return PresetGeomSVGPath("roundRect", w, h, map[string]float64{"adj": 16667.0}), true
	case "flowChartMultidocument":
		return fmt.Sprintf("M 0 %.2f H %.2f V %.2f Q %.2f %.2f %.2f %.2f T 0 %.2f Z M %.2f %.2f H %.2f V %.2f M %.2f 0 H %.2f V %.2f",
			h*0.16, w*0.84, h*0.85, w*0.63, h*0.72, w*0.42, h*0.88, h*0.88,
			w*0.08, h*0.08, w*0.92, h*0.76,
			w*0.16, w, h*0.68), true
	case "flowChartManualInput":
		return fmt.Sprintf("M 0 %s L %s L %s L 0 %s Z", f(0, h*0.2), f(w, 0), f(w, h), f(0, h)), true
	case "flowChartManualOperation":
		return fmt.Sprintf("M 0 0 L %s L %s L %s Z", f(w, 0), f(w*0.8, h), f(w*0.2, h)), true
	case "flowChartOffpageConnector":
		return fmt.Sprintf("M 0 0 H %s V %s L %s L 0 %s Z", f(w, 0), f(w, h*0.8), f(w/2, h), f(0, h*0.8)), true
	case "flowChartPunchedCard":
		d := m * 0.2
		return fmt.Sprintf("M %s L %s L %s L 0 %s L 0 %s Z", f(d, 0), f(w, 0), f(w, h), f(0, h), f(0, d)), true
	case "flowChartPunchedTape":
		return fmt.Sprintf("M 0 %.2f Q %.2f %.2f %.2f %.2f T %.2f %.2f L %.2f %.2f Q %.2f %.2f %.2f %.2f T 0 %.2f Z",
			h*0.1, w*0.25, h*0.2, w*0.5, h*0.1, w, h*0.1,
			w, h*0.9, w*0.75, h*0.8, w*0.5, h*0.9, h*0.9), true
	case "flowChartCollate":
		return fmt.Sprintf("M 0 0 L %s L 0 %s L %s Z", f(w, 0), f(0, h), f(w, h)), true
	case "flowChartSort":
		return fmt.Sprintf("M %s L %s L %s L %s Z M 0 %s L %s", f(w/2, 0), f(w, h/2), f(w/2, h), f(0, h/2), f(0, h/2), f(w, h/2)), true
	case "flowChartExtract":
		return fmt.Sprintf("M %s L %s L 0 %s Z", f(w/2, 0), f(w, h), f(0, h)), true
	case "flowChartMerge":
		return fmt.Sprintf("M 0 0 L %s L %s Z", f(w, 0), f(w/2, h)), true
	case "flowChartOnlineStorage":
		rx := w / 6
		return fmt.Sprintf("M %s 0 H %s A %.2f %.2f 0 0 0 %s H %s A %.2f %.2f 0 0 1 %s 0 Z",
			f(rx, 0), f(w, 0), rx, h/2, f(w, h), f(rx, h), rx, h/2, f(rx, 0)), true
	case "flowChartOfflineStorage":
		return fmt.Sprintf("M 0 0 L %s L %s Z M %s L %s", f(w, 0), f(w/2, h), f(w*0.4, h*0.8), f(w*0.6, h*0.8)), true
	case "flowChartMagneticTape":
		rx, ry := w/2, h/2
		return fmt.Sprintf("M %.2f 0 A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 0 %.2f 0 Z M %.2f %.2f H %.2f",
			rx, rx, ry, rx, h, rx, ry, rx, rx, h, w), true
	case "flowChartMagneticDisk":
		ry := h * 0.16
		return fmt.Sprintf("M 0 %.2f A %.2f %.2f 0 0 1 %.2f %.2f V %.2f A %.2f %.2f 0 0 1 0 %.2f Z M 0 %.2f A %.2f %.2f 0 0 0 %.2f %.2f",
			ry, w/2, ry, w, ry, h-ry, w/2, ry, h-ry, ry, w/2, ry, w, ry), true
	case "flowChartMagneticDrum":
		rx := w * 0.16
		return fmt.Sprintf("M %.2f 0 H %.2f A %.2f %.2f 0 0 1 %.2f %.2f H %.2f A %.2f %.2f 0 0 1 %.2f 0 Z",
			rx, w-rx, rx, h/2, w-rx, h, rx, rx, h/2, rx), true
	case "flowChartDisplay":
		rx := w / 6
		return fmt.Sprintf("M %s H %s A %.2f %.2f 0 0 1 %s H %s L 0 %s Z",
			f(rx, 0), f(w-rx, 0), rx, h/2, f(w-rx, h), f(rx, h), f(0, h/2)), true

	case "cloudCallout":
		cx, cy := w/2, h/2
		tipX := cx + w*adj("adj1", -20833.0)/100000.0
		tipY := cy + h*adj("adj2", 62500.0)/100000.0
		cloudPath := PresetGeomSVGPath("cloud", w, h, nil)
		return fmt.Sprintf("%s M %.2f %.2f m -%.2f 0 a %.2f %.2f 0 1 0 %.2f 0 a %.2f %.2f 0 1 0 -%.2f 0",
			cloudPath, tipX, tipY, m*0.04, m*0.04, m*0.04, m*0.08, m*0.04, m*0.04, m*0.08), true

	case "callout1", "callout2", "callout3",
		"accentCallout1", "accentCallout2", "accentCallout3",
		"borderCallout1", "borderCallout2", "borderCallout3",
		"accentBorderCallout1", "accentBorderCallout2", "accentBorderCallout3":
		return lineCalloutSVGPath(prst, w, h, adj), true

	case "actionButtonBackPrevious", "actionButtonForwardNext",
		"actionButtonBeginning", "actionButtonEnd",
		"actionButtonHome", "actionButtonInformation",
		"actionButtonReturn", "actionButtonMovie",
		"actionButtonDocument", "actionButtonSound",
		"actionButtonHelp", "actionButtonBlank":
		return actionButtonSVGPath(prst, w, h), true
	}
	return "", false
}

func svgPolyPts(pts ...[2]float64) string {
	var sb strings.Builder
	for i, pt := range pts {
		if i == 0 {
			fmt.Fprintf(&sb, "M %.2f %.2f", pt[0], pt[1])
		} else {
			fmt.Fprintf(&sb, " L %.2f %.2f", pt[0], pt[1])
		}
	}
	sb.WriteString(" Z")
	return sb.String()
}

func gearPolyPath(teeth int, w, h, a0, a1 float64) string {
	cx, cy := w/2, h/2
	rx, ry := w/2, h/2
	depth := clampRange(a0, 0, 35000.0) / 100000.0
	innerR := math.Max(0.4, 1.0-depth*1.8)
	_ = a1
	var sb strings.Builder
	steps := teeth * 4
	for i := 0; i < steps; i++ {
		ang := -math.Pi/2 + 2*math.Pi*float64(i)/float64(steps)
		rScale := innerR
		if i%4 == 0 || i%4 == 1 {
			rScale = 1.0
		}
		x := cx + rx*rScale*math.Cos(ang)
		y := cy + ry*rScale*math.Sin(ang)
		if i == 0 {
			fmt.Fprintf(&sb, "M %.2f %.2f", x, y)
		} else {
			fmt.Fprintf(&sb, " L %.2f %.2f", x, y)
		}
	}
	sb.WriteString(" Z")
	return sb.String()
}

func curvedArrowSVGPath(prst string, w, h, a0, a1, a2 float64) string {
	th := h * clampRange(a0, 5000.0, 45000.0) / 100000.0
	hw := h * clampRange(a1, 10000.0, 75000.0) / 100000.0
	_ = a2
	switch prst {
	case "curvedLeftArrow":
		return fmt.Sprintf("M %.2f 0 Q %.2f %.2f %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Q %.2f %.2f %.2f 0 Z",
			w*0.8, w*0.1, h*0.15, w*0.25, h*0.75,
			w*0.25, h-hw, w*0.55, h*0.82, w*0.25, h, w*0.25, h-th,
			w*0.35, h*0.25, w*0.8)
	case "curvedUpArrow":
		return fmt.Sprintf("M 0 %.2f Q %.2f %.2f %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Q %.2f %.2f 0 %.2f Z",
			h*0.8, w*0.15, h*0.1, w*0.75, h*0.25,
			w-hw, h*0.25, w*0.82, h*0.55, w, h*0.25, w-th, h*0.25,
			w*0.25, h*0.35, h*0.8)
	case "curvedDownArrow":
		return fmt.Sprintf("M 0 %.2f Q %.2f %.2f %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Q %.2f %.2f 0 %.2f Z",
			h*0.2, w*0.15, h*0.9, w*0.75, h*0.75,
			w-hw, h*0.75, w*0.82, h*0.45, w, h*0.75, w-th, h*0.75,
			w*0.25, h*0.65, h*0.2)
	default: // curvedRightArrow
		return fmt.Sprintf("M %.2f 0 Q %.2f %.2f %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Q %.2f %.2f %.2f 0 Z",
			w*0.2, w*0.9, h*0.15, w*0.75, h*0.75,
			w*0.75, h-hw, w*0.45, h*0.82, w*0.75, h, w*0.75, h-th,
			w*0.65, h*0.25, w*0.2)
	}
}

func circularArrowSVGPath(prst string, w, h, a0, a1, a2, a3, a4 float64) string {
	_ = a1
	m := math.Min(w, h)
	hw := m * clampRange(a4, 2000.0, 25000.0) / 100000.0
	th := m * clampRange(a0, 2000.0, 25000.0) / 100000.0
	if hw < th*0.5 {
		hw = th
	}
	rx := math.Max(th*0.5, w*0.5-hw)
	ry := math.Max(th*0.5, h*0.5-hw)
	st := (a3 / 60000.0) * math.Pi / 180.0
	en := (a2 / 60000.0) * math.Pi / 180.0
	if prst == "leftCircularArrow" {
		st, en = en, st
	}
	cx, cy := w*0.5, h*0.5
	orx, ory := rx+th*0.5, ry+th*0.5
	irx, iry := math.Max(1, rx-th*0.5), math.Max(1, ry-th*0.5)
	ox0, oy0 := cx+orx*math.Cos(st), cy+ory*math.Sin(st)
	ox1, oy1 := cx+orx*math.Cos(en), cy+ory*math.Sin(en)
	ix1, iy1 := cx+irx*math.Cos(en), cy+iry*math.Sin(en)
	ix0, iy0 := cx+irx*math.Cos(st), cy+iry*math.Sin(st)
	tx, ty := cx+(rx+hw*0.8)*math.Cos(en+0.25), cy+(ry+hw*0.8)*math.Sin(en+0.25)
	if prst == "leftCircularArrow" || prst == "leftRightCircularArrow" {
		tx, ty = cx+rx*math.Cos(en), cy+ry*math.Sin(en)
	}
	return fmt.Sprintf("M %.2f %.2f A %.2f %.2f 0 1 1 %.2f %.2f L %.2f %.2f L %.2f %.2f A %.2f %.2f 0 1 0 %.2f %.2f Z",
		ox0, oy0, orx, ory, ox1, oy1, tx, ty, ix1, iy1, irx, iry, ix0, iy0)
}

func lineCalloutSVGPath(prst string, w, h float64, adj func(string, float64) float64) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "M 0 0 L %.2f 0 L %.2f %.2f L 0 %.2f Z", w, w, h, h)
	y1 := h * adj("adj1", 18750.0) / 100000.0
	x1 := w * adj("adj2", -8333.0) / 100000.0
	y2 := h * adj("adj3", 112500.0) / 100000.0
	x2 := w * adj("adj4", -38333.0) / 100000.0
	switch {
	case strings.HasSuffix(prst, "2"):
		y3 := h * adj("adj5", 112500.0) / 100000.0
		x3 := w * adj("adj6", -46667.0) / 100000.0
		fmt.Fprintf(&sb, " M %.2f %.2f L %.2f %.2f L %.2f %.2f", x1, y1, x2, y2, x3, y3)
	case strings.HasSuffix(prst, "3"):
		y3 := h * adj("adj5", 100000.0) / 100000.0
		x3 := w * adj("adj6", -16667.0) / 100000.0
		y4 := h * adj("adj7", 112963.0) / 100000.0
		x4 := w * adj("adj8", -8333.0) / 100000.0
		fmt.Fprintf(&sb, " M %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f", x1, y1, x2, y2, x3, y3, x4, y4)
	default:
		fmt.Fprintf(&sb, " M %.2f %.2f L %.2f %.2f", x1, y1, x2, y2)
	}
	if strings.HasPrefix(prst, "accent") {
		accX := 0.0
		if x1 > w*0.5 {
			accX = w
		}
		fmt.Fprintf(&sb, " M %.2f 0 L %.2f %.2f", accX, accX, h)
	}
	return sb.String()
}

func actionButtonSVGPath(prst string, w, h float64) string {
	cx, cy := w/2, h/2
	s := math.Min(w, h) * 0.3
	box := fmt.Sprintf("M 0 0 L %.2f 0 L %.2f %.2f L 0 %.2f Z", w, w, h, h)
	switch prst {
	case "actionButtonBackPrevious":
		return fmt.Sprintf("%s M %.2f %.2f L %.2f %.2f L %.2f %.2f Z", box, cx+s, cy-s, cx+s, cy+s, cx-s, cy)
	case "actionButtonForwardNext":
		return fmt.Sprintf("%s M %.2f %.2f L %.2f %.2f L %.2f %.2f Z", box, cx-s, cy-s, cx-s, cy+s, cx+s, cy)
	case "actionButtonBeginning":
		return fmt.Sprintf("%s M %.2f %.2f L %.2f %.2f L %.2f %.2f Z M %.2f %.2f H %.2f V %.2f H %.2f Z",
			box, cx+s, cy-s, cx+s, cy+s, cx-s*0.6, cy, cx-s, cy-s, cx-s*0.7, cy+s, cx-s)
	case "actionButtonEnd":
		return fmt.Sprintf("%s M %.2f %.2f L %.2f %.2f L %.2f %.2f Z M %.2f %.2f H %.2f V %.2f H %.2f Z",
			box, cx-s, cy-s, cx-s, cy+s, cx+s*0.6, cy, cx+s*0.7, cy-s, cx+s, cy+s, cx+s*0.7)
	case "actionButtonHome":
		return fmt.Sprintf("%s M %.2f %.2f L %.2f %.2f H %.2f V %.2f H %.2f V %.2f H %.2f Z",
			box, cx, cy-s, cx+s, cy, cx+s*0.7, cy+s, cx-s*0.7, cy, cx-s)
	case "actionButtonInformation", "actionButtonHelp":
		return fmt.Sprintf("%s M %.2f %.2f A %.2f %.2f 0 1 0 %.2f %.2f A %.2f %.2f 0 1 0 %.2f %.2f Z",
			box, cx+s, cy, s, s, cx-s, cy, s, s, cx+s, cy)
	case "actionButtonReturn":
		return fmt.Sprintf("%s M %.2f %.2f V %.2f Q %.2f %.2f %.2f %.2f H %.2f V %.2f L %.2f %.2f L %.2f %.2f V %.2f H %.2f V %.2f Z",
			box, cx+s, cy-s*0.6, cy+s*0.2, cx+s, cy+s*0.8, cx+s*0.4, cy+s*0.8,
			cx-s*0.5, cy+s*0.4, cx-s, cy+s*0.9, cx-s*0.5, cy+s*1.2,
			cy+s, cx+s*0.6, cy-s*0.6)
	case "actionButtonMovie":
		return fmt.Sprintf("%s M %.2f %.2f H %.2f V %.2f H %.2f Z M %.2f %.2f L %.2f %.2f V %.2f Z",
			box, cx-s, cy-s*0.6, cx+s*0.4, cy+s*0.6, cx-s, cx+s*0.4, cy, cx+s, cy-s*0.5, cy+s*0.5)
	case "actionButtonDocument":
		return fmt.Sprintf("%s M %.2f %.2f H %.2f L %.2f %.2f V %.2f H %.2f Z",
			box, cx-s*0.7, cy-s, cx+s*0.3, cx+s*0.7, cy-s*0.6, cy+s, cx-s*0.7)
	case "actionButtonSound":
		return fmt.Sprintf("%s M %.2f %.2f H %.2f L %.2f %.2f V %.2f L %.2f %.2f H %.2f Z",
			box, cx-s, cy-s*0.35, cx-s*0.5, cx, cy-s, cy+s, cx-s*0.5, cy+s*0.35, cx-s)
	default: // actionButtonBlank
		return box
	}
}

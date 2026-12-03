package deckdoc

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"io"
	"math"
	"path"
	"strconv"
	"strings"
)

const maxChartExLevels = 8

type chartExData struct {
	categories []string
	levels     [][]string
	numbers    map[string][]float64
}

// parseChartExXML parses Office 2016+ DrawingML ChartEx (`cx:chartSpace`) parts:
// waterfall, funnel, treemap, sunburst, histogram, pareto, boxWhisker, regionMap.
func parseChartExXML(raw []byte) *Chart {
	dec := xml.NewDecoder(bytes.NewReader(raw))

	datas := make(map[string]*chartExData)
	var curData *chartExData
	var curDataID string
	inStrDim, inNumDim := false, false
	curDimType := ""
	lvlIdx := -1
	inPt := false
	curPtIdx := -1
	var ptText strings.Builder
	var lvlVals []string

	inChart := false
	inPlotAreaRegion := false
	inTitle := false
	inSeries := false
	inTx := false
	inLayoutPr := false
	inSubtotals := false
	readTitleT := false
	readSerTx := false

	chart := &Chart{}
	var curSer *ChartSeries
	var curLayoutID string
	var curDataRef string
	var curHidden bool
	var curShowLabels *bool
	budget := MaxChartPoints

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			nm := t.Name.Local
			switch nm {
			case "chartSpace":
			case "data":
				if !inChart {
					curDataID = xAttr(t.Attr, "id")
					if curDataID == "" {
						curDataID = "0"
					}
					curData = &chartExData{numbers: make(map[string][]float64)}
					datas[curDataID] = curData
				}
			case "strDim":
				if curData != nil {
					inStrDim = true
					curDimType = xAttr(t.Attr, "type")
					lvlIdx = -1
				}
			case "numDim":
				if curData != nil {
					inNumDim = true
					curDimType = xAttr(t.Attr, "type")
					lvlIdx = -1
				}
			case "lvl":
				if inStrDim || inNumDim {
					lvlIdx++
					lvlVals = lvlVals[:0]
				}
			case "pt":
				if (inStrDim || inNumDim) && lvlIdx >= 0 && lvlIdx <= maxChartExLevels && budget > 0 {
					inPt = true
					curPtIdx = len(lvlVals)
					if idxVal, ok := xAttrInt(t.Attr, "idx"); ok && idxVal >= 0 && idxVal < MaxChartPoints {
						curPtIdx = int(idxVal)
					}
					ptText.Reset()
				}
			case "chart":
				inChart = true
			case "title":
				if inChart && !inPlotAreaRegion {
					inTitle = true
				} else {
					skipXMLElement(dec)
				}
			case "legend":
				if inChart {
					chart.ShowLegend = true
				}
				skipXMLElement(dec)
			case "plotAreaRegion":
				inPlotAreaRegion = true
			case "series":
				if inPlotAreaRegion && len(chart.Series) < 1000 {
					inSeries = true
					curLayoutID = xAttr(t.Attr, "layoutId")
					if h, ok := xAttrBool(t.Attr, "hidden"); ok {
						curHidden = h
					} else {
						curHidden = false
					}
					curSer = &ChartSeries{}
					curDataRef = "0"
					curShowLabels = nil
				}
			case "dataId":
				if inSeries {
					if v := xAttr(t.Attr, "val"); v != "" {
						curDataRef = v
					}
				}
			case "tx":
				if inSeries {
					inTx = true
				}
			case "v", "t":
				if inTitle {
					readTitleT = true
					ptText.Reset()
				} else if inSeries && inTx {
					readSerTx = true
					ptText.Reset()
				}
			case "layoutPr":
				if inSeries {
					inLayoutPr = true
				}
			case "statistics":
				if inLayoutPr && xAttr(t.Attr, "quartileMethod") == "inclusive" {
					chart.InclusiveQuartiles = true
				}
			case "binCount":
				if inLayoutPr {
					if bc, ok := xAttrInt(t.Attr, "val"); ok && bc > 0 {
						chart.BinCount = int(bc)
					}
				}
			case "binSize":
				if inLayoutPr {
					if bs, err := strconv.ParseFloat(xAttr(t.Attr, "val"), 64); err == nil && !math.IsNaN(bs) && !math.IsInf(bs, 0) && bs > 0 {
						chart.BinSize = bs
					}
				}
			case "subtotals":
				if inLayoutPr {
					inSubtotals = true
				}
			case "idx":
				if inSubtotals {
					if idxVal, ok := xAttrInt(t.Attr, "val"); ok && idxVal >= 0 && idxVal < MaxChartPoints {
						chart.Subtotals = append(chart.Subtotals, int(idxVal))
					}
				}
			case "dataLabels":
				if inSeries {
					h, ok := xAttrBool(t.Attr, "hidden")
					show := !ok || !h
					curShowLabels = &show
				}
			}
		case xml.CharData:
			if inPt || readTitleT || readSerTx {
				ptText.Write(t)
			}
		case xml.EndElement:
			nm := t.Name.Local
			switch nm {
			case "data":
				curData = nil
			case "strDim":
				inStrDim = false
			case "numDim":
				inNumDim = false
			case "pt":
				if inPt && budget > 0 && curPtIdx >= 0 && curPtIdx < MaxChartPoints {
					for len(lvlVals) <= curPtIdx {
						lvlVals = append(lvlVals, "")
					}
					lvlVals[curPtIdx] = strings.TrimSpace(ptText.String())
					budget--
				}
				inPt = false
			case "lvl":
				if curData != nil && lvlIdx >= 0 {
					copied := append([]string(nil), lvlVals...)
					if inStrDim || (inNumDim && curDimType == "cat") {
						if lvlIdx == 0 && (curDimType == "cat" || len(curData.categories) == 0) {
							curData.categories = copied
						} else if lvlIdx > 0 && len(curData.levels) < maxChartExLevels {
							curData.levels = append(curData.levels, copied)
						}
					} else if inNumDim {
						nums := make([]float64, len(copied))
						for i, s := range copied {
							if v, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
								nums[i] = v
							}
						}
						key := curDimType
						if key == "" {
							key = "val"
						}
						curData.numbers[key] = nums
					}
				}
			case "v", "t":
				if readTitleT {
					readTitleT = false
					if txt := strings.TrimSpace(ptText.String()); txt != "" {
						if chart.Title != "" {
							chart.Title += " " + txt
						} else {
							chart.Title = txt
						}
					}
				}
				if readSerTx {
					readSerTx = false
					if curSer != nil {
						curSer.Name = strings.TrimSpace(ptText.String())
					}
				}
			case "title":
				inTitle = false
			case "tx":
				inTx = false
			case "subtotals":
				inSubtotals = false
			case "layoutPr":
				inLayoutPr = false
			case "series":
				if inSeries && curSer != nil {
					if curLayoutID == "paretoLine" {
						chart.ChartType = "pareto"
					} else if !curHidden {
						if ct := mapChartExLayout(curLayoutID); ct != "" {
							if chart.ChartType != "pareto" {
								chart.ChartType = ct
							}
							if d := datas[curDataRef]; d != nil {
								if len(chart.Categories) == 0 && (len(d.categories) > 0 || len(d.levels) > 0) {
									chart.Categories = append([]string(nil), d.categories...)
									chart.CategoryLevels = append([][]string(nil), d.levels...)
								}
								for _, key := range []string{"val", "size", "colorVal"} {
									if vals, ok := d.numbers[key]; ok {
										curSer.Values = append([]float64(nil), vals...)
										break
									}
								}
								if len(curSer.Values) == 0 {
									for _, vals := range d.numbers {
										curSer.Values = append([]float64(nil), vals...)
										break
									}
								}
							}
							_ = curShowLabels
							chart.Series = append(chart.Series, *curSer)
						}
					}
				}
				inSeries = false
				curSer = nil
			case "plotAreaRegion":
				inPlotAreaRegion = false
			case "chart":
				inChart = false
			}
		}
	}

	if chart.ChartType == "" {
		return nil
	}
	return chart
}

func mapChartExLayout(layoutID string) string {
	switch layoutID {
	case "waterfall":
		return "waterfall"
	case "funnel":
		return "funnel"
	case "treemap":
		return "treemap"
	case "sunburst":
		return "sunburst"
	case "clusteredColumn":
		return "histogram"
	case "boxWhisker":
		return "boxWhisker"
	case "regionMap":
		return "regionMap"
	default:
		return ""
	}
}

func isMetafileOrPictureExt(p string) bool {
	if ClassifyMediaExt(p) == "image" {
		return true
	}
	switch strings.ToLower(path.Ext(p)) {
	case ".emf", ".wmf", ".emz", ".wmz", ".pict", ".pct":
		return true
	default:
		return false
	}
}

// decompressMetafileIfGzip inflates OOXML compressed metafiles (.emz -> .emf, .wmz -> .wmf)
// safely bounded by MaxAssetSize.
func decompressMetafileIfGzip(assetPath string, raw []byte) (string, []byte) {
	low := strings.ToLower(path.Ext(assetPath))
	if low != ".emz" && low != ".wmz" {
		return assetPath, raw
	}
	if len(raw) < 2 || raw[0] != 0x1F || raw[1] != 0x8B {
		return assetPath, raw
	}
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return assetPath, raw
	}
	defer gz.Close()
	inflated, err := io.ReadAll(io.LimitReader(gz, MaxAssetSize+1))
	if err != nil || len(inflated) == 0 || int64(len(inflated)) > MaxAssetSize {
		return assetPath, raw
	}
	targetExt := ".emf"
	if low == ".wmz" {
		targetExt = ".wmf"
	}
	return strings.TrimSuffix(assetPath, path.Ext(assetPath)) + targetExt, inflated
}

// parseVMLDrawingImages extracts VML shape-id -> image target mappings from a VML drawing part
// (used as fallback preview images for legacy OLE objects <p:oleObj spid="..."/>).
func parseVMLDrawingImages(files map[string]*zip.File, vmlPath string) map[string]string {
	raw, ok := readZipEntry(files, vmlPath)
	if !ok {
		return nil
	}
	rels := parseRelsFile(files, vmlPath)
	out := make(map[string]string)
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var curID, curSpID string
	shapeDepth := 0
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "shape", "rect", "oval", "roundrect":
				if shapeDepth == 0 {
					curID = xAttr(t.Attr, "id")
					curSpID = xAttr(t.Attr, "spid")
				}
				shapeDepth++
			case "imagedata":
				rid := xAttr(t.Attr, "id")
				if rid == "" {
					rid = xAttr(t.Attr, "relid")
				}
				if rid != "" {
					if rel, rok := rels[rid]; rok && !strings.EqualFold(rel.TargetMode, "External") {
						if curID != "" {
							out[curID] = rel.Target
						}
						if curSpID != "" {
							out[curSpID] = rel.Target
						}
					}
				}
				skipXMLElement(dec)
			default:
				if shapeDepth > 0 {
					shapeDepth++
				}
			}
		case xml.EndElement:
			if shapeDepth > 0 {
				shapeDepth--
				if shapeDepth == 0 {
					curID = ""
					curSpID = ""
				}
			}
		}
	}
	return out
}

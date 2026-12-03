package deckdoc

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"strings"

	"github.com/richardlehane/mscfb"
)

// ParsePPTBytes parses a legacy MS-PPT 97-2003 binary file (.ppt, .pot, .pps).
func ParsePPTBytes(data []byte) (*Deck, error) {
	if int64(len(data)) > MaxFileBytes {
		return nil, fmt.Errorf("ppt size %d exceeds maximum (%d)", len(data), MaxFileBytes)
	}
	if len(data) < 8 || !bytes.Equal(data[:8], []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}) {
		return nil, fmt.Errorf("invalid MS-PPT OLE2 header")
	}
	streams, err := readPPTStreams(data)
	if err != nil {
		return nil, err
	}
	if _, enc := streams["EncryptedPackage"]; enc {
		return nil, fmt.Errorf("encrypted PowerPoint file is not supported")
	}

	ppDoc, ok := streams["PowerPoint Document"]
	if !ok || len(ppDoc) < 8 {
		return nil, fmt.Errorf("missing PowerPoint Document stream")
	}
	if isPPT95DocumentStream(ppDoc) {
		return parsePPT95Stream(ppDoc, streams)
	}

	deck := NewDeck(FormatPPT)
	if summary, ok := streams["\x05SummaryInformation"]; ok {
		parseOLESummaryMeta(summary, &deck.Metadata)
	}

	// 1. Check Current User stream & build PersistPtr directory (reject encrypted streams)
	persistMap := make(map[uint32]uint32)
	var docPersistID uint32
	var isEncrypted bool

	if curUser, ok := streams["Current User"]; ok && len(curUser) >= 24 {
		offToCurrentEdit := uint32(0)
		iterPPTRecords(curUser, func(h pptRecHeader) bool {
			if h.recType == pptRecCurrentUserAtom && len(h.payload) >= 16 {
				hdrTok := binary.LittleEndian.Uint32(h.payload[4:8])
				if hdrTok == 0xF3D1C4DF {
					isEncrypted = true
					return false
				}
				offToCurrentEdit = binary.LittleEndian.Uint32(h.payload[8:12])
				return false
			}
			return true
		})
		if isEncrypted {
			return nil, fmt.Errorf("encrypted MS-PPT document is not supported")
		}

		if offToCurrentEdit > 0 && int(offToCurrentEdit) < len(ppDoc) {
			var ueEnc bool
			docPersistID, ueEnc = walkPPTUserEditChain(ppDoc, offToCurrentEdit, persistMap)
			if ueEnc {
				return nil, fmt.Errorf("encrypted MS-PPT document is not supported")
			}
		}
	}

	// 2. Locate DocumentContainer (0x03E8) & check CRYPT_SESSION (0x2F14)
	var docPayload []byte
	iterPPTRecords(ppDoc, func(h pptRecHeader) bool {
		if h.recType == pptRecCryptSession {
			isEncrypted = true
			return false
		}
		if docPayload == nil && docPersistID == 0 && h.recType == pptRecDocumentContainer {
			docPayload = h.payload
		}
		return true
	})
	if isEncrypted {
		return nil, fmt.Errorf("encrypted MS-PPT document is not supported")
	}
	if docPersistID > 0 {
		if off, found := persistMap[docPersistID]; found && int(off) < len(ppDoc) {
			if h, ok := readPPTHeader(ppDoc, int(off)); ok && h.recType == pptRecDocumentContainer {
				docPayload = h.payload
			}
		}
	}
	if docPayload == nil {
		iterPPTRecords(ppDoc, func(h pptRecHeader) bool {
			if h.recType == pptRecDocumentContainer {
				docPayload = h.payload
				return false
			}
			return true
		})
	}

	// 3. Extract Picture BLIPs via DggContainer -> BStoreContainer -> FBSE when present, else Pictures stream
	picStream := streams["Pictures"]
	picAssets := extractPPTStreamAssets(docPayload, picStream)
	for _, a := range picAssets {
		deck.AddAsset(a)
	}

	// 4. Parse DocumentContainer: DocumentAtom, Environment (fonts/txMasters), SlideListWithText
	defaultScheme := [8]string{"#FFFFFF", "#000000", "#808080", "#000000", "#BBE0E3", "#333399", "#009999", "#99CC00"}

	type slideRefEntry struct {
		persistID     uint32
		slideID       uint32
		outlineBlocks []pptOutlineBlock
		inlineTexts   []string
	}
	type docContainerRef struct {
		persistID uint32
		slideID   uint32
	}
	var fonts []string
	txMasters := make(map[uint16]*TextLevelProps)
	var masterRefs []docContainerRef
	var slideRefs []slideRefEntry
	var noteRefs []docContainerRef

	if docPayload != nil {
		iterPPTRecords(docPayload, func(h pptRecHeader) bool {
			switch h.recType {
			case pptRecDocumentAtom:
				if len(h.payload) >= 8 {
					sx := int64(int32(binary.LittleEndian.Uint32(h.payload[0:4])))
					sy := int64(int32(binary.LittleEndian.Uint32(h.payload[4:8])))
					if sx > 0 && sy > 0 {
						deck.SlideWidthPt = masterToPt(sx)
						deck.SlideHeightPt = masterToPt(sy)
					}
				}
			case pptRecEnvironment:
				iterPPTRecords(h.payload, func(eh pptRecHeader) bool {
					switch eh.recType {
					case pptRecFontCollection:
						iterPPTRecords(eh.payload, func(fh pptRecHeader) bool {
							if fh.recType == pptRecFontEntityAtom && len(fh.payload) >= 64 {
								name := decodePPTUTF16LE(fh.payload[:64])
								fonts = append(fonts, strings.TrimSpace(name))
							}
							return true
						})
					case pptRecTxMasterStyleAtom:
						if tm := parseTxMasterStyleAtomInst(eh.payload, eh.recInst, fonts, defaultScheme); tm != nil {
							txMasters[eh.recInst] = tm
						}
					}
					return true
				})
			case pptRecSlideListWithText:
				switch h.recInst {
				case 0: // Slides
					var cur *slideRefEntry
					var curBlockIdx = -1
					iterPPTRecords(h.payload, func(sh pptRecHeader) bool {
						switch sh.recType {
						case pptRecSlidePersistAtom:
							if len(sh.payload) >= 4 {
								pid := binary.LittleEndian.Uint32(sh.payload[0:4])
								var sid uint32
								if len(sh.payload) >= 16 {
									sid = binary.LittleEndian.Uint32(sh.payload[12:16])
								}
								slideRefs = append(slideRefs, slideRefEntry{persistID: pid, slideID: sid})
								cur = &slideRefs[len(slideRefs)-1]
								curBlockIdx = -1
							}
						case pptRecTextHeaderAtom:
							if cur != nil {
								var tt uint32 = 4
								if len(sh.payload) >= 4 {
									tt = binary.LittleEndian.Uint32(sh.payload[:4])
								}
								cur.outlineBlocks = append(cur.outlineBlocks, pptOutlineBlock{textType: tt})
								curBlockIdx = len(cur.outlineBlocks) - 1
							}
						case pptRecTextCharsAtom:
							if cur != nil {
								rawTxt := decodePPTUTF16LE(sh.payload)
								if curBlockIdx < 0 {
									cur.outlineBlocks = append(cur.outlineBlocks, pptOutlineBlock{textType: 4})
									curBlockIdx = len(cur.outlineBlocks) - 1
								}
								cur.outlineBlocks[curBlockIdx].fullText = rawTxt
								if s := strings.TrimSpace(rawTxt); s != "" {
									cur.inlineTexts = append(cur.inlineTexts, s)
								}
							}
						case pptRecTextBytesAtom:
							if cur != nil {
								rawTxt := decodePPTCP1252(sh.payload)
								if curBlockIdx < 0 {
									cur.outlineBlocks = append(cur.outlineBlocks, pptOutlineBlock{textType: 4})
									curBlockIdx = len(cur.outlineBlocks) - 1
								}
								cur.outlineBlocks[curBlockIdx].fullText = rawTxt
								if s := strings.TrimSpace(rawTxt); s != "" {
									cur.inlineTexts = append(cur.inlineTexts, s)
								}
							}
						case pptRecStyleTextPropAtom:
							if cur != nil && curBlockIdx >= 0 && curBlockIdx < len(cur.outlineBlocks) {
								cur.outlineBlocks[curBlockIdx].styleData = sh.payload
							}
						case pptRecStyleTextProp9Atom:
							if cur != nil && curBlockIdx >= 0 && curBlockIdx < len(cur.outlineBlocks) {
								cur.outlineBlocks[curBlockIdx].style9Data = sh.payload
							}
						}
						return true
					})
				case 1: // Masters
					iterPPTRecords(h.payload, func(sh pptRecHeader) bool {
						if sh.recType == pptRecSlidePersistAtom && len(sh.payload) >= 4 {
							pid := binary.LittleEndian.Uint32(sh.payload[0:4])
							var sid uint32
							if len(sh.payload) >= 16 {
								sid = binary.LittleEndian.Uint32(sh.payload[12:16])
							}
							masterRefs = append(masterRefs, docContainerRef{persistID: pid, slideID: sid})
						}
						return true
					})
				case 2: // Notes
					iterPPTRecords(h.payload, func(sh pptRecHeader) bool {
						if sh.recType == pptRecSlidePersistAtom && len(sh.payload) >= 4 {
							pid := binary.LittleEndian.Uint32(sh.payload[0:4])
							var sid uint32
							if len(sh.payload) >= 16 {
								sid = binary.LittleEndian.Uint32(sh.payload[12:16])
							}
							noteRefs = append(noteRefs, docContainerRef{persistID: pid, slideID: sid})
						}
						return true
					})
				}
			}
			return true
		})
	}

	type parsedPPTMaster struct {
		scheme     [8]string
		bg         *Fill
		bgShapes   []Element
		decoShapes []Element
	}
	masters := make(map[uint32]*parsedPPTMaster)
	var firstMasterID uint32
	for _, mr := range masterRefs {
		off, ok := persistMap[mr.persistID]
		if !ok || int(off) >= len(ppDoc) {
			continue
		}
		mh, ok := readPPTHeader(ppDoc, int(off))
		if !ok {
			continue
		}
		pm := &parsedPPTMaster{scheme: defaultScheme}
		var drawing []byte
		iterPPTRecords(mh.payload, func(ch pptRecHeader) bool {
			switch ch.recType {
			case pptRecColorSchemeAtom:
				if ch.recInst == 1 || ch.recInst == 0 {
					pm.scheme = parsePPTColorSchemeAtom(ch.payload, defaultScheme)
				}
			case pptRecPPDrawing:
				drawing = ch.payload
			}
			return true
		})
		if drawing != nil {
			pm.bg, pm.bgShapes = parseODrawDgContainer(drawing, picAssets, fonts, pm.scheme, txMasters, nil)
			for _, me := range pm.bgShapes {
				if me.PlaceholderType == "" {
					pm.decoShapes = append(pm.decoShapes, me)
				}
			}
		}
		if mr.slideID != 0 {
			masters[mr.slideID] = pm
		}
		if mr.persistID != 0 && masters[mr.persistID] == nil {
			masters[mr.persistID] = pm
		}
		keyID := mr.slideID
		if keyID == 0 {
			keyID = mr.persistID
		}
		if firstMasterID == 0 {
			firstMasterID = keyID
		}
	}

	// Pre-parse notes containers keyed by both noteSlideID and NotesAtom.slideIdRef
	notesByNoteID := make(map[uint32]string)
	notesBySlideID := make(map[uint32]string)
	for _, nr := range noteRefs {
		if txt, targetSlideID := parsePPTNotesAtPersist(ppDoc, persistMap, nr.persistID, fonts, defaultScheme, txMasters); txt != "" {
			if nr.slideID != 0 {
				notesByNoteID[nr.slideID] = txt
			}
			if nr.persistID != 0 && notesByNoteID[nr.persistID] == "" {
				notesByNoteID[nr.persistID] = txt
			}
			if targetSlideID != 0 {
				notesBySlideID[targetSlideID] = txt
			}
		}
	}

	// 5. Build slides in SlideListWithText order
	for idx, sr := range slideRefs {
		if idx >= MaxSlides {
			break
		}
		sl := Slide{
			Index:  idx,
			Number: idx + 1,
		}
		scheme := defaultScheme
		var masterRef, notesRef uint32
		followMasterObj, followMasterBg := true, true
		var slideBg *Fill
		var slideElems []Element

		if off, ok := persistMap[sr.persistID]; ok && int(off) < len(ppDoc) {
			if sh, ok := readPPTHeader(ppDoc, int(off)); ok && sh.recType == pptRecSlideContainer {
				var drawing []byte
				hasOwnScheme := false
				iterPPTRecords(sh.payload, func(ch pptRecHeader) bool {
					switch ch.recType {
					case pptRecSlideAtom:
						if len(ch.payload) >= 22 {
							masterRef = binary.LittleEndian.Uint32(ch.payload[12:16])
							notesRef = binary.LittleEndian.Uint32(ch.payload[16:20])
							flags := binary.LittleEndian.Uint16(ch.payload[20:22])
							followMasterObj = flags&0x0001 != 0
							followMasterBg = flags&0x0004 != 0
						}
					case pptRecSlideShowSlideInfoAtom:
						if len(ch.payload) >= 12 {
							ssFlags := binary.LittleEndian.Uint16(ch.payload[10:12])
							if ssFlags&0x0004 != 0 {
								sl.Hidden = true
							}
						}
					case pptRecColorSchemeAtom:
						if ch.recInst == 1 || ch.recInst == 0 {
							scheme = parsePPTColorSchemeAtom(ch.payload, defaultScheme)
							hasOwnScheme = true
						}
					case pptRecPPDrawing:
						drawing = ch.payload
					}
					return true
				})
				mst := masters[masterRef]
				if mst == nil && firstMasterID != 0 {
					mst = masters[firstMasterID]
				}
				if !hasOwnScheme && mst != nil {
					scheme = mst.scheme
				}
				if drawing != nil {
					slideBg, slideElems = parseODrawDgContainer(drawing, picAssets, fonts, scheme, txMasters, sr.outlineBlocks)
				}
				if mst != nil {
					if slideBg == nil && followMasterBg {
						slideBg = mst.bg
					}
					if followMasterObj && len(mst.decoShapes) > 0 {
						// Prepend non-placeholder decorative master shapes
						sl.Elements = append(sl.Elements, mst.decoShapes...)
					}
				}
			}
		}

		// Ensure slide elements also fall back to inline SlideListWithText if PPDrawing had zero text boxes
		if len(slideElems) == 0 && len(sr.inlineTexts) > 0 {
			yCur := 40.0
			for i, txt := range sr.inlineTexts {
				sz := 18.0
				bold := false
				ph := "body"
				if i == 0 {
					sz = 30.0
					bold = true
					ph = "title"
				}
				slideElems = append(slideElems, Element{
					Kind:            ElementShape,
					X:               48,
					Y:               yCur,
					Width:           deck.SlideWidthPt - 96,
					Height:          60,
					PlaceholderType: ph,
					PresetGeom:      "rect",
					SVGPath:         PresetGeomSVGPath("rect", deck.SlideWidthPt-96, 60, nil),
					ViewBoxW:        deck.SlideWidthPt - 96,
					ViewBoxH:        60,
					Text: &TextBody{
						Wrap:      true,
						FontScale: 1,
						Paragraphs: []TextParagraph{{
							Runs: []TextRun{{Text: txt, FontSizePt: sz, Bold: bold, Color: scheme[1]}},
						}},
					},
				})
				yCur += 76
			}
		}

		sl.Elements = append(sl.Elements, slideElems...)
		if slideBg != nil {
			sl.Background = slideBg
		} else {
			bgHex := scheme[0]
			if bgHex == "" {
				bgHex = "#FFFFFF"
			}
			sl.Background = &Fill{Kind: "solid", Color: bgHex, Opacity: 1}
		}
		if notesRef != 0 {
			if nTxt := notesByNoteID[notesRef]; nTxt != "" {
				sl.Notes = nTxt
			} else if sr.slideID != 0 && notesBySlideID[sr.slideID] != "" {
				sl.Notes = notesBySlideID[sr.slideID]
			} else if nTxt, _ := parsePPTNotesAtPersist(ppDoc, persistMap, notesRef, fonts, scheme, txMasters); nTxt != "" {
				sl.Notes = nTxt
			}
		} else if sr.slideID != 0 && notesBySlideID[sr.slideID] != "" {
			sl.Notes = notesBySlideID[sr.slideID]
		}
		sl.Title = extractSlideTitle(sl.Elements)
		deck.Slides = append(deck.Slides, sl)
	}

	// If PersistPtr failed completely (damaged file), extract slides by scanning SlideContainer directly
	if len(deck.Slides) == 0 {
		idx := 0
		iterPPTRecords(ppDoc, func(h pptRecHeader) bool {
			if h.recType == pptRecSlideContainer && idx < MaxSlides {
				var drawing []byte
				scheme := defaultScheme
				iterPPTRecords(h.payload, func(ch pptRecHeader) bool {
					switch ch.recType {
					case pptRecColorSchemeAtom:
						if ch.recInst == 1 || ch.recInst == 0 {
							scheme = parsePPTColorSchemeAtom(ch.payload, defaultScheme)
						}
					case pptRecPPDrawing:
						drawing = ch.payload
					}
					return true
				})
				bg, els := parseODrawDgContainer(drawing, picAssets, fonts, scheme, txMasters, nil)
				if bg == nil {
					bg = &Fill{Kind: "solid", Color: "#FFFFFF", Opacity: 1}
				}
				sl := Slide{
					Index:      idx,
					Number:     idx + 1,
					Background: bg,
					Elements:   els,
					Title:      extractSlideTitle(els),
				}
				deck.Slides = append(deck.Slides, sl)
				idx++
			}
			return true
		})
	}

	if len(deck.Slides) == 0 {
		return nil, fmt.Errorf("no slides found in MS-PPT binary stream")
	}
	return deck, nil
}

func readPPTStreams(data []byte) (map[string][]byte, error) {
	doc, err := mscfb.New(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("open MS-PPT OLE2: %w", err)
	}
	out := make(map[string][]byte)
	var totalBytes int64
	streamCount := 0
	for entry, err := doc.Next(); err == nil; entry, err = doc.Next() {
		streamCount++
		if streamCount > MaxOLEStreams {
			return nil, fmt.Errorf("MS-PPT OLE2 stream count exceeds maximum (%d)", MaxOLEStreams)
		}
		if entry == nil || entry.Name == "" || entry.Size <= 0 {
			continue
		}
		if totalBytes >= MaxZipTotalBytes {
			return nil, fmt.Errorf("MS-PPT OLE2 cumulative size exceeds maximum (%d)", MaxZipTotalBytes)
		}
		limit := int64(MaxAssetSize)
		if rem := MaxZipTotalBytes - totalBytes; rem < limit {
			limit = rem
		}
		b, rerr := io.ReadAll(io.LimitReader(doc, limit+1))
		if rerr == nil && int64(len(b)) <= limit && len(b) > 0 {
			totalBytes += int64(len(b))
			out[entry.Name] = b
		}
	}
	return out, nil
}

func walkPPTUserEditChain(ppDoc []byte, startOff uint32, persistMap map[uint32]uint32) (uint32, bool) {
	type ueInfo struct {
		docPersistID uint32
		persistOff   uint32
	}
	var chain []ueInfo
	visited := make(map[uint32]bool)
	cur := startOff
	for step := 0; step < 256 && int(cur) < len(ppDoc) && !visited[cur]; step++ {
		visited[cur] = true
		h, ok := readPPTHeader(ppDoc, int(cur))
		if !ok || h.recType != pptRecUserEditAtom || len(h.payload) < 20 {
			break
		}
		if len(h.payload) >= 32 && binary.LittleEndian.Uint32(h.payload[28:32]) != 0 {
			return 0, true
		}
		lastEdit := binary.LittleEndian.Uint32(h.payload[8:12])
		offPersist := binary.LittleEndian.Uint32(h.payload[12:16])
		docPID := binary.LittleEndian.Uint32(h.payload[16:20])
		chain = append(chain, ueInfo{docPersistID: docPID, persistOff: offPersist})
		if lastEdit == 0 {
			break
		}
		cur = lastEdit
	}
	// Apply oldest -> newest
	var docPID uint32
	for i := len(chain) - 1; i >= 0; i-- {
		info := chain[i]
		if info.docPersistID != 0 {
			docPID = info.docPersistID
		}
		if int(info.persistOff) < len(ppDoc) {
			ph, ok := readPPTHeader(ppDoc, int(info.persistOff))
			if ok && (ph.recType == pptRecPersistPtrIncremental || ph.recType == pptRecPersistPtrFull) {
				parsePersistPtrBlock(ph.payload, persistMap)
			}
		}
	}
	return docPID, false
}

func extractPPTStreamAssets(docPayload []byte, picStream []byte) []EmbeddedAsset {
	var bstore []byte
	if docPayload != nil {
		iterPPTRecords(docPayload, func(h pptRecHeader) bool {
			if h.recType == pptRecDrawingGroup {
				iterPPTRecords(h.payload, func(dh pptRecHeader) bool {
					if dh.recType == odrawRecDggContainer {
						iterPPTRecords(dh.payload, func(bh pptRecHeader) bool {
							if bh.recType == odrawRecBStoreContainer {
								bstore = bh.payload
								return false
							}
							return true
						})
						return false
					}
					return true
				})
				return false
			}
			return true
		})
	}

	if len(bstore) > 0 {
		var assets []EmbeddedAsset
		idx := 0
		iterPPTRecords(bstore, func(fh pptRecHeader) bool {
			if fh.recType != odrawRecFBSE || len(fh.payload) < 36 {
				return true
			}
			idx++
			sz := binary.LittleEndian.Uint32(fh.payload[20:24])
			foDelay := binary.LittleEndian.Uint32(fh.payload[28:32])
			cbName := int(fh.payload[33])
			inlineOff := 36 + cbName
			var ext string
			var data []byte
			if inlineOff+8 <= len(fh.payload) {
				if ih, ok := readPPTHeader(fh.payload, inlineOff); ok && ih.recType >= odrawRecBlipStart && ih.recType <= odrawRecBlipEnd {
					ext, data = extractBlipImage(ih.recType, ih.recInst, ih.payload)
				}
			}
			if ext == "" && sz > 0 && int(foDelay)+8 <= len(picStream) {
				if bh, ok := readPPTHeader(picStream, int(foDelay)); ok && bh.recType >= odrawRecBlipStart && bh.recType <= odrawRecBlipEnd {
					ext, data = extractBlipImage(bh.recType, bh.recInst, bh.payload)
				}
			}
			if ext != "" && len(data) > 0 {
				p := fmt.Sprintf("pictures/blip-%03d.%s", idx, ext)
				assets = append(assets, EmbeddedAsset{
					Path:      p,
					MediaType: MediaTypeForExt(p),
					Data:      data,
				})
			} else {
				assets = append(assets, EmbeddedAsset{})
			}
			return true
		})
		if len(assets) > 0 {
			return assets
		}
	}

	if len(picStream) > 0 {
		return parsePPTPicturesStream(picStream)
	}
	return nil
}

func parsePersistPtrBlock(payload []byte, out map[uint32]uint32) {
	off := 0
	for off+4 <= len(payload) {
		info := binary.LittleEndian.Uint32(payload[off : off+4])
		off += 4
		startID := info & 0x000FFFFF
		count := int(info >> 20)
		for i := 0; i < count && off+4 <= len(payload); i++ {
			streamOff := binary.LittleEndian.Uint32(payload[off : off+4])
			off += 4
			out[startID+uint32(i)] = streamOff
		}
	}
}

func parsePPTColorSchemeAtom(payload []byte, fallback [8]string) [8]string {
	out := fallback
	for i := 0; i < 8 && i*4+4 <= len(payload); i++ {
		r, g, b := payload[i*4], payload[i*4+1], payload[i*4+2]
		out[i] = fmt.Sprintf("#%02X%02X%02X", r, g, b)
	}
	return out
}

func parsePPTNotesAtPersist(ppDoc []byte, persistMap map[uint32]uint32, notesID uint32, fonts []string, scheme [8]string, txMasters map[uint16]*TextLevelProps) (string, uint32) {
	off, ok := persistMap[notesID]
	if !ok || int(off) >= len(ppDoc) {
		return "", 0
	}
	nh, ok := readPPTHeader(ppDoc, int(off))
	if !ok || nh.recType != pptRecNotesContainer {
		return "", 0
	}
	var drawing []byte
	var targetSlideID uint32
	iterPPTRecords(nh.payload, func(ch pptRecHeader) bool {
		switch ch.recType {
		case pptRecNotesAtom:
			if len(ch.payload) >= 4 {
				targetSlideID = binary.LittleEndian.Uint32(ch.payload[0:4])
			}
		case pptRecPPDrawing:
			drawing = ch.payload
		}
		return true
	})
	if drawing == nil {
		return "", targetSlideID
	}
	_, els := parseODrawDgContainer(drawing, nil, fonts, scheme, txMasters, nil)
	var lines []string
	for _, el := range els {
		if el.PlaceholderType == "sldImg" || el.PlaceholderType == "sldNum" {
			continue
		}
		if el.Text != nil {
			if txt := textBodyPlainText(el.Text); txt != "" {
				lines = append(lines, txt)
			}
		}
	}
	return strings.Join(lines, "\n"), targetSlideID
}

func parsePPTPicturesStream(stream []byte) []EmbeddedAsset {
	var assets []EmbeddedAsset
	idx := 0
	off := 0
	for off+8 <= len(stream) {
		h, ok := readPPTHeader(stream, off)
		if !ok || h.nextOff <= off {
			break
		}
		if h.recType >= odrawRecBlipStart && h.recType <= odrawRecBlipEnd {
			idx++
			ext, data := extractBlipImage(h.recType, h.recInst, h.payload)
			if ext != "" && len(data) > 0 {
				p := fmt.Sprintf("pictures/blip-%03d.%s", idx, ext)
				assets = append(assets, EmbeddedAsset{
					Path:      p,
					MediaType: MediaTypeForExt(p),
					Data:      data,
				})
			} else {
				// Reserve slot so 1-based pib index never shifts when non-raster EMF/WMF appears!
				assets = append(assets, EmbeddedAsset{})
			}
		}
		off = h.nextOff
	}
	// Strip empty placeholder trailing/unused entries only via deck.AddAsset (which ignores empty Data), while slice index keeps 1:1 pib alignment!
	return assets
}

func extractBlipImage(recType, recInst uint16, payload []byte) (string, []byte) {
	if len(payload) < 20 {
		return "", nil
	}
	switch recType {
	case 0xF01A, 0xF01B, 0xF01C: // EMF, WMF, Macintosh PICT metafiles ([MS-ODRAW] §2.2.24-26)
		uids := 16
		if recInst == 0x3D5 || recInst == 0x217 || recInst == 0x543 {
			uids = 32
		}
		if len(payload) < uids+34 {
			return "", nil
		}
		hdr := payload[uids : uids+34]
		uncompSize := binary.LittleEndian.Uint32(hdr[0:4])
		compressed := hdr[32] == 0
		body := payload[uids+34:]
		var out []byte
		if compressed {
			zr, err := zlib.NewReader(bytes.NewReader(body))
			if err != nil {
				return "", nil
			}
			inflated, rerr := io.ReadAll(io.LimitReader(zr, MaxAssetSize+1))
			_ = zr.Close()
			if rerr != nil || len(inflated) == 0 || int64(len(inflated)) > MaxAssetSize {
				return "", nil
			}
			out = inflated
		} else {
			take := int(uncompSize)
			if take <= 0 || take > len(body) {
				take = len(body)
			}
			out = append([]byte(nil), body[:take]...)
		}
		if len(out) == 0 {
			return "", nil
		}
		switch recType {
		case 0xF01A:
			return "emf", out
		case 0xF01B:
			return "wmf", out
		default:
			return "pict", out
		}
	case 0xF01E: // PNG
		for _, start := range []int{17, 33, 0} {
			if start < len(payload) && bytes.HasPrefix(payload[start:], []byte{0x89, 'P', 'N', 'G'}) {
				return "png", payload[start:]
			}
		}
		if i := bytes.Index(payload, []byte{0x89, 'P', 'N', 'G'}); i >= 0 && i < 64 {
			return "png", payload[i:]
		}
	case 0xF01D, 0xF02A: // JPEG
		for _, start := range []int{17, 33, 0} {
			if start+3 <= len(payload) && payload[start] == 0xFF && payload[start+1] == 0xD8 && payload[start+2] == 0xFF {
				return "jpg", payload[start:]
			}
		}
		if i := bytes.Index(payload, []byte{0xFF, 0xD8, 0xFF}); i >= 0 && i < 64 {
			return "jpg", payload[i:]
		}
	case 0xF01F: // DIB -> reconstruct BMP header
		hdrOff := 17
		if recInst&1 != 0 && len(payload) > 33+40 {
			if binary.LittleEndian.Uint32(payload[33:37]) == 40 {
				hdrOff = 33
			}
		}
		if hdrOff+40 <= len(payload) && binary.LittleEndian.Uint32(payload[hdrOff:hdrOff+4]) == 40 {
			dib := payload[hdrOff:]
			bmp := make([]byte, 14+len(dib))
			bmp[0], bmp[1] = 'B', 'M'
			binary.LittleEndian.PutUint32(bmp[2:6], uint32(len(bmp)))
			bpp := binary.LittleEndian.Uint16(dib[14:16])
			comp := binary.LittleEndian.Uint32(dib[16:20])
			clrUsed := binary.LittleEndian.Uint32(dib[32:36])
			if clrUsed == 0 && bpp <= 8 {
				clrUsed = 1 << bpp
			}
			maskBytes := uint32(0)
			if comp == 3 { // BI_BITFIELDS appends 3 DWORD color masks (12 bytes) after header
				maskBytes = 12
			}
			binary.LittleEndian.PutUint32(bmp[10:14], 14+40+clrUsed*4+maskBytes)
			copy(bmp[14:], dib)
			return "bmp", bmp
		}
	case 0xF029: // TIFF
		if i := bytes.Index(payload, []byte("II*\x00")); i >= 0 && i < 64 {
			return "tiff", payload[i:]
		}
		if i := bytes.Index(payload, []byte("MM\x00*")); i >= 0 && i < 64 {
			return "tiff", payload[i:]
		}
	}
	return "", nil
}

func parseOLESummaryMeta(stream []byte, meta *Metadata) {
	// Extract readable printable UTF-8/UTF-16 strings or basic OLE property title/author safely if present without risking bad offsets.
	if len(stream) < 48 {
		return
	}
	// Verify byte order 0xFFFE
	if binary.LittleEndian.Uint16(stream[0:2]) != 0xFFFE {
		return
	}
	numSec := int(binary.LittleEndian.Uint32(stream[24:28]))
	if numSec <= 0 || numSec > 8 || 28+numSec*20 > len(stream) {
		return
	}
	secOff := int(binary.LittleEndian.Uint32(stream[44:48]))
	if secOff+8 > len(stream) {
		return
	}
	propCnt := int(binary.LittleEndian.Uint32(stream[secOff+4 : secOff+8]))
	if propCnt <= 0 || propCnt > 64 || secOff+8+propCnt*8 > len(stream) {
		return
	}
	for i := 0; i < propCnt; i++ {
		pid := binary.LittleEndian.Uint32(stream[secOff+8+i*8 : secOff+12+i*8])
		poff := secOff + int(binary.LittleEndian.Uint32(stream[secOff+12+i*8:secOff+16+i*8]))
		if poff+8 > len(stream) {
			continue
		}
		pType := binary.LittleEndian.Uint32(stream[poff : poff+4])
		if pType == 30 { // VT_LPSTR
			cch := int(binary.LittleEndian.Uint32(stream[poff+4 : poff+8]))
			if cch > 0 && poff+8+cch <= len(stream) {
				s := strings.TrimRight(string(stream[poff+8:poff+8+cch]), "\x00 ")
				switch pid {
				case 2:
					meta.Title = s
				case 3:
					meta.Subject = s
				case 4:
					meta.Author = s
				case 5:
					meta.Keywords = s
				}
			}
		}
	}
}

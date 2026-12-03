package worddoc

import (
	"encoding/binary"
	"fmt"
)

func trimTrailingEmptyDocPara(blks []Block) []Block {
	if len(blks) == 0 {
		return blks
	}
	last := blks[len(blks)-1]
	if last.Kind == BlockParagraph && last.Paragraph != nil && paragraphPlainText(last.Paragraph) == "" {
		hasSpecial := false
		for _, r := range last.Paragraph.Runs {
			if r.ImagePath != "" || r.TextBoxID != "" || r.FootnoteID != "" || r.EndnoteID != "" || r.IsRule {
				hasSpecial = true
				break
			}
		}
		if !hasSpecial {
			return blks[:len(blks)-1]
		}
	}
	return blks
}

func parseDocComments(
	doc *Document,
	fib *docFib,
	streams *docOLEStreams,
	table []byte,
	pt *docPieceTable,
	papxRuns []docPapxRun,
	chpxRuns []docChpxRun,
	fonts []string,
	media *docMediaStore,
	anchors *docAnchorMaps,
) {
	if doc == nil || fib == nil || fib.subdocs.ccpAtn == 0 {
		return
	}
	var owners []string
	if fcOwn, lcbOwn, okOwn := fib.pair(fibPairGrpXstAtnOwners); okOwn && uint64(fcOwn)+uint64(lcbOwn) <= uint64(len(table)) {
		b := table[fcOwn : fcOwn+lcbOwn]
		if len(b) >= 4 && binary.LittleEndian.Uint16(b[0:2]) == 0xFFFF {
			// STTB format: 0xFFFF + cData(u16) + cbExtra(u16)
			if len(b) >= 6 {
				cData := int(binary.LittleEndian.Uint16(b[2:4]))
				off := 6
				for i := 0; i < cData && off+2 <= len(b) && len(owners) < 1024; i++ {
					cch := int(binary.LittleEndian.Uint16(b[off : off+2]))
					off += 2
					if off+cch*2 > len(b) {
						break
					}
					owners = append(owners, decodeUTF16Fixed(b[off:off+cch*2]))
					off += cch * 2
				}
			}
		} else {
			off := 0
			for off+2 <= len(b) && len(owners) < 1024 {
				cch := int(binary.LittleEndian.Uint16(b[off : off+2]))
				off += 2
				if cch == 0 || off+cch*2 > len(b) {
					break
				}
				owners = append(owners, decodeUTF16Fixed(b[off:off+cch*2]))
				off += cch * 2
			}
		}
	}

	fcTxt, lcbTxt, okTxt := fib.pair(fibPairPlcfAndTxt)
	if !okTxt || lcbTxt < 8 || uint64(fcTxt)+uint64(lcbTxt) > uint64(len(table)) {
		return
	}
	n := int((lcbTxt - 4) / 4)
	baseCP := fib.subdocs.atnStart()
	endLimit := baseCP + fib.subdocs.ccpAtn
	fcRef, lcbRef, okRef := fib.pair(fibPairPlcfAndRef)
	const cbATRD = 30
	nRef := 0
	if okRef && lcbRef >= 4+cbATRD && uint64(fcRef)+uint64(lcbRef) <= uint64(len(table)) {
		nRef = int((lcbRef - 4) / (4 + cbATRD))
	}

	var keptTo uint32
	for i := 0; i < n; i++ {
		s := binary.LittleEndian.Uint32(table[int(fcTxt)+i*4 : int(fcTxt)+i*4+4])
		e := binary.LittleEndian.Uint32(table[int(fcTxt)+(i+1)*4 : int(fcTxt)+(i+1)*4+4])
		if e <= s || s < keptTo || baseCP+e > endLimit {
			continue
		}
		keptTo = e
		blks := buildDocBlocks(doc, streams.word, pt, baseCP+s, baseCP+e, papxRuns, chpxRuns, fonts, media, nil)
		blks = trimTrailingEmptyDocPara(blks)
		if len(blks) == 0 {
			continue
		}
		id := fmt.Sprintf("cm-%d", i+1)
		var author, initials string
		if i < nRef {
			atrdOff := int(fcRef) + (nRef+1)*4 + i*cbATRD
			if atrdOff+cbATRD <= int(fcRef+lcbRef) {
				cchInit := int(binary.LittleEndian.Uint16(table[atrdOff : atrdOff+2]))
				if cchInit > 9 {
					cchInit = 9
				}
				if cchInit > 0 {
					initials = decodeUTF16Fixed(table[atrdOff+2 : atrdOff+2+cchInit*2])
				}
				ibst := int(binary.LittleEndian.Uint16(table[atrdOff+20 : atrdOff+22]))
				if ibst >= 0 && ibst < len(owners) {
					author = owners[ibst]
				}
			}
			refCP := binary.LittleEndian.Uint32(table[int(fcRef)+i*4 : int(fcRef)+i*4+4])
			if anchors != nil && anchors.cmAtCP != nil {
				anchors.cmAtCP[refCP] = id
			}
		}
		doc.AddComment(&Comment{
			ID:       id,
			Author:   author,
			Initials: initials,
			Blocks:   blks,
		})
	}
}

func parseDocHeadersFooters(
	doc *Document,
	fib *docFib,
	streams *docOLEStreams,
	table []byte,
	pt *docPieceTable,
	papxRuns []docPapxRun,
	chpxRuns []docChpxRun,
	fonts []string,
	media *docMediaStore,
) {
	if doc == nil || fib == nil || fib.subdocs.ccpHdd == 0 {
		return
	}
	fcHdd, lcbHdd, okHdd := fib.pair(fibPairPlcfHdd)
	if !okHdd || lcbHdd < 8 || uint64(fcHdd)+uint64(lcbHdd) > uint64(len(table)) {
		return
	}
	hddBlob := table[fcHdd : fcHdd+lcbHdd]
	nStories := len(hddBlob)/4 - 1
	if nStories <= 6 {
		return
	}
	nSec := 1
	if _, lcbSed, okSed := fib.pair(fibPairPlcfSed); okSed && lcbSed >= 16 {
		if c := int((lcbSed - 4) / 16); c > nSec {
			nSec = c
		}
	}
	maxSec := (nStories - 6) / 6
	if maxSec < nSec {
		nSec = maxSec
	}
	baseCP := fib.subdocs.hddStart()
	endLimit := baseCP + fib.subdocs.ccpHdd

	readStory := func(idx int, keptTo *uint32) []Block {
		if idx < 0 || idx >= nStories {
			return nil
		}
		s := binary.LittleEndian.Uint32(hddBlob[idx*4 : idx*4+4])
		e := binary.LittleEndian.Uint32(hddBlob[(idx+1)*4 : (idx+1)*4+4])
		if e <= s || s < *keptTo || baseCP+e > endLimit {
			return nil
		}
		*keptTo = e
		blks := buildDocBlocks(doc, streams.word, pt, baseCP+s, baseCP+e, papxRuns, chpxRuns, fonts, media, nil)
		return trimTrailingEmptyDocPara(blks)
	}

	var keptTo uint32
	for si := 0; si < nSec; si++ {
		b := 6 + si*6
		evenHdr := readStory(b+0, &keptTo)
		defHdr := readStory(b+1, &keptTo)
		evenFtr := readStory(b+2, &keptTo)
		defFtr := readStory(b+3, &keptTo)
		firstHdr := readStory(b+4, &keptTo)
		firstFtr := readStory(b+5, &keptTo)
		if len(evenHdr) > 0 || len(defHdr) > 0 || len(firstHdr) > 0 {
			doc.Headers = append(doc.Headers, HeaderFooterSet{
				Default: defHdr,
				First:   firstHdr,
				Even:    evenHdr,
			})
		}
		if len(evenFtr) > 0 || len(defFtr) > 0 || len(firstFtr) > 0 {
			doc.Footers = append(doc.Footers, HeaderFooterSet{
				Default: defFtr,
				First:   firstFtr,
				Even:    evenFtr,
			})
		}
	}
}

func parseDocTextBoxes(
	doc *Document,
	fib *docFib,
	streams *docOLEStreams,
	table []byte,
	pt *docPieceTable,
	papxRuns []docPapxRun,
	chpxRuns []docChpxRun,
	fonts []string,
	media *docMediaStore,
) map[uint32]string {
	spidToTB := make(map[uint32]string)
	if doc == nil || fib == nil {
		return spidToTB
	}
	readTxbxPLC := func(pairIdx int, baseCP, ccp uint32) {
		if ccp == 0 {
			return
		}
		fc, lcb, ok := fib.pair(pairIdx)
		if !ok || lcb < 26 || uint64(fc)+uint64(lcb) > uint64(len(table)) {
			return
		}
		const cbFtxbxs = 22
		blob := table[fc : fc+lcb]
		n := (len(blob) - 4) / (4 + cbFtxbxs)
		if n <= 0 {
			return
		}
		dataAt := (n + 1) * 4
		endLimit := baseCP + ccp
		var keptTo uint32
		for i := 0; i < n; i++ {
			s := binary.LittleEndian.Uint32(blob[i*4 : i*4+4])
			e := binary.LittleEndian.Uint32(blob[(i+1)*4 : (i+1)*4+4])
			if e <= s || s < keptTo || baseCP+e > endLimit {
				continue
			}
			keptTo = e
			spid := binary.LittleEndian.Uint32(blob[dataAt+i*cbFtxbxs+14 : dataAt+i*cbFtxbxs+18])
			if spid == 0 {
				continue
			}
			blks := buildDocBlocks(doc, streams.word, pt, baseCP+s, baseCP+e, papxRuns, chpxRuns, fonts, media, nil)
			blks = trimTrailingEmptyDocPara(blks)
			if len(blks) > 0 {
				if tbID := doc.AddTextBox(blks); tbID != "" {
					spidToTB[spid] = tbID
				}
			}
		}
	}
	readTxbxPLC(fibPairPlcfTxbx, fib.subdocs.txbxStart(), fib.subdocs.ccpTxbx)
	readTxbxPLC(fibPairPlcfHdrTxbx, fib.subdocs.hdrTxbxStart(), fib.subdocs.ccpHdrTxbx)
	return spidToTB
}

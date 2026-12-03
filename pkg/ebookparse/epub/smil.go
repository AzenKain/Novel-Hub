package epub

import (
	"encoding/xml"
	"path"
	"strconv"
	"strings"
)

type MediaOverlaySegment struct {
	ID           string  `json:"id,omitempty"`
	TextPath     string  `json:"text_path"`
	FragmentID   string  `json:"fragment_id"`
	AudioPath    string  `json:"audio_path"`
	ClipBeginSec float64 `json:"clip_begin_sec"`
	ClipEndSec   float64 `json:"clip_end_sec"`
}

type MediaOverlay struct {
	SmilPath  string                `json:"smil_path"`
	AudioPath string                `json:"audio_path"`
	Segments  []MediaOverlaySegment `json:"segments"`
}

type smilDoc struct {
	XMLName xml.Name `xml:"smil"`
	Body    smilSeq  `xml:"body"`
}

type smilSeq struct {
	ID      string    `xml:"id,attr"`
	TextRef string    `xml:"textref,attr"`
	Seqs    []smilSeq `xml:"seq"`
	Pars    []smilPar `xml:"par"`
}

type smilPar struct {
	ID    string    `xml:"id,attr"`
	Text  smilText  `xml:"text"`
	Audio smilAudio `xml:"audio"`
}

type smilText struct {
	Src string `xml:"src,attr"`
}

type smilAudio struct {
	Src       string `xml:"src,attr"`
	ClipBegin string `xml:"clipBegin,attr"`
	ClipEnd   string `xml:"clipEnd,attr"`
}

// ParseSMILClock parses EPUB3 SMIL clock values such as "00:01:23.450", "01:23.4", "12.5s", "1500ms", "2min", "0.5h".
func ParseSMILClock(raw string) float64 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	low := strings.ToLower(s)
	switch {
	case strings.HasSuffix(low, "ms"):
		v, err := strconv.ParseFloat(strings.TrimSpace(low[:len(low)-2]), 64)
		if err == nil && v >= 0 {
			return v / 1000.0
		}
		return 0
	case strings.HasSuffix(low, "min"):
		v, err := strconv.ParseFloat(strings.TrimSpace(low[:len(low)-3]), 64)
		if err == nil && v >= 0 {
			return v * 60.0
		}
		return 0
	case strings.HasSuffix(low, "h"):
		v, err := strconv.ParseFloat(strings.TrimSpace(low[:len(low)-1]), 64)
		if err == nil && v >= 0 {
			return v * 3600.0
		}
		return 0
	case strings.HasSuffix(low, "s"):
		v, err := strconv.ParseFloat(strings.TrimSpace(low[:len(low)-1]), 64)
		if err == nil && v >= 0 {
			return v
		}
		return 0
	}

	if strings.Contains(low, ":") {
		parts := strings.Split(low, ":")
		var total float64
		multiplier := 1.0
		for i := len(parts) - 1; i >= 0; i-- {
			v, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
			if err != nil || v < 0 {
				return 0
			}
			total += v * multiplier
			multiplier *= 60.0
		}
		return total
	}

	v, err := strconv.ParseFloat(low, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

// ParseMediaOverlay extracts EPUB3 Media Overlay (.smil) segments mapped to a chapter's content path.
func (p *Parser) ParseMediaOverlay(filePath, chapterContentPath string) (*MediaOverlay, error) {
	r, err := openEPUBArchive(filePath)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	idx := newZipEntryIndex(r)
	opfPath, pkg, err := parsePackageFromIndex(idx)
	if err != nil {
		return nil, err
	}
	opfDir := posixDir(opfPath)

	targetClean := strings.TrimLeft(path.Clean(strings.ReplaceAll(chapterContentPath, "\\", "/")), "/")

	itemsByID := make(map[string]Item, len(pkg.Manifest.Items))
	var chapterItem *Item
	for i := range pkg.Manifest.Items {
		it := pkg.Manifest.Items[i]
		itemsByID[it.ID] = it
		resolved := strings.TrimLeft(resolveEPUBHref(opfDir, it.Href), "/")
		if strings.EqualFold(resolved, targetClean) {
			copyIt := it
			chapterItem = &copyIt
		}
	}

	var candidateSMILPaths []string
	if chapterItem != nil && strings.TrimSpace(chapterItem.MediaOverlay) != "" {
		if smilItem, ok := itemsByID[strings.TrimSpace(chapterItem.MediaOverlay)]; ok {
			if pth := resolveEPUBHref(opfDir, smilItem.Href); pth != "" {
				candidateSMILPaths = append(candidateSMILPaths, pth)
			}
		}
	}

	if len(candidateSMILPaths) == 0 {
		for _, it := range pkg.Manifest.Items {
			mt := strings.ToLower(strings.TrimSpace(it.MediaType))
			if mt == "application/smil+xml" || strings.HasSuffix(strings.ToLower(it.Href), ".smil") {
				if pth := resolveEPUBHref(opfDir, it.Href); pth != "" {
					candidateSMILPaths = append(candidateSMILPaths, pth)
				}
			}
		}
	}

	for _, smilPath := range candidateSMILPaths {
		overlay, parseErr := parseSMILFileForChapter(idx, smilPath, targetClean)
		if parseErr == nil && overlay != nil && len(overlay.Segments) > 0 {
			return overlay, nil
		}
	}

	return &MediaOverlay{Segments: []MediaOverlaySegment{}}, nil
}

func parseSMILFileForChapter(idx *zipEntryIndex, smilPath, chapterTargetClean string) (*MediaOverlay, error) {
	smilFile, err := idx.lookup(smilPath)
	if err != nil {
		return nil, err
	}
	rc, err := smilFile.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	var doc smilDoc
	if err := decodeXML(rc, &doc); err != nil {
		return nil, err
	}

	smilDir := posixDir(smilPath)
	segments := make([]MediaOverlaySegment, 0, 64)
	var walkSeq func(seq smilSeq)
	walkSeq = func(seq smilSeq) {
		for _, par := range seq.Pars {
			textSrc := strings.TrimSpace(par.Text.Src)
			audioSrc := strings.TrimSpace(par.Audio.Src)
			if textSrc == "" || audioSrc == "" {
				continue
			}

			rawTextPath, fragment, hasFrag := strings.Cut(textSrc, "#")
			textPathClean := strings.TrimLeft(resolveEPUBHref(smilDir, rawTextPath), "/")
			if rawTextPath != "" && !strings.EqualFold(textPathClean, chapterTargetClean) {
				// Fallback check if relative path was just basename.
				if !strings.EqualFold(path.Base(textPathClean), path.Base(chapterTargetClean)) {
					continue
				}
			}
			if !hasFrag || strings.TrimSpace(fragment) == "" {
				continue
			}

			audioPath := resolveEPUBHref(smilDir, audioSrc)
			if audioPath == "" {
				continue
			}

			beginSec := ParseSMILClock(par.Audio.ClipBegin)
			endSec := ParseSMILClock(par.Audio.ClipEnd)
			if endSec > 0 && endSec < beginSec {
				continue
			}

			segments = append(segments, MediaOverlaySegment{
				ID:           par.ID,
				TextPath:     textPathClean,
				FragmentID:   strings.TrimSpace(fragment),
				AudioPath:    audioPath,
				ClipBeginSec: beginSec,
				ClipEndSec:   endSec,
			})
		}
		for _, child := range seq.Seqs {
			walkSeq(child)
		}
	}
	walkSeq(doc.Body)

	primaryAudio := ""
	if len(segments) > 0 {
		primaryAudio = segments[0].AudioPath
	}

	return &MediaOverlay{
		SmilPath:  smilPath,
		AudioPath: primaryAudio,
		Segments:  segments,
	}, nil
}

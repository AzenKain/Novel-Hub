package comic

import (
	"encoding/xml"
	"io"
	"strings"

	"novelhub/pkg/ebookparse"
)

type ComicInfo struct {
	XMLName     xml.Name        `xml:"ComicInfo"`
	Title       string          `xml:"Title"`
	Series      string          `xml:"Series"`
	Number      string          `xml:"Number"`
	Volume      string          `xml:"Volume"`
	Summary     string          `xml:"Summary"`
	Writer      string          `xml:"Writer"`
	Penciller   string          `xml:"Penciller"`
	Inker       string          `xml:"Inker"`
	Colorist    string          `xml:"Colorist"`
	Translator  string          `xml:"Translator"`
	Publisher   string          `xml:"Publisher"`
	Genre       string          `xml:"Genre"`
	Tags        string          `xml:"Tags"`
	Web         string          `xml:"Web"`
	Year        int             `xml:"Year"`
	Month       int             `xml:"Month"`
	Day         int             `xml:"Day"`
	PageCount   int             `xml:"PageCount"`
	LanguageISO string          `xml:"LanguageISO"`
	AgeRating   string          `xml:"AgeRating"`
	Manga       string          `xml:"Manga"`
	Pages       []ComicInfoPage `xml:"Pages>Page"`
}

type ComicInfoPage struct {
	Image int    `xml:"Image,attr"`
	Type  string `xml:"Type,attr"`
}

type ParsedComicInfo struct {
	Metadata        *ebookparse.BookMetadata
	FrontCoverIndex int
	HasFrontCover   bool
	Raw             ComicInfo
}

func ParseComicInfoXML(r io.Reader) (*ebookparse.BookMetadata, error) {
	parsed, err := ParseComicInfoDetailed(r)
	if err != nil {
		return nil, err
	}
	return parsed.Metadata, nil
}

func ParseComicInfoDetailed(r io.Reader) (*ParsedComicInfo, error) {
	var info ComicInfo
	dec := xml.NewDecoder(r)
	dec.CharsetReader = ebookparse.XMLCharsetReader
	if err := dec.Decode(&info); err != nil {
		return nil, err
	}

	author := firstNonEmpty(
		cleanField(info.Writer),
		cleanField(info.Penciller),
		cleanField(info.Inker),
		cleanField(info.Colorist),
	)
	seriesIdx := cleanField(info.Number)
	if seriesIdx == "" {
		seriesIdx = cleanField(info.Volume)
	}

	var subjects []string
	seenSubj := make(map[string]bool)
	for _, rawList := range []string{info.Genre, info.Tags} {
		for _, part := range strings.Split(rawList, ",") {
			if s := cleanField(part); s != "" && !seenSubj[strings.ToLower(s)] {
				seenSubj[strings.ToLower(s)] = true
				subjects = append(subjects, s)
			}
		}
	}

	meta := &ebookparse.BookMetadata{
		Title:       cleanField(info.Title),
		Series:      cleanField(info.Series),
		SeriesIndex: seriesIdx,
		Description: cleanField(info.Summary),
		Author:      author,
		Publisher:   cleanField(info.Publisher),
		Language:    cleanField(info.LanguageISO),
		Date:        formatComicDate(info.Year, info.Month, info.Day),
		Subjects:    subjects,
	}
	if strings.EqualFold(strings.TrimSpace(info.Manga), "YesAndRightToLeft") {
		meta.ReadingDirection = "rtl"
	}

	out := &ParsedComicInfo{
		Metadata:        meta,
		FrontCoverIndex: -1,
		Raw:             info,
	}
	for _, pg := range info.Pages {
		if strings.EqualFold(strings.TrimSpace(pg.Type), "FrontCover") && pg.Image >= 0 {
			out.FrontCoverIndex = pg.Image
			out.HasFrontCover = true
			break
		}
	}
	return out, nil
}

func cleanField(s string) string {
	return ebookparse.CleanChapterTitle(s)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func formatComicDate(y, m, d int) string {
	if y <= 0 {
		return ""
	}
	if m >= 1 && m <= 12 {
		if d >= 1 && d <= 31 {
			return formatDate3(y, m, d)
		}
		return formatDate2(y, m)
	}
	return formatInt(y)
}

func formatInt(v int) string {
	return strings.TrimSpace(intToStr(v))
}

func intToStr(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

func pad2(v int) string {
	if v < 10 {
		return "0" + intToStr(v)
	}
	return intToStr(v)
}

func formatDate2(y, m int) string    { return intToStr(y) + "-" + pad2(m) }
func formatDate3(y, m, d int) string { return intToStr(y) + "-" + pad2(m) + "-" + pad2(d) }

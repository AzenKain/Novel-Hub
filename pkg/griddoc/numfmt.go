package griddoc

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

var excelSectionColorMap = map[string]string{
	"black":   "#000000",
	"blue":    "#0000FF",
	"cyan":    "#00FFFF",
	"green":   "#00FF00",
	"magenta": "#FF00FF",
	"red":     "#FF0000",
	"white":   "#FFFFFF",
	"yellow":  "#FFFF00",
}

type cachedSecMeta struct {
	colorHex string
	cleanSec string
	isDate   bool
}

var (
	numFmtCacheMu       sync.RWMutex
	numFmtIsDateCache   = make(map[string]bool, 128)
	numFmtSectionsCache = make(map[string][]string, 128)
	numFmtSecMetaCache  = make(map[string]cachedSecMeta, 128)
)

const maxNumFmtCacheEntries = 4096

func writeFixedDigits(b *strings.Builder, val int64, width int) {
	if val < 0 {
		val = 0
	}
	var buf [20]byte
	i := len(buf)
	for val > 0 {
		i--
		buf[i] = byte('0' + val%10)
		val /= 10
	}
	for len(buf)-i < width {
		i--
		buf[i] = '0'
	}
	b.Write(buf[i:])
}

// BuiltinNumFmt returns the canonical Excel format code for standard built-in IDs (0..49).
func BuiltinNumFmt(id int) string {
	switch id {
	case 0:
		return "General"
	case 1:
		return "0"
	case 2:
		return "0.00"
	case 3:
		return "#,##0"
	case 4:
		return "#,##0.00"
	case 5:
		return `"$"#,##0_);("$"#,##0)`
	case 6:
		return `"$"#,##0_);[Red]("$"#,##0)`
	case 7:
		return `"$"#,##0.00_);("$"#,##0.00)`
	case 8:
		return `"$"#,##0.00_);[Red]("$"#,##0.00)`
	case 9:
		return "0%"
	case 10:
		return "0.00%"
	case 11:
		return "0.00E+00"
	case 12:
		return "# ?/?"
	case 13:
		return "# ??/??"
	case 14:
		return "m/d/yyyy"
	case 15:
		return "d-mmm-yy"
	case 16:
		return "d-mmm"
	case 17:
		return "mmm-yy"
	case 18:
		return "h:mm AM/PM"
	case 19:
		return "h:mm:ss AM/PM"
	case 20:
		return "h:mm"
	case 21:
		return "h:mm:ss"
	case 22:
		return "m/d/yyyy h:mm"
	case 37:
		return "#,##0 ;(#,##0)"
	case 38:
		return "#,##0 ;[Red](#,##0)"
	case 39:
		return "#,##0.00;(#,##0.00)"
	case 40:
		return "#,##0.00;[Red](#,##0.00)"
	case 41:
		return `_(* #,##0_);_(* (#,##0);_(* "-"_);_(@_)`
	case 42:
		return `_("$"* #,##0_);_("$"* (#,##0);_("$"* "-"_);_(@_)`
	case 43:
		return `_(* #,##0.00_);_(* (#,##0.00);_(* "-"??_);_(@_)`
	case 44:
		return `_("$"* #,##0.00_);_("$"* (#,##0.00);_("$"* "-"??_);_(@_)`
	case 45:
		return "mm:ss"
	case 46:
		return "[h]:mm:ss"
	case 47:
		return "mmss.0"
	case 48:
		return "##0.0E+0"
	case 49:
		return "@"
	default:
		return "General"
	}
}

var (
	epoch1900 = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	epoch1904 = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
)

// SerialToTime converts an Excel serial number (1900 or 1904 epoch) to UTC time.Time.
func SerialToTime(serial float64, date1904 bool) (time.Time, bool) {
	maxSerial := 2958466.0
	if date1904 {
		maxSerial = 2957003.0
	}
	if math.IsNaN(serial) || math.IsInf(serial, 0) || serial < 0 || serial > maxSerial {
		return time.Time{}, false
	}
	wholeDays := math.Floor(serial + 1e-11)
	fracDay := serial - wholeDays
	if fracDay < 0 {
		fracDay = 0
	}
	totalMS := int64(math.Round(fracDay * 86400 * 1000))
	if totalMS >= 86400*1000 {
		wholeDays++
		totalMS -= 86400 * 1000
	}

	var base time.Time
	days := int(wholeDays)
	if date1904 {
		base = epoch1904.AddDate(0, 0, days)
	} else {
		// Excel 1900 leap-year bug: serial 1..59 map to 1899-12-31 + days, serial 60 is 1900-02-29 (clamped here), serial >= 61 map from 1899-12-30.
		if days < 60 {
			base = epoch1900.AddDate(0, 0, days+1)
		} else {
			base = epoch1900.AddDate(0, 0, days)
		}
	}
	return base.Add(time.Duration(totalMS) * time.Millisecond), true
}

// TimeToSerial converts a time.Time to an Excel serial number.
func TimeToSerial(t time.Time, date1904 bool) float64 {
	utc := t.UTC()
	dayOnly := time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
	frac := float64(utc.Hour()*3600+utc.Minute()*60+utc.Second())/86400.0 + float64(utc.Nanosecond())/86400e9
	if date1904 {
		days := dayOnly.Sub(epoch1904).Hours() / 24.0
		return days + frac
	}
	days := dayOnly.Sub(epoch1900).Hours() / 24.0
	// 1900-02-28 is 60 days after 1899-12-30, so serial is 59 (days <= 60 shift down by 1).
	if days <= 60 {
		days--
	}
	return days + frac
}

// IsDateFormat returns true when an Excel number format code formats a date/time value.
func IsDateFormat(code string) bool {
	if code == "" || strings.EqualFold(code, "General") || code == "@" {
		return false
	}
	numFmtCacheMu.RLock()
	cached, ok := numFmtIsDateCache[code]
	numFmtCacheMu.RUnlock()
	if ok {
		return cached
	}
	isDate := computeIsDateFormat(code)
	numFmtCacheMu.Lock()
	if len(numFmtIsDateCache) < maxNumFmtCacheEntries {
		numFmtIsDateCache[code] = isDate
	}
	numFmtCacheMu.Unlock()
	return isDate
}

func computeIsDateFormat(code string) bool {
	sections := getCachedFormatSections(code)
	for _, sec := range sections {
		_, strippedTagFree := extractSectionColor(stripLocalePrefix(sec))
		stripped := stripQuotedAndBrackets(strippedTagFree)
		if strings.TrimSpace(stripped) == "" || stripped == "@" {
			continue
		}
		if hasNonSubsecondPlaceholders(stripped) {
			continue
		}
		lower := strings.ToLower(stripped)
		if strings.ContainsAny(lower, "ymdhseb") &&
			(strings.Contains(lower, "y") ||
				strings.Contains(lower, "d") ||
				strings.Contains(lower, "h") ||
				strings.Contains(lower, "s") ||
				strings.Contains(lower, "e") ||
				strings.Contains(lower, "m/") ||
				strings.Contains(lower, "/m") ||
				strings.Contains(lower, "-m") ||
				strings.Contains(lower, "m-") ||
				strings.Contains(lower, "mm")) {
			return true
		}
	}
	return false
}

func hasNonSubsecondPlaceholders(stripped string) bool {
	low := strings.ToLower(stripped)
	for i := 0; i < len(low); i++ {
		ch := low[i]
		if ch == '#' || ch == '?' {
			return true
		}
		if ch == '0' {
			// Allow `.0`, `.00`, `.000` only if preceded by `s.` (or `s`) and digits `0`
			if i >= 2 && low[i-1] == '.' && low[i-2] == 's' {
				continue
			}
			j := i - 1
			for j >= 0 && low[j] == '0' {
				j--
			}
			if j >= 1 && low[j] == '.' && low[j-1] == 's' {
				continue
			}
			return true
		}
	}
	return false
}

// FormatCellValue formats a Cell using its style numFmt (and optional date1904 flag).
func FormatCellValue(c *Cell, numFmt string, date1904 bool) (string, string) {
	if c == nil {
		return "", ""
	}
	switch c.Type {
	case CellEmpty:
		return "", ""
	case CellBool:
		if c.Bool {
			return "TRUE", ""
		}
		return "FALSE", ""
	case CellError:
		if c.Raw != "" {
			return c.Raw, ""
		}
		return "#VALUE!", ""
	case CellString:
		rawStr := c.Raw
		if rawStr == "" {
			rawStr = c.Display
		}
		if formatted, colorHex, ok := formatTextCode(rawStr, numFmt); ok {
			return formatted, colorHex
		}
		if c.Display != "" {
			return c.Display, ""
		}
		return c.Raw, ""
	case CellDate, CellNumber:
		text, color := FormatNumber(c.Num, numFmt, date1904)
		return text, color
	default:
		return c.Raw, ""
	}
}

func formatTextCode(val, code string) (string, string, bool) {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" || strings.EqualFold(trimmed, "General") || trimmed == "@" {
		return "", "", false
	}
	secs := splitFormatSections(trimmed)
	var textSec string
	switch {
	case len(secs) >= 4:
		textSec = secs[3]
	case len(secs) == 1 && isTextOnlySection(secs[0]):
		textSec = secs[0]
	default:
		return "", "", false
	}
	colorHex, sec := extractSectionColor(textSec)
	sec = stripLocalePrefix(sec)
	sec = stripConditionBracket(sec)
	var out strings.Builder
	inQuote := false
	for i := 0; i < len(sec); i++ {
		ch := sec[i]
		if ch == '\\' && !inQuote && i+1 < len(sec) {
			out.WriteByte(sec[i+1])
			i++
			continue
		}
		if ch == '"' {
			inQuote = !inQuote
			continue
		}
		if inQuote {
			out.WriteByte(ch)
			continue
		}
		if ch == '_' || ch == '*' {
			if ch == '_' {
				out.WriteByte(' ')
			} else if i+1 < len(sec) && sec[i+1] == ' ' {
				out.WriteByte(' ')
			}
			i++
			continue
		}
		if ch == '@' {
			out.WriteString(val)
			continue
		}
		out.WriteByte(ch)
	}
	return out.String(), colorHex, true
}

// FormatNumber formats a float64 according to an Excel format string.
func FormatNumber(val float64, code string, date1904 bool) (string, string) {
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return "#NUM!", ""
	}
	trimmed := strings.TrimSpace(code)
	if trimmed == "" || strings.EqualFold(trimmed, "General") || trimmed == "@" {
		return formatGeneralFloat(val), ""
	}

	sections := getCachedFormatSections(trimmed)
	sec, useAbs, outOfCond := pickNumericSection(sections, val)
	if outOfCond {
		return "########", ""
	}
	meta := getCachedSectionMeta(sec)
	colorHex := meta.colorHex
	cleanSec := meta.cleanSec

	num := val
	explicitNegLiteral := false
	if useAbs {
		if num < 0 {
			num = -num
		}
		explicitNegLiteral = true
	}

	if meta.isDate {
		return formatDateCode(num, cleanSec, date1904), colorHex
	}

	return formatNumericSection(num, cleanSec, explicitNegLiteral), colorHex
}

func getCachedFormatSections(trimmed string) []string {
	numFmtCacheMu.RLock()
	secs, ok := numFmtSectionsCache[trimmed]
	numFmtCacheMu.RUnlock()
	if ok {
		return secs
	}
	secs = splitFormatSections(trimmed)
	numFmtCacheMu.Lock()
	if len(numFmtSectionsCache) < maxNumFmtCacheEntries {
		numFmtSectionsCache[trimmed] = secs
	}
	numFmtCacheMu.Unlock()
	return secs
}

func getCachedSectionMeta(sec string) cachedSecMeta {
	numFmtCacheMu.RLock()
	meta, ok := numFmtSecMetaCache[sec]
	numFmtCacheMu.RUnlock()
	if ok {
		return meta
	}
	colorHex, s := extractSectionColor(sec)
	s = stripLocalePrefix(s)
	meta = cachedSecMeta{
		colorHex: colorHex,
		cleanSec: s,
		isDate:   computeIsDateFormat(s),
	}
	numFmtCacheMu.Lock()
	if len(numFmtSecMetaCache) < maxNumFmtCacheEntries {
		numFmtSecMetaCache[sec] = meta
	}
	numFmtCacheMu.Unlock()
	return meta
}

func formatGeneralFloat(val float64) string {
	if val == 0 {
		return "0"
	}
	absVal := math.Abs(val)
	if absVal >= 1e11 || (absVal > 0 && absVal < 1e-9) {
		return strconv.FormatFloat(val, 'E', 5, 64)
	}
	s := strconv.FormatFloat(val, 'f', -1, 64)
	if len(s) > 13 {
		rounded := strconv.FormatFloat(val, 'G', 10, 64)
		if len(rounded) < len(s) {
			s = rounded
		}
	}
	return s
}

func firstNumSection(code string) string {
	secs := splitFormatSections(code)
	if len(secs) > 0 {
		return secs[0]
	}
	return code
}

func splitFormatSections(code string) []string {
	var sections []string
	var cur strings.Builder
	inQuote := false
	escaped := false
	for i := 0; i < len(code); i++ {
		ch := code[i]
		if escaped {
			cur.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' && !inQuote {
			cur.WriteByte(ch)
			escaped = true
			continue
		}
		if ch == '"' {
			inQuote = !inQuote
			cur.WriteByte(ch)
			continue
		}
		if ch == ';' && !inQuote {
			sections = append(sections, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	sections = append(sections, cur.String())
	return sections
}

func isTextOnlySection(sec string) bool {
	stripped := stripQuotedAndBrackets(sec)
	return strings.ContainsRune(stripped, '@') && !strings.ContainsAny(stripped, "0#?ymdhsYMDHS")
}

func pickNumericSection(sections []string, val float64) (sec string, useAbs bool, outOfCond bool) {
	if len(sections) == 0 {
		return "General", false, false
	}

	// Exclude trailing text section (`@` without number/date placeholders) from numeric selection
	numSecs := sections
	if len(sections) > 1 && isTextOnlySection(sections[len(sections)-1]) {
		numSecs = sections[:len(sections)-1]
	}
	if len(numSecs) == 0 {
		return "General", false, false
	}

	// Check explicit condition brackets (`[>x]`, `[<x]`, etc.)
	hasAnyCond := false
	unconditionalFallback := -1
	for idx := 0; idx < len(numSecs); idx++ {
		matched, hasCond, op := matchSectionCondition(numSecs[idx], val)
		if hasCond {
			hasAnyCond = true
			if matched {
				absFlag := val < 0 && (op == "<" || op == "<=" || op == "=")
				return stripConditionBracket(numSecs[idx]), absFlag, false
			}
		} else if unconditionalFallback < 0 {
			unconditionalFallback = idx
		}
	}
	if hasAnyCond {
		if unconditionalFallback >= 0 {
			return numSecs[unconditionalFallback], val < 0 && len(numSecs) > 1, false
		}
		return "", false, true
	}

	switch len(numSecs) {
	case 1:
		return numSecs[0], false, false
	case 2:
		if val < 0 {
			return numSecs[1], true, false
		}
		return numSecs[0], false, false
	default:
		if val < 0 {
			return numSecs[1], true, false
		}
		if val == 0 {
			return numSecs[2], false, false
		}
		return numSecs[0], false, false
	}
}

func matchSectionCondition(sec string, val float64) (matched bool, hasCond bool, matchedOp string) {
	inQuote := false
	for i := 0; i < len(sec); i++ {
		if sec[i] == '\\' && !inQuote && i+1 < len(sec) {
			i++
			continue
		}
		if sec[i] == '"' {
			inQuote = !inQuote
			continue
		}
		if inQuote {
			continue
		}
		if sec[i] == '[' {
			end := strings.IndexByte(sec[i:], ']')
			if end < 0 {
				break
			}
			inner := strings.TrimSpace(sec[i+1 : i+end])
			for _, op := range []string{">=", "<=", "<>", ">", "<", "="} {
				if strings.HasPrefix(inner, op) {
					rhs, err := strconv.ParseFloat(strings.TrimSpace(inner[len(op):]), 64)
					if err == nil {
						switch op {
						case ">=":
							return val >= rhs, true, op
						case "<=":
							return val <= rhs, true, op
						case "<>":
							return val != rhs, true, op
						case ">":
							return val > rhs, true, op
						case "<":
							return val < rhs, true, op
						case "=":
							return val == rhs, true, op
						}
					}
				}
			}
			i += end
		}
	}
	return false, false, ""
}

func stripConditionBracket(sec string) string {
	var out strings.Builder
	inQuote := false
	for i := 0; i < len(sec); i++ {
		if sec[i] == '\\' && !inQuote && i+1 < len(sec) {
			out.WriteByte(sec[i])
			out.WriteByte(sec[i+1])
			i++
			continue
		}
		if sec[i] == '"' {
			inQuote = !inQuote
			out.WriteByte(sec[i])
			continue
		}
		if !inQuote && sec[i] == '[' {
			if end := strings.IndexByte(sec[i:], ']'); end >= 0 {
				inner := strings.TrimSpace(sec[i+1 : i+end])
				if strings.HasPrefix(inner, ">") || strings.HasPrefix(inner, "<") || strings.HasPrefix(inner, "=") {
					i += end
					continue
				}
			}
		}
		out.WriteByte(sec[i])
	}
	return out.String()
}

func extractSectionColor(sec string) (string, string) {
	if !strings.ContainsRune(sec, '[') {
		return "", sec
	}
	var out strings.Builder
	colorHex := ""
	inQuote := false
	for i := 0; i < len(sec); i++ {
		if sec[i] == '"' {
			inQuote = !inQuote
		}
		if sec[i] == '[' && !inQuote {
			if end := strings.IndexByte(sec[i:], ']'); end >= 0 {
				tag := strings.TrimSpace(sec[i+1 : i+end])
				low := strings.ToLower(tag)
				if c, ok := excelSectionColorMap[low]; ok {
					colorHex = c
					i += end
					continue
				}
				if strings.HasPrefix(low, "color") {
					if idx, err := strconv.Atoi(strings.TrimSpace(low[5:])); err == nil && idx >= 1 && idx <= 56 {
						colorHex = formatRGB(ExcelIndexedPalette[idx+7])
						i += end
						continue
					}
				}
			}
		}
		out.WriteByte(sec[i])
	}
	return colorHex, out.String()
}

func stripLocalePrefix(sec string) string {
	var out strings.Builder
	inQuote := false
	for i := 0; i < len(sec); i++ {
		ch := sec[i]
		if ch == '"' {
			inQuote = !inQuote
			out.WriteByte(ch)
			continue
		}
		if ch == '[' && !inQuote {
			if end := strings.IndexByte(sec[i:], ']'); end >= 0 {
				tag := sec[i+1 : i+end]
				if strings.HasPrefix(tag, "$") {
					// Wrap currency glyph in quotes so codes like `USD`, `JPY`, `CHF` cannot be misclassified as date tokens!
					cur := tag[1:]
					if dash := strings.IndexByte(cur, '-'); dash >= 0 {
						cur = cur[:dash]
					}
					if cur != "" {
						out.WriteByte('"')
						out.WriteString(strings.ReplaceAll(cur, `"`, ""))
						out.WriteByte('"')
					}
					i += end
					continue
				}
				low := strings.ToLower(tag)
				if low == "h" || low == "hh" || low == "m" || low == "mm" || low == "s" || low == "ss" {
					out.WriteString(sec[i : i+end+1])
					i += end
					continue
				}
				i += end
				continue
			}
		}
		out.WriteByte(ch)
	}
	return out.String()
}

func stripQuotedAndBrackets(sec string) string {
	var out strings.Builder
	inQuote := false
	escaped := false
	for i := 0; i < len(sec); i++ {
		ch := sec[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && !inQuote {
			escaped = true
			continue
		}
		if ch == '"' {
			inQuote = !inQuote
			continue
		}
		if inQuote {
			continue
		}
		if ch == '[' {
			if end := strings.IndexByte(sec[i:], ']'); end >= 0 {
				tag := strings.ToLower(sec[i+1 : i+end])
				if tag == "h" || tag == "hh" || tag == "m" || tag == "mm" || tag == "s" || tag == "ss" {
					out.WriteString(tag)
				}
				i += end
				continue
			}
		}
		if ch == '_' || ch == '*' {
			if i+1 < len(sec) {
				i++
			}
			continue
		}
		out.WriteByte(ch)
	}
	return out.String()
}

func formatDateCode(serial float64, sec string, date1904 bool) string {
	t, ok := SerialToTime(serial, date1904)
	if !ok {
		return "########"
	}
	wholeSerial := math.Floor(serial + 1e-11)
	is1900Jan0 := !date1904 && wholeSerial == 0
	is1900Feb29 := !date1904 && wholeSerial == 60
	weekday := t.Weekday()
	if !date1904 && wholeSerial <= 60 {
		// Excel's fictitious 1900-02-29 makes serials 0..60 shift one weekday back relative to real Gregorian dates before 1900-03-01.
		weekday = time.Weekday((int(t.Weekday()) + 6) % 7)
	}
	totalMS := int64(math.Round(serial * 86400 * 1000))
	if totalMS < 0 {
		totalMS = 0
	}

	lower := strings.ToLower(sec)
	hasAMPM := strings.Contains(lower, "am/pm") || strings.Contains(lower, "a/p")

	yearVal := t.Year()
	dayVal := t.Day()
	monthVal := int(t.Month())
	monthName := t.Month().String()
	if is1900Jan0 {
		yearVal = 1900
		monthVal = 1
		monthName = "January"
		dayVal = 0
	} else if is1900Feb29 {
		dayVal = 29
		monthVal = 2
		monthName = "February"
	} else if strings.Contains(lower, "b2") {
		// Kuwaiti/Islamic tabular calendar conversion when B2 modifier is active.
		hy, hm, hd := gregorianToHijriTabular(yearVal, monthVal, dayVal)
		yearVal, monthVal, dayVal = hy, hm, hd
	}

	var out strings.Builder
	out.Grow(len(sec) + 8)
	inQuote := false
	lastWasHour := false

	for i := 0; i < len(sec); {
		ch := sec[i]
		if ch == '\\' && !inQuote && i+1 < len(sec) {
			out.WriteByte(sec[i+1])
			i += 2
			continue
		}
		if ch == '"' {
			inQuote = !inQuote
			i++
			continue
		}
		if inQuote {
			out.WriteByte(ch)
			i++
			continue
		}
		if ch == '_' || ch == '*' {
			if ch == '_' {
				out.WriteByte(' ')
			} else if ch == '*' && i+1 < len(sec) {
				out.WriteByte(sec[i+1])
			}
			if i+1 < len(sec) {
				i += 2
			} else {
				i++
			}
			continue
		}
		if ch == '[' {
			if end := strings.IndexByte(sec[i:], ']'); end >= 0 {
				tag := lower[i+1 : i+end]
				switch tag {
				case "h", "hh":
					hours := totalMS / 3600000
					if tag == "hh" && hours < 10 {
						writeFixedDigits(&out, hours, 2)
					} else {
						out.WriteString(strconv.FormatInt(hours, 10))
					}
					lastWasHour = true
				case "m", "mm":
					mins := totalMS / 60000
					if tag == "mm" && mins < 10 {
						writeFixedDigits(&out, mins, 2)
					} else {
						out.WriteString(strconv.FormatInt(mins, 10))
					}
					lastWasHour = false
				case "s", "ss":
					secs := totalMS / 1000
					if tag == "ss" && secs < 10 {
						writeFixedDigits(&out, secs, 2)
					} else {
						out.WriteString(strconv.FormatInt(secs, 10))
					}
					lastWasHour = false
				}
				i += end + 1
				continue
			}
		}

		lowRest := lower[i:]

		switch {
		case strings.HasPrefix(lowRest, "am/pm"):
			if t.Hour() >= 12 {
				out.WriteString("PM")
			} else {
				out.WriteString("AM")
			}
			i += 5
			continue
		case strings.HasPrefix(lowRest, "a/p"):
			if t.Hour() >= 12 {
				out.WriteByte('P')
			} else {
				out.WriteByte('A')
			}
			i += 3
			continue
		case strings.HasPrefix(lowRest, "b1"), strings.HasPrefix(lowRest, "b2"):
			i += 2
			continue
		case strings.HasPrefix(lowRest, "eeee"), strings.HasPrefix(lowRest, "yyyy"):
			writeFixedDigits(&out, int64(yearVal), 4)
			lastWasHour = false
			i += 4
			continue
		case strings.HasPrefix(lowRest, "ee"), strings.HasPrefix(lowRest, "yy"):
			writeFixedDigits(&out, int64(yearVal%100), 2)
			lastWasHour = false
			i += 2
			continue
		case ch == 'e' || ch == 'E':
			out.WriteString(strconv.Itoa(yearVal))
			lastWasHour = false
			i++
			continue
		case strings.HasPrefix(lowRest, "mmmmm"):
			out.WriteByte(monthName[0])
			lastWasHour = false
			i += 5
			continue
		case strings.HasPrefix(lowRest, "mmmm"):
			out.WriteString(monthName)
			lastWasHour = false
			i += 4
			continue
		case strings.HasPrefix(lowRest, "mmm"):
			out.WriteString(monthName[:3])
			lastWasHour = false
			i += 3
			continue
		case strings.HasPrefix(lowRest, "dddd"):
			out.WriteString(weekday.String())
			lastWasHour = false
			i += 4
			continue
		case strings.HasPrefix(lowRest, "ddd"):
			out.WriteString(weekday.String()[:3])
			lastWasHour = false
			i += 3
			continue
		case strings.HasPrefix(lowRest, "dd"):
			writeFixedDigits(&out, int64(dayVal), 2)
			lastWasHour = false
			i += 2
			continue
		case ch == 'd' || ch == 'D':
			out.WriteString(strconv.Itoa(dayVal))
			lastWasHour = false
			i++
			continue
		case strings.HasPrefix(lowRest, "hh"):
			hr := t.Hour()
			if hasAMPM {
				hr %= 12
				if hr == 0 {
					hr = 12
				}
			}
			writeFixedDigits(&out, int64(hr), 2)
			lastWasHour = true
			i += 2
			continue
		case ch == 'h' || ch == 'H':
			hr := t.Hour()
			if hasAMPM {
				hr %= 12
				if hr == 0 {
					hr = 12
				}
			}
			out.WriteString(strconv.Itoa(hr))
			lastWasHour = true
			i++
			continue
		case strings.HasPrefix(lowRest, "ss"):
			writeFixedDigits(&out, int64(t.Second()), 2)
			i += 2
			i = appendSubSeconds(&out, sec, i, t.Nanosecond())
			lastWasHour = false
			continue
		case ch == 's' || ch == 'S':
			out.WriteString(strconv.Itoa(t.Second()))
			i++
			i = appendSubSeconds(&out, sec, i, t.Nanosecond())
			lastWasHour = false
			continue
		case strings.HasPrefix(lowRest, "mm"):
			isMinute := lastWasHour || nextNonSepIsSec(sec, i+2)
			if isMinute {
				writeFixedDigits(&out, int64(t.Minute()), 2)
			} else {
				writeFixedDigits(&out, int64(monthVal), 2)
			}
			lastWasHour = false
			i += 2
			continue
		case ch == 'm' || ch == 'M':
			isMinute := lastWasHour || nextNonSepIsSec(sec, i+1)
			if isMinute {
				out.WriteString(strconv.Itoa(t.Minute()))
			} else {
				out.WriteString(strconv.Itoa(monthVal))
			}
			lastWasHour = false
			i++
			continue
		}

		out.WriteByte(ch)
		i++
	}
	return out.String()
}

func appendSubSeconds(out *strings.Builder, sec string, idx int, nsec int) int {
	if idx >= len(sec) || sec[idx] != '.' {
		return idx
	}
	z := idx + 1
	for z < len(sec) && sec[z] == '0' {
		z++
	}
	prec := z - (idx + 1)
	if prec <= 0 {
		return idx
	}
	if prec > 3 {
		prec = 3
	}
	ms := (nsec + 500000) / 1000000
	if ms > 999 {
		ms = 999
	}
	frac := fmt.Sprintf("%03d", ms)
	out.WriteByte('.')
	out.WriteString(frac[:prec])
	return z
}

func nextNonSepIsSec(sec string, idx int) bool {
	for i := idx; i < len(sec); i++ {
		ch := sec[i]
		if ch == ':' || ch == ' ' {
			continue
		}
		return ch == 's' || ch == 'S'
	}
	return false
}

func formatNumericSection(val float64, sec string, suppressMinus bool) string {
	clean := stripQuotedAndBrackets(sec)
	if strings.EqualFold(strings.TrimSpace(clean), "general") || strings.TrimSpace(clean) == "" {
		if strings.TrimSpace(sec) != "" && clean != sec {
			return renderPlainLiterals(sec)
		}
		return formatGeneralFloat(val)
	}
	// If no `0` or `#` placeholders (e.g., accounting zero `_("$"* "-"??_)`), treat as literal text.
	if !strings.ContainsAny(clean, "0#") {
		return renderPlainLiterals(sec)
	}

	// Scientific notation check
	if strings.Contains(clean, "E+") || strings.Contains(clean, "E-") || strings.Contains(clean, "e+") || strings.Contains(clean, "e-") {
		return formatScientific(val, sec, clean)
	}

	// Fraction check (only when `/` is outside quotes)
	if strings.Contains(clean, "/") {
		return formatFraction(val, sec, clean)
	}

	// Percentage scaling: count unquoted `%`
	pctCount := strings.Count(clean, "%")
	scaled := val
	for k := 0; k < pctCount; k++ {
		scaled *= 100
	}

	// Trailing comma scaling (each trailing comma divides by 1000)
	scaleCommas := countTrailingScaleCommas(clean)
	for k := 0; k < scaleCommas; k++ {
		scaled /= 1000.0
	}

	// Special digit-mask formats like `000-00-0000` or `(000) 000-0000`
	if !strings.ContainsRune(clean, '.') && hasNonCommaMaskSeparators(clean) {
		return formatMaskedInteger(scaled, sec, suppressMinus)
	}

	useGrouping := hasInternalGroupingComma(clean)
	intClean, decClean, hasDot := strings.Cut(clean, ".")
	decDigits, minIntDigits := analyzePlaceholders(clean)

	neg := !suppressMinus && scaled < 0
	absVal := math.Abs(scaled)
	rounded := roundExcelDecimalHalfUp(absVal, decDigits)
	intPart, fracPart, _ := strings.Cut(rounded, ".")

	for len(intPart) < minIntDigits {
		intPart = "0" + intPart
	}
	if intPart == "0" && !hasZeroBeforeDecimal(clean) && decDigits > 0 {
		intPart = ""
	}
	if useGrouping && len(intPart) > 3 {
		intPart = insertCommas(intPart)
	}
	intQSlots := strings.Count(intClean, "?") + strings.Count(intClean, "0") + strings.Count(intClean, "#")
	if strings.Contains(intClean, "?") && len(intPart) < intQSlots {
		intPart = strings.Repeat(" ", intQSlots-len(intPart)) + intPart
	}

	// Trim trailing optional '#' zeros in fractional part while retaining required '0' digits,
	// and replace trailing '?' insignificant zeros with spaces.
	if hasDot && len(fracPart) > 0 {
		minReqDec := strings.LastIndexByte(decClean, '0') + 1
		minQDec := strings.LastIndexByte(decClean, '?') + 1
		trimTo := minReqDec
		if minQDec > trimTo {
			trimTo = minQDec
		}
		for len(fracPart) > trimTo && strings.HasSuffix(fracPart, "0") {
			fracPart = fracPart[:len(fracPart)-1]
		}
		if minQDec > minReqDec && len(fracPart) > minReqDec {
			b := []byte(fracPart)
			for idx := len(b) - 1; idx >= minReqDec; idx-- {
				if b[idx] == '0' && idx < len(decClean) && decClean[idx] == '?' {
					b[idx] = ' '
				} else {
					break
				}
			}
			fracPart = string(b)
		}
	}

	numStr := intPart
	if len(fracPart) > 0 {
		numStr += "." + fracPart
	}

	rendered := spliceFormattedNumber(sec, numStr)
	if neg {
		return "-" + rendered
	}
	return rendered
}

func hasNonCommaMaskSeparators(clean string) bool {
	first := strings.IndexAny(clean, "0#?")
	last := strings.LastIndexAny(clean, "0#?")
	if first < 0 || last <= first {
		return false
	}
	for i := first + 1; i < last; i++ {
		ch := clean[i]
		if ch != '0' && ch != '#' && ch != '?' && ch != ',' {
			return true
		}
	}
	return false
}

func formatMaskedInteger(val float64, sec string, suppressMinus bool) string {
	neg := !suppressMinus && val < 0
	digits := strconv.FormatInt(int64(math.Round(math.Abs(val))), 10)

	// Walk section right-to-left replacing digit slots `0`/`#`/`?`
	type tok struct {
		isSlot bool
		req    bool
		ch     byte
	}
	var toks []tok
	inQuote := false
	for i := 0; i < len(sec); i++ {
		ch := sec[i]
		if ch == '\\' && !inQuote && i+1 < len(sec) {
			toks = append(toks, tok{ch: sec[i+1]})
			i++
			continue
		}
		if ch == '"' {
			inQuote = !inQuote
			continue
		}
		if inQuote {
			toks = append(toks, tok{ch: ch})
			continue
		}
		if ch == '_' || ch == '*' {
			if ch == '_' {
				toks = append(toks, tok{ch: ' '})
			}
			i++
			continue
		}
		if ch == '0' || ch == '#' || ch == '?' {
			toks = append(toks, tok{isSlot: true, req: ch == '0'})
			continue
		}
		toks = append(toks, tok{ch: ch})
	}

	slotIndices := make([]int, 0, len(toks))
	for i, tk := range toks {
		if tk.isSlot {
			slotIndices = append(slotIndices, i)
		}
	}
	if len(slotIndices) == 0 {
		return digits
	}

	firstSlot := slotIndices[0]
	outToks := make([]string, len(toks))
	dIdx := len(digits) - 1
	for s := len(slotIndices) - 1; s >= 0; s-- {
		pos := slotIndices[s]
		if dIdx >= 0 {
			if pos == firstSlot && dIdx > 0 {
				// Prepend any remaining overflow digits at leftmost slot
				outToks[pos] = digits[:dIdx+1]
				dIdx = -1
			} else {
				outToks[pos] = string(digits[dIdx])
				dIdx--
			}
		} else if toks[pos].req {
			outToks[pos] = "0"
		}
	}
	for i, tk := range toks {
		if !tk.isSlot {
			outToks[i] = string(tk.ch)
		}
	}
	res := strings.Join(outToks, "")
	if neg {
		return "-" + res
	}
	return res
}

func renderPlainLiterals(sec string) string {
	var out strings.Builder
	inQuote := false
	for i := 0; i < len(sec); i++ {
		ch := sec[i]
		if ch == '\\' && !inQuote && i+1 < len(sec) {
			out.WriteByte(sec[i+1])
			i++
			continue
		}
		if ch == '"' {
			inQuote = !inQuote
			continue
		}
		if inQuote {
			out.WriteByte(ch)
			continue
		}
		if ch == '_' || ch == '*' {
			if ch == '_' {
				out.WriteByte(' ')
			} else if ch == '*' && i+1 < len(sec) {
				out.WriteByte(sec[i+1])
			}
			i++
			continue
		}
		if ch == '?' {
			out.WriteByte(' ')
			continue
		}
		if ch == '@' {
			continue
		}
		out.WriteByte(ch)
	}
	return strings.TrimSpace(out.String())
}

func countTrailingScaleCommas(clean string) int {
	lastDigit := strings.LastIndexAny(clean, "0#?")
	if lastDigit < 0 {
		return 0
	}
	count := 0
	for i := lastDigit + 1; i < len(clean); i++ {
		if clean[i] == ',' {
			count++
		} else if clean[i] != ' ' {
			break
		}
	}
	return count
}

func hasInternalGroupingComma(clean string) bool {
	lastDigit := strings.LastIndexAny(clean, "0#?")
	for i := 0; i < lastDigit; i++ {
		if clean[i] == ',' {
			return true
		}
	}
	return false
}

func hasZeroBeforeDecimal(clean string) bool {
	intClean, _, _ := strings.Cut(clean, ".")
	return strings.ContainsRune(intClean, '0')
}

func analyzePlaceholders(clean string) (decDigits int, minIntDigits int) {
	intClean, decClean, hasDot := strings.Cut(clean, ".")
	for i := 0; i < len(intClean); i++ {
		if intClean[i] == '0' {
			minIntDigits++
		}
	}
	if minIntDigits == 0 && strings.ContainsAny(intClean, "#?") {
		if !hasDot {
			minIntDigits = 1
		}
	}
	if hasDot {
		for i := 0; i < len(decClean); i++ {
			if decClean[i] == '0' || decClean[i] == '#' || decClean[i] == '?' {
				decDigits++
			}
		}
	}
	return decDigits, minIntDigits
}

func insertCommas(digits string) string {
	n := len(digits)
	if n <= 3 {
		return digits
	}
	var out strings.Builder
	rem := n % 3
	if rem > 0 {
		out.WriteString(digits[:rem])
		if n > rem {
			out.WriteByte(',')
		}
	}
	for i := rem; i < n; i += 3 {
		if i > rem {
			out.WriteByte(',')
		}
		out.WriteString(digits[i : i+3])
	}
	return out.String()
}

func spliceFormattedNumber(sec string, numStr string) string {
	var out strings.Builder
	inQuote := false
	replacedNum := false

	for i := 0; i < len(sec); i++ {
		ch := sec[i]
		if ch == '\\' && !inQuote && i+1 < len(sec) {
			out.WriteByte(sec[i+1])
			i++
			continue
		}
		if ch == '"' {
			inQuote = !inQuote
			continue
		}
		if inQuote {
			out.WriteByte(ch)
			continue
		}
		if ch == '_' || ch == '*' {
			if ch == '_' {
				out.WriteByte(' ')
			} else if ch == '*' && i+1 < len(sec) {
				out.WriteByte(sec[i+1])
			}
			i++
			continue
		}
		isNumTok := ch == '0' || ch == '#' || ch == '?' || ch == '.' || ch == ','
		if isNumTok {
			if !replacedNum {
				out.WriteString(numStr)
				replacedNum = true
			}
			continue
		}
		out.WriteByte(ch)
	}
	if !replacedNum {
		return numStr
	}
	return out.String()
}

func formatScientific(val float64, sec, clean string) string {
	eIdx := strings.IndexAny(clean, "Ee")
	if eIdx < 0 {
		return formatGeneralFloat(val)
	}
	mant := clean[:eIdx]
	expPart := clean[eIdx+1:]
	showPlus := strings.HasPrefix(expPart, "+")
	expMinDigits := 0
	for i := 0; i < len(expPart); i++ {
		if expPart[i] == '0' {
			expMinDigits++
		}
	}
	if expMinDigits < 1 {
		expMinDigits = 1
	}

	// Engineering notation if integer part of mantissa has multiple `#` / `0` / `?` slots (`##0.0E+0` or `##.0E+0`)
	intMant, _, _ := strings.Cut(mant, ".")
	engWidth := strings.Count(intMant, "0") + strings.Count(intMant, "#") + strings.Count(intMant, "?")
	decDigits, _ := analyzePlaceholders(mant)

	var core string
	if engWidth >= 2 && val != 0 {
		absV := math.Abs(val)
		exp3 := int(math.Floor(math.Log10(absV)/3.0)) * 3
		scaled := absV / math.Pow10(exp3)
		scaledStr := roundExcelDecimalHalfUp(scaled, decDigits)
		// Carry exponent when rounding pushes a 3-digit engineering mantissa to 1000+ (e.g. 999.99 -> 1.0E+3).
		intDigits := scaledStr
		if dot := strings.IndexByte(scaledStr, '.'); dot >= 0 {
			intDigits = scaledStr[:dot]
		}
		if len(intDigits) > 3 {
			exp3 += 3
			scaled = absV / math.Pow10(exp3)
			scaledStr = strconv.FormatFloat(scaled, 'f', decDigits, 64)
		}
		sign := ""
		if val < 0 {
			sign = "-"
		}
		expSign := ""
		if exp3 < 0 {
			expSign = "-"
			exp3 = -exp3
		} else if showPlus {
			expSign = "+"
		}
		core = fmt.Sprintf("%s%sE%s%0*d", sign, scaledStr, expSign, expMinDigits, exp3)
	} else {
		raw := strconv.FormatFloat(val, 'E', decDigits, 64)
		// Adjust exponent padding & E- sign if needed
		if ePos := strings.IndexByte(raw, 'E'); ePos >= 0 {
			eVal, err := strconv.Atoi(raw[ePos+1:])
			if err == nil {
				eSign := ""
				if eVal < 0 {
					eSign = "-"
					eVal = -eVal
				} else if showPlus {
					eSign = "+"
				}
				core = fmt.Sprintf("%sE%s%0*d", raw[:ePos], eSign, expMinDigits, eVal)
			} else {
				core = raw
			}
		} else {
			core = raw
		}
	}
	return spliceScientificOrFraction(sec, core)
}

func approximateFraction(frac float64, maxDen int) (int, int) {
	if math.IsNaN(frac) || frac <= 0 || !isFiniteFloat(frac) || maxDen <= 1 {
		return int(math.Round(frac)), 1
	}
	p0, q0 := 0, 1
	p1, q1 := 1, 0
	r := frac
	for iter := 0; iter < 64; iter++ {
		aF := math.Floor(r)
		if aF > 1e12 {
			break
		}
		a := int(aF)
		q2 := a*q1 + q0
		if q2 > maxDen {
			break
		}
		p2 := a*p1 + p0
		p0, q0 = p1, q1
		p1, q1 = p2, q2
		rem := r - aF
		if rem < 1e-12 {
			break
		}
		r = 1.0 / rem
	}
	if q1 == 0 {
		return int(math.Round(frac)), 1
	}
	k := (maxDen - q0) / q1
	pb, qb := p0+k*p1, q0+k*q1
	errA := math.Abs(float64(p1)/float64(q1) - frac)
	if qb > 0 && math.Abs(float64(pb)/float64(qb)-frac) < errA-1e-12 {
		return pb, qb
	}
	return p1, q1
}

func fractionHasWholePlaceholder(clean string) bool {
	slashIdx := strings.IndexByte(clean, '/')
	if slashIdx <= 0 {
		return false
	}
	before := clean[:slashIdx]
	isPh := func(b byte) bool { return b == '0' || b == '#' || b == '?' }
	i := len(before) - 1
	for i >= 0 && !isPh(before[i]) {
		i--
	}
	for i >= 0 && isPh(before[i]) {
		i--
	}
	for ; i >= 0; i-- {
		if isPh(before[i]) {
			return true
		}
	}
	return false
}

func formatFraction(val float64, sec, clean string) string {
	neg := val < 0
	absVal := math.Abs(val)
	whole := math.Floor(absVal)
	frac := absVal - whole

	parts := strings.Split(clean, "/")
	hasWhole := fractionHasWholePlaceholder(clean)
	if !hasWhole {
		frac = absVal
		whole = 0
	}

	bestNum, bestDen := 0, 1
	fixedDen := 0
	if len(parts) == 2 {
		denTok := strings.TrimSpace(parts[1])
		if parsedDen, err := strconv.Atoi(denTok); err == nil && parsedDen > 0 {
			fixedDen = parsedDen
		}
	}

	if fixedDen > 0 {
		bestDen = fixedDen
		bestNum = int(math.Round(frac * float64(fixedDen)))
	} else {
		maxDen := 99
		if len(parts) == 2 {
			qCount := strings.Count(parts[1], "?") + strings.Count(parts[1], "0") + strings.Count(parts[1], "#")
			switch {
			case qCount <= 1:
				maxDen = 9
			case qCount == 2:
				maxDen = 99
			case qCount == 3:
				maxDen = 999
			case qCount == 4:
				maxDen = 9999
			case qCount == 5:
				maxDen = 99999
			default:
				maxDen = 999999
			}
		}
		bestNum, bestDen = approximateFraction(frac, maxDen)
	}

	if hasWhole && bestNum == bestDen {
		whole++
		bestNum = 0
	}
	numMinDigits, denMinDigits := 0, 0
	if len(parts) == 2 {
		_, numSpec, hasSp := strings.Cut(parts[0], " ")
		if !hasSp {
			numSpec = parts[0]
		}
		numMinDigits = strings.Count(numSpec, "0")
		denMinDigits = strings.Count(parts[1], "0")
	}
	fmtNum := strconv.Itoa(bestNum)
	for len(fmtNum) < numMinDigits {
		fmtNum = "0" + fmtNum
	}
	fmtDen := strconv.Itoa(bestDen)
	for len(fmtDen) < denMinDigits {
		fmtDen = "0" + fmtDen
	}
	prefix := ""
	if neg {
		prefix = "-"
	}
	var core string
	if bestNum == 0 {
		if hasWhole {
			core = fmt.Sprintf("%s%.0f", prefix, whole)
		} else {
			core = "0"
		}
	} else if hasWhole && whole > 0 {
		core = fmt.Sprintf("%s%.0f %s/%s", prefix, whole, fmtNum, fmtDen)
	} else {
		core = fmt.Sprintf("%s%s/%s", prefix, fmtNum, fmtDen)
	}
	return spliceScientificOrFraction(sec, core)
}

func spliceScientificOrFraction(sec, core string) string {
	var out strings.Builder
	inQuote := false
	replaced := false
	inPlaceholder := false
	for i := 0; i < len(sec); i++ {
		ch := sec[i]
		if ch == '\\' && !inQuote && i+1 < len(sec) {
			inPlaceholder = false
			out.WriteByte(sec[i+1])
			i++
			continue
		}
		if ch == '"' {
			inQuote = !inQuote
			inPlaceholder = false
			continue
		}
		if inQuote {
			out.WriteByte(ch)
			continue
		}
		if ch == '_' || ch == '*' {
			if ch == '_' {
				out.WriteByte(' ')
			} else if ch == '*' && i+1 < len(sec) {
				out.WriteByte(sec[i+1])
			}
			i++
			continue
		}
		isTok := ch == '0' || ch == '#' || ch == '?' || ch == '.' || ch == ',' || ch == '/' || ch == 'E' || ch == 'e' || (inPlaceholder && (ch == '+' || ch == '-' || (ch >= '0' && ch <= '9')))
		if isTok || (inPlaceholder && ch == ' ') {
			if !replaced {
				out.WriteString(core)
				replaced = true
			}
			inPlaceholder = true
			continue
		}
		inPlaceholder = false
		out.WriteByte(ch)
	}
	if !replaced {
		return core
	}
	return out.String()
}

// roundExcelDecimalHalfUp converts binary float64 to Excel's 15 significant decimal digits
// before performing decimal half-away-from-zero rounding (e.g. 1.005 with decDigits=2 -> "1.01").
func roundExcelDecimalHalfUp(absVal float64, decDigits int) string {
	if decDigits < 0 {
		decDigits = 0
	}
	if decDigits > 15 {
		decDigits = 15
	}
	if absVal == 0 || !isFiniteFloat(absVal) {
		return strconv.FormatFloat(absVal, 'f', decDigits, 64)
	}
	g := strconv.FormatFloat(absVal, 'g', 15, 64)
	mant, expStr, hasExp := strings.Cut(g, "e")
	if !hasExp {
		mant, expStr, hasExp = strings.Cut(g, "E")
	}
	intStr, fracStr, _ := strings.Cut(mant, ".")
	digits := intStr + fracStr
	dotPos := len(intStr)
	if hasExp {
		expVal, err := strconv.Atoi(expStr)
		if err != nil {
			return strconv.FormatFloat(absVal, 'f', decDigits, 64)
		}
		dotPos += expVal
	}
	var normInt, normFrac string
	if dotPos <= 0 {
		normInt = "0"
		normFrac = strings.Repeat("0", -dotPos) + digits
	} else if dotPos >= len(digits) {
		normInt = digits + strings.Repeat("0", dotPos-len(digits))
		normFrac = ""
	} else {
		normInt = digits[:dotPos]
		normFrac = digits[dotPos:]
	}
	normInt = strings.TrimLeft(normInt, "0")
	if normInt == "" {
		normInt = "0"
	}
	for len(normFrac) < decDigits+1 {
		normFrac += "0"
	}
	roundUp := normFrac[decDigits] >= '5'
	fracBuf := []byte(normFrac[:decDigits])
	intBuf := []byte(normInt)
	if roundUp {
		carry := true
		for i := len(fracBuf) - 1; i >= 0 && carry; i-- {
			if fracBuf[i] == '9' {
				fracBuf[i] = '0'
			} else {
				fracBuf[i]++
				carry = false
			}
		}
		for i := len(intBuf) - 1; i >= 0 && carry; i-- {
			if intBuf[i] == '9' {
				intBuf[i] = '0'
			} else {
				intBuf[i]++
				carry = false
			}
		}
		if carry {
			intBuf = append([]byte{'1'}, intBuf...)
		}
	}
	if decDigits == 0 {
		return string(intBuf)
	}
	return string(intBuf) + "." + string(fracBuf)
}

func gregorianToHijriTabular(y, m, d int) (int, int, int) {
	if m < 3 {
		y--
		m += 12
	}
	a := y / 100
	b := 2 - a + (a / 4)
	if y < 1583 {
		b = 0
	}
	jd := int(math.Floor(365.25*float64(y+4716))) + int(math.Floor(30.6001*float64(m+1))) + d + b - 1524
	l := jd - 1948440 + 10632
	n := (l - 1) / 10631
	l = l - 10631*n + 354
	j := ((10985 - l) / 5316) * ((50 * l) / 17719) + (l/5670)*((43*l)/15238)
	l = l - ((30-j)/15)*((17719*j)/50) - (j/16)*((15238*j)/43) + 29
	hm := (24 * l) / 709
	hd := l - (709*hm)/24
	hy := 30*n + j - 30
	return hy, hm, hd
}

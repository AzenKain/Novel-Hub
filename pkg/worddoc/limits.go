package worddoc

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
)

type xmlTokenCounter struct {
	dec    *xml.Decoder
	tokens int
	limit  int
}

func newBoundedXMLCounter(dec *xml.Decoder) *xmlTokenCounter {
	return &xmlTokenCounter{dec: dec, limit: MaxXMLTokens}
}

func (x *xmlTokenCounter) next() (xml.Token, error) {
	if x.tokens >= x.limit {
		return nil, fmt.Errorf("xml token limit (%d) exceeded", x.limit)
	}
	x.tokens++
	return x.dec.Token()
}

func readFileBounded(filePath string, limit int64) ([]byte, error) {
	if limit <= 0 {
		limit = MaxFileBytes
	}
	info, err := os.Stat(filePath)
	if err != nil {
		return nil, err
	}
	if info.Size() > limit {
		return nil, fmt.Errorf("file size %d exceeds maximum allowed (%d bytes)", info.Size(), limit)
	}
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file size exceeds maximum allowed (%d bytes)", limit)
	}
	return data, nil
}

func openZipReaderBounded(data []byte) (*zip.Reader, error) {
	if int64(len(data)) > MaxFileBytes {
		return nil, fmt.Errorf("zip input %d bytes exceeds maximum (%d)", len(data), MaxFileBytes)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	if len(zr.File) > MaxZipEntries {
		return nil, fmt.Errorf("zip entry count %d exceeds maximum (%d)", len(zr.File), MaxZipEntries)
	}
	return zr, nil
}

func isFinitePositiveFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func isFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func skipElementBounded(dec *xml.Decoder, ctr *xmlTokenCounter) {
	depth := 1
	for depth > 0 {
		var tok xml.Token
		var err error
		if ctr != nil {
			tok, err = ctr.next()
		} else {
			tok, err = dec.Token()
		}
		if err != nil {
			break
		}
		switch tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		}
	}
}

func cleanZipMemberPath(name string) string {
	return strings.TrimLeft(strings.ReplaceAll(name, "\\", "/"), "/")
}

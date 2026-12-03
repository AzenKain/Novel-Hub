package epub

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseSMILClock(t *testing.T) {
	require.InDelta(t, 0.0, ParseSMILClock(""), 1e-6)
	require.InDelta(t, 12.5, ParseSMILClock("12.5s"), 1e-6)
	require.InDelta(t, 1.5, ParseSMILClock("1500ms"), 1e-6)
	require.InDelta(t, 90.0, ParseSMILClock("1.5min"), 1e-6)
	require.InDelta(t, 83.45, ParseSMILClock("00:01:23.45"), 1e-6)
	require.InDelta(t, 3661.2, ParseSMILClock("1:01:01.2"), 1e-6)
}

func TestParseMediaOverlay_EPUB3SMIL(t *testing.T) {
	tmpDir := t.TempDir()
	epubPath := filepath.Join(tmpDir, "readalong.epub")

	f, err := os.Create(epubPath)
	require.NoError(t, err)
	zw := zip.NewWriter(f)

	writeEntry := func(name, content string) {
		w, wErr := zw.Create(name)
		require.NoError(t, wErr)
		_, wErr = w.Write([]byte(content))
		require.NoError(t, wErr)
	}

	writeEntry("META-INF/container.xml", `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`)

	writeEntry("OEBPS/content.opf", `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Read Along Book</dc:title></metadata>
  <manifest>
    <item id="ch1" href="Text/ch1.xhtml" media-type="application/xhtml+xml" media-overlay="ch1_smil"/>
    <item id="ch1_smil" href="SMIL/ch1.smil" media-type="application/smil+xml"/>
    <item id="aud1" href="Audio/ch1.mp3" media-type="audio/mpeg"/>
  </manifest>
  <spine><itemref idref="ch1"/></spine>
</package>`)

	writeEntry("OEBPS/Text/ch1.xhtml", `<html><body><p id="s1">Hello</p><p id="s2">World</p></body></html>`)
	writeEntry("OEBPS/SMIL/ch1.smil", `<?xml version="1.0" encoding="utf-8"?>
<smil xmlns="http://www.w3.org/ns/SMIL" xmlns:epub="http://www.idpf.org/2007/ops" version="3.0">
  <body>
    <seq id="seq1">
      <par id="par1">
        <text src="../Text/ch1.xhtml#s1"/>
        <audio src="../Audio/ch1.mp3" clipBegin="0:00:00.000" clipEnd="0:00:03.250"/>
      </par>
      <par id="par2">
        <text src="../Text/ch1.xhtml#s2"/>
        <audio src="../Audio/ch1.mp3" clipBegin="3.250s" clipEnd="0:00:07.500"/>
      </par>
    </seq>
  </body>
</smil>`)
	writeEntry("OEBPS/Audio/ch1.mp3", "ID3dummy")

	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())

	parser := NewParser()
	overlay, err := parser.ParseMediaOverlay(epubPath, "OEBPS/Text/ch1.xhtml")
	require.NoError(t, err)
	require.Equal(t, "OEBPS/SMIL/ch1.smil", overlay.SmilPath)
	require.Equal(t, "OEBPS/Audio/ch1.mp3", overlay.AudioPath)
	require.Len(t, overlay.Segments, 2)
	require.Equal(t, "s1", overlay.Segments[0].FragmentID)
	require.InDelta(t, 0.0, overlay.Segments[0].ClipBeginSec, 1e-6)
	require.InDelta(t, 3.25, overlay.Segments[0].ClipEndSec, 1e-6)
	require.Equal(t, "s2", overlay.Segments[1].FragmentID)
	require.InDelta(t, 3.25, overlay.Segments[1].ClipBeginSec, 1e-6)
	require.InDelta(t, 7.5, overlay.Segments[1].ClipEndSec, 1e-6)
}

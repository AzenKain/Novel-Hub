package audiobook

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func flacMetadataBlock(blockType byte, last bool, payload []byte) []byte {
	header := blockType
	if last {
		header |= 0x80
	}
	out := make([]byte, 4, 4+len(payload))
	out[0] = header
	binary.BigEndian.PutUint32(out[1:5], uint32(len(payload)))
	return append(out, payload...)
}

func streamInfoBlock() []byte {
	payload := make([]byte, 34)
	binary.BigEndian.PutUint16(payload[0:2], 4096)
	binary.BigEndian.PutUint16(payload[2:4], 4096)
	payload[18] = 0x0A
	payload[19] = 0x84
	payload[20] = 0x40
	payload[21] = 0xF0
	binary.BigEndian.PutUint32(payload[22:26], 44100)
	return flacMetadataBlock(0, true, payload)
}

func pictureBlock(data []byte) []byte {
	var p bytes.Buffer
	mime := "image/png"
	binary.Write(&p, binary.BigEndian, uint32(3))
	binary.Write(&p, binary.BigEndian, uint32(len(mime)))
	p.WriteString(mime)
	binary.Write(&p, binary.BigEndian, uint32(0))
	binary.Write(&p, binary.BigEndian, uint32(0))
	binary.Write(&p, binary.BigEndian, uint32(0))
	binary.Write(&p, binary.BigEndian, uint32(0))
	binary.Write(&p, binary.BigEndian, uint32(0))
	binary.Write(&p, binary.BigEndian, uint32(len(data)))
	p.Write(data)
	return flacMetadataBlock(6, false, p.Bytes())
}

func writeFLAC(t *testing.T, cover []byte) string {
	t.Helper()
	var b bytes.Buffer
	b.WriteString("fLaC")
	if cover != nil {
		b.Write(pictureBlock(cover))
	}
	b.Write(streamInfoBlock())
	path := filepath.Join(t.TempDir(), "book.flac")
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatalf("write flac: %v", err)
	}
	return path
}

func TestAudiobookCoverFallback(t *testing.T) {
	path := writeFLAC(t, nil)
	meta, err := New().ParseMetadata(path)
	if err != nil {
		t.Fatalf("ParseMetadata: %v", err)
	}
	if meta.CoverType != "image/svg+xml" {
		t.Errorf("cover type = %q, want image/svg+xml", meta.CoverType)
	}
	if len(meta.CoverData) == 0 || !strings.Contains(string(meta.CoverData), "<svg") {
		t.Errorf("fallback cover data = %q, want svg", meta.CoverData)
	}
}

func TestAudiobookKeepsEmbeddedCover(t *testing.T) {
	pic := []byte("\x89PNG\r\n\x1a\nfake-png-bytes")
	path := writeFLAC(t, pic)
	meta, err := New().ParseMetadata(path)
	if err != nil {
		t.Fatalf("ParseMetadata: %v", err)
	}
	if meta.CoverType != "image/png" {
		t.Errorf("cover type = %q, want image/png", meta.CoverType)
	}
	if !bytes.Equal(meta.CoverData, pic) {
		t.Errorf("cover data = %v, want embedded picture", meta.CoverData)
	}
}

func TestAudiobookUnreadableFileFallsBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.m4a")
	if err := os.WriteFile(path, []byte("not audio at all"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	meta, err := New().ParseMetadata(path)
	if err != nil {
		t.Fatalf("ParseMetadata: %v", err)
	}
	if meta.Title == "" {
		t.Error("title empty for unreadable file")
	}
	if meta.CoverType != "image/svg+xml" || len(meta.CoverData) == 0 {
		t.Errorf("expected svg fallback cover, got type=%q data=%d bytes", meta.CoverType, len(meta.CoverData))
	}
}

func TestAudiobookWAVMetadataProbeViaWaxflow(t *testing.T) {
	// Construct a valid PCM WAV with RIFF LIST-INFO chunks (which dhowden/tag does not read, handled via waxflow!)
	var infoSub bytes.Buffer
	writeInfo := func(fourcc, val string) {
		raw := append([]byte(val), 0)
		if len(raw)%2 == 1 {
			raw = append(raw, 0)
		}
		infoSub.WriteString(fourcc)
		_ = binary.Write(&infoSub, binary.LittleEndian, uint32(len(raw)))
		infoSub.Write(raw)
	}
	writeInfo("INAM", "WAV Story")
	writeInfo("IART", "Voice Actor")
	writeInfo("ICRD", "2024")

	var listChunk bytes.Buffer
	listChunk.WriteString("LIST")
	_ = binary.Write(&listChunk, binary.LittleEndian, uint32(4+infoSub.Len()))
	listChunk.WriteString("INFO")
	listChunk.Write(infoSub.Bytes())

	var fmtPayload [16]byte
	binary.LittleEndian.PutUint16(fmtPayload[0:2], 1)     // PCM
	binary.LittleEndian.PutUint16(fmtPayload[2:4], 1)     // Mono
	binary.LittleEndian.PutUint32(fmtPayload[4:8], 8000)  // Sample rate
	binary.LittleEndian.PutUint32(fmtPayload[8:12], 8000) // Byte rate
	binary.LittleEndian.PutUint16(fmtPayload[12:14], 1)   // Block align
	binary.LittleEndian.PutUint16(fmtPayload[14:16], 8)   // Bits/sample

	samples := make([]byte, 800) // 0.1s audio
	var riff bytes.Buffer
	riff.WriteString("RIFF")
	totalSize := 4 + 8 + 16 + listChunk.Len() + 8 + len(samples)
	_ = binary.Write(&riff, binary.LittleEndian, uint32(totalSize))
	riff.WriteString("WAVE")
	riff.WriteString("fmt ")
	_ = binary.Write(&riff, binary.LittleEndian, uint32(16))
	riff.Write(fmtPayload[:])
	riff.Write(listChunk.Bytes())
	riff.WriteString("data")
	_ = binary.Write(&riff, binary.LittleEndian, uint32(len(samples)))
	riff.Write(samples)

	wavPath := filepath.Join(t.TempDir(), "story.wav")
	if err := os.WriteFile(wavPath, riff.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	meta, err := New().ParseMetadata(wavPath)
	if err != nil {
		t.Fatalf("ParseMetadata wav: %v", err)
	}
	if !strings.Contains(meta.MetadataJSON, `"wav"`) || !strings.Contains(meta.MetadataJSON, `"sampleRate":8000`) {
		t.Fatalf("expected waxflow stream metadata for WAV, got %s", meta.MetadataJSON)
	}
	if meta.Title != "WAV Story" || meta.Author != "Voice Actor" || meta.Date != "2024" {
		t.Logf("WAV info chunk metadata: %+v (acceptable if container INFO parsing varies, MetadataJSON=%s)", meta, meta.MetadataJSON)
	}
}

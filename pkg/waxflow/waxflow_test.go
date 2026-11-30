package waxflow_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"novelhub/pkg/waxflow"
	"novelhub/pkg/waxflow/container"
	"novelhub/pkg/waxflow/format"
	"novelhub/pkg/waxflow/waxerr"
)

func buildTestWAV(t *testing.T, rate, channels int, seconds, freq float64) []byte {
	t.Helper()
	frames := int(float64(rate) * seconds)
	dataLen := frames * channels * 2
	buf := make([]byte, 44+dataLen)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataLen))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], uint16(channels))
	binary.LittleEndian.PutUint32(buf[24:28], uint32(rate))
	binary.LittleEndian.PutUint32(buf[28:32], uint32(rate*channels*2))
	binary.LittleEndian.PutUint16(buf[32:34], uint16(channels*2))
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataLen))
	for i := 0; i < frames; i++ {
		s := int16(math.Sin(2*math.Pi*freq*float64(i)/float64(rate)) * 12000)
		for c := 0; c < channels; c++ {
			off := 44 + (i*channels+c)*2
			binary.LittleEndian.PutUint16(buf[off:], uint16(s))
		}
	}
	return buf
}

func TestPortedTranscodeEncodersAndProgressiveMP4Chapters(t *testing.T) {
	ctx := context.Background()
	e := waxflow.New()
	stereoWAV := buildTestWAV(t, 44100, 2, 0.5, 440)
	src := container.BytesSource(stereoWAV)

	// Progressive MP4 (flat moov+mdat) with QuickTime chapters + tags via RunOptions.
	progPath := filepath.Join(t.TempDir(), "prog.m4b")
	progFile, err := os.Create(progPath)
	if err != nil {
		t.Fatal(err)
	}
	chapters := []container.Chapter{
		{Start: 0, Title: "Intro"},
		{Start: 250 * time.Millisecond, Title: "Part 2"},
	}
	tags := []container.Tag{
		{Key: "TITLE", Value: "Port Verification"},
		{Key: "ARTIST", Value: "NovelHub"},
	}
	res, err := e.Transcode(ctx, src, "wav", progFile,
		waxflow.TranscodeOptions{Format: "aac", Container: waxflow.ContainerProgressive, Bitrate: 128000},
		waxflow.WithChapters(chapters),
		waxflow.WithTags(tags),
	)
	if err != nil {
		_ = progFile.Close()
		t.Fatalf("progressive AAC transcode: %v", err)
	}
	if res.Samples <= 0 || res.Container != waxflow.ContainerProgressive {
		_ = progFile.Close()
		t.Fatalf("unexpected progressive result: %+v", res)
	}
	if err := progFile.Close(); err != nil {
		t.Fatal(err)
	}
	rf, err := os.Open(progPath)
	if err != nil {
		t.Fatal(err)
	}
	defer rf.Close()
	rsrc, err := container.FileSource(rf)
	if err != nil {
		t.Fatal(err)
	}
	info, err := e.Probe(ctx, rsrc, "", nil)
	if err != nil {
		t.Fatalf("probe progressive output: %v", err)
	}
	if len(info.Chapters) != 2 || info.Chapters[1].Title != "Part 2" {
		t.Fatalf("expected 2 chapters in progressive MP4, got %+v", info.Chapters)
	}
	if got := info.Tags["TITLE"]; len(got) == 0 || got[0] != "Port Verification" {
		t.Fatalf("expected embedded TITLE tag, got %+v", info.Tags)
	}

	// HE-AAC v1 and v2 encode + probe roundtrip.
	for _, v2 := range []bool{false, true} {
		var out bytes.Buffer
		_, err := e.Transcode(ctx, src, "wav", &out, waxflow.TranscodeOptions{
			Format:  "he-aac",
			HEAACv2: v2,
		})
		if err != nil {
			t.Fatalf("he-aac (v2=%v) transcode: %v", v2, err)
		}
		p, err := e.Probe(ctx, container.BytesSource(out.Bytes()), "m4a", nil)
		if err != nil {
			t.Fatalf("probe he-aac (v2=%v): %v", v2, err)
		}
		if p.Default().Samples <= 0 {
			t.Fatalf("he-aac (v2=%v) produced empty track", v2)
		}
	}

	// WavPack encode + probe roundtrip.
	var wvOut bytes.Buffer
	if _, err := e.Transcode(ctx, src, "wav", &wvOut, waxflow.TranscodeOptions{
		Format:       "wavpack",
		WavPackLevel: waxflow.WavPackLevelFast,
	}); err != nil {
		t.Fatalf("wavpack transcode: %v", err)
	}
	if p, err := e.Probe(ctx, container.BytesSource(wvOut.Bytes()), "wv", nil); err != nil || p.Container != "wavpack" {
		t.Fatalf("probe wavpack: err=%v info=%+v", err, p)
	}

	// Monkey's Audio (APE) encode (requires seekable destination) + probe roundtrip.
	apePath := filepath.Join(t.TempDir(), "out.ape")
	apeFile, err := os.Create(apePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Transcode(ctx, src, "wav", apeFile, waxflow.TranscodeOptions{
		Format:   "ape",
		APELevel: waxflow.APELevelFast,
	}); err != nil {
		_ = apeFile.Close()
		t.Fatalf("ape transcode: %v", err)
	}
	_ = apeFile.Close()
	af, err := os.Open(apePath)
	if err != nil {
		t.Fatal(err)
	}
	defer af.Close()
	asrc, err := container.FileSource(af)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := e.Probe(ctx, asrc, "ape", nil); err != nil || p.Container != "ape" {
		t.Fatalf("probe ape: err=%v info=%+v", err, p)
	}

	// Vorbis quality knob (-q scale) encode + probe.
	var oggOut bytes.Buffer
	if _, err := e.Transcode(ctx, src, "wav", &oggOut, waxflow.TranscodeOptions{
		Format:        "vorbis",
		VorbisQuality: 4.0,
	}); err != nil {
		t.Fatalf("vorbis transcode: %v", err)
	}
	if p, err := e.Probe(ctx, container.BytesSource(oggOut.Bytes()), "ogg", nil); err != nil || p.Container != "ogg" {
		t.Fatalf("probe vorbis: err=%v info=%+v", err, p)
	}
}

func TestPortedOptionsValidationAndAnalyzeGroup(t *testing.T) {
	// KnobError on lossless format with Bitrate.
	err := (waxflow.TranscodeOptions{Format: "flac", Bitrate: 128000}).Check()
	if err == nil || waxerr.CodeOf(err) != waxerr.CodeUnsupportedFormat {
		t.Fatalf("expected unsupported-format for bitrate on flac, got %v", err)
	}
	var kerr *waxflow.KnobError
	if !errors.As(err, &kerr) || !kerr.Lossless || kerr.Knob != waxflow.KnobBitrate {
		t.Fatalf("expected Lossless KnobError, got %+v", kerr)
	}

	// RangeError on out-of-range APE level.
	err = (waxflow.TranscodeOptions{Format: "ape", APELevel: 4000}).Check()
	if err == nil || waxerr.CodeOf(err) != waxerr.CodeInvalidRequest {
		t.Fatalf("expected invalid-request for unwritten APE level 4000, got %v", err)
	}
	var rerr *waxflow.RangeError
	if !errors.As(err, &rerr) || !rerr.Unwritten {
		t.Fatalf("expected Unwritten RangeError, got %+v", rerr)
	}

	// NaN GainDB refused.
	if err := (waxflow.TranscodeOptions{Format: "aac", GainDB: math.NaN()}).Check(); waxerr.CodeOf(err) != waxerr.CodeInvalidRequest {
		t.Fatalf("expected invalid-request for NaN GainDB, got %v", err)
	}

	// AnalyzeGroup across two WAVs.
	e := waxflow.New()
	ctx := context.Background()
	w1 := buildTestWAV(t, 44100, 1, 0.5, 440)
	w2 := buildTestWAV(t, 44100, 2, 0.5, 880)
	grp, err := e.AnalyzeGroup(ctx, []waxflow.GroupMember{
		{Open: func() (format.Media, error) { return e.OpenStream(container.BytesSource(w1), "wav") }},
		{Open: func() (format.Media, error) { return e.OpenStream(container.BytesSource(w2), "wav") }},
	}, waxflow.AnalyzeOptions{})
	if err != nil {
		t.Fatalf("AnalyzeGroup: %v", err)
	}
	if len(grp.Members) != 2 || grp.Group.Samples != 44100 {
		t.Fatalf("unexpected AnalyzeGroup result: %+v", grp)
	}

	// MeasureLength + LossNote / LevelNote smoke checks.
	med, err := e.OpenStream(container.BytesSource(w1), "wav")
	if err != nil {
		t.Fatal(err)
	}
	defer med.Close()
	tr, err := waxflow.MeasureLength(ctx, med)
	if err != nil || !tr.SamplesExact || tr.Samples != 22050 {
		t.Fatalf("MeasureLength: err=%v track=%+v", err, tr)
	}
	trRes := &waxflow.TranscodeResult{Samples: 100, Format: tr.Fmt, ClippedSamples: 3, LostSamples: 441}
	if trRes.LevelNote() == "" || trRes.LossNote() == "" {
		t.Fatalf("expected non-empty LevelNote and LossNote, got level=%q loss=%q", trRes.LevelNote(), trRes.LossNote())
	}
}

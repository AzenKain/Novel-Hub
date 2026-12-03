package jbig2_test

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"sync"
	"testing"

	jbig2 "novelhub/pkg/jbig2"
	"novelhub/pkg/jbig2/internal/segment"
)

func buildEmbeddedSegment(out *bytes.Buffer, number uint32, flags byte, refs []uint32, data []byte) {
	_ = binary.Write(out, binary.BigEndian, number)
	out.WriteByte(flags)
	if len(refs) <= 4 {
		out.WriteByte(byte(len(refs) << 5))
	} else {
		hdr := uint32(0xE0000000) | uint32(len(refs))
		_ = binary.Write(out, binary.BigEndian, hdr)
		retainBytes := (len(refs) + 1 + 7) / 8
		out.Write(make([]byte, retainBytes))
	}
	for _, r := range refs {
		if number <= 256 {
			out.WriteByte(byte(r))
		} else if number <= 65536 {
			_ = binary.Write(out, binary.BigEndian, uint16(r))
		} else {
			_ = binary.Write(out, binary.BigEndian, r)
		}
	}
	out.WriteByte(1) // page 1
	_ = binary.Write(out, binary.BigEndian, uint32(len(data)))
	out.Write(data)
}

func TestHardeningParity_HeaderFallbackLongRefsAndEmptyClasses(t *testing.T) {
	// 1. Accidental standalone file header inside NewDecoderEmbedded (hayro-jbig2 after_file_header patch).
	sample, err := os.ReadFile("testdata/pdf-embedded/sample.jb2")
	if err != nil {
		t.Fatalf("os.ReadFile: %v", err)
	}
	standalone := append([]byte{0x97, 0x4A, 0x42, 0x32, 0x0D, 0x0A, 0x1A, 0x0A, 0x03}, sample...)
	dec, err := jbig2.NewDecoderEmbedded(bytes.NewReader(standalone), nil)
	if err != nil {
		t.Fatalf("NewDecoderEmbedded with standalone header failed: %v", err)
	}
	pp, err := dec.DecodePacked()
	if err != nil || pp.Width != 3562 || pp.Height != 851 {
		t.Fatalf("expected 3562x851 packed page, got %dx%d err=%v", pp.Width, pp.Height, err)
	}

	// 2. Long-form retention bytes byte-order & deferred release (xiaoqidun/jbig2 2026-11-23 fix).
	var raw bytes.Buffer
	// Segment 10: 6 referred-to segments -> 7 retention bits (1 byte); bit 1=true (ref[0] retained), bits 2..6=false
	_ = binary.Write(&raw, binary.BigEndian, uint32(10))
	raw.WriteByte(0x80 | 38) // DeferredNonRetain + ImmediateGenericRegion
	_ = binary.Write(&raw, binary.BigEndian, uint32(0xE0000006))
	raw.WriteByte(0x02) // retain self=0, ref[0]=1 (bit 1), ref[1..5]=0
	raw.Write([]byte{0, 1, 2, 3, 4, 5})
	raw.WriteByte(1)
	_ = binary.Write(&raw, binary.BigEndian, uint32(0))
	doc := segment.NewDocument(raw.Bytes(), nil, false, false)
	seg := segment.NewSegment()
	if doc.ParseSegmentHeader(seg) != segment.ResultSuccess {
		t.Fatalf("ParseSegmentHeader failed: %v", doc.Err())
	}
	if len(seg.RetainBits) != 6 || !seg.RetainBits[0] || seg.RetainBits[1] || seg.RetainBits[5] {
		t.Fatalf("long-form RetainBits mismatch: %+v", seg.RetainBits)
	}
	// Truncated retention bytes must fail cleanly.
	trunc := segment.NewDocument([]byte{0, 0, 0, 10, 38, 0xE0, 0x00, 0x00, 0x10}, nil, false, false)
	if trunc.ParseSegmentHeader(segment.NewSegment()) != segment.ResultFailure {
		t.Fatalf("expected truncated long-form retention bytes to fail")
	}

	// 3. Empty height class storm bounded cleanly without hang (hayro-jbig2 empty_class_jbig2_dictionary guard).
	var storm bytes.Buffer
	var pageInfo [19]byte
	binary.BigEndian.PutUint32(pageInfo[0:4], 16)
	binary.BigEndian.PutUint32(pageInfo[4:8], 2)
	pageInfo[16] = 4 // default black
	buildEmbeddedSegment(&storm, 0, 48, nil, pageInfo[:])

	// Huffman symbol dict declaring 1 exported symbol, 1 new symbol, followed by 300 empty height classes (DW=OOB, BMSIZE=0).
	var dict bytes.Buffer
	dict.Write([]byte{0x00, 0x01}) // Huffman B.4, B.2, B.1, B.1
	_ = binary.Write(&dict, binary.BigEndian, uint32(1))
	_ = binary.Write(&dict, binary.BigEndian, uint32(1))
	for i := 0; i < 300; i++ {
		// HCDH = 1 ('0'), DW = OOB ('111111'), BMSIZE = 0 ('00000') + align -> 12 bits = 2 bytes: 0b0_111111_0 = 0x7E, 0b0000_0000 = 0x00
		dict.Write([]byte{0x7E, 0x00})
	}
	buildEmbeddedSegment(&storm, 1, 0, nil, dict.Bytes())
	decStorm, err := jbig2.NewDecoderEmbedded(bytes.NewReader(storm.Bytes()), nil)
	if err == nil {
		_, err = decStorm.DecodePacked()
	}
	if err == nil {
		t.Fatalf("expected empty height class storm to fail with budget error")
	}

	// 4. Placements at/past int32 edge (hayro-jbig2 jbig2_placements_at_the_end_of_an_i32_draw_nothing):
	// Must NEVER wrap int32 coordinates back onto the 16x12 page bitmap.
	edgeHexes := map[string]string{
		"FAR_CORNER": "0000000030000100000013000000100000000c0000000000000000420000000000010000010000001e000003fffdff02fefefe00000001000000014fdc3ce0205df55c36bfffac00000002062001010000001f000000100000000c000000000000000004000000000001969747cbe88bffac",
		"STRIP":      "0000000030000100000013000000100000000c0000000000000000420000000000010000010000001e000003fffdff02fefefe00000001000000014fdda25e46956d3e0d3fffac00000002062001010000001f000000100000000c000000000000000004001000000001969747cbe5dbffac",
		"UPPER_LINE": "0000000030000100000013000000100000000c0000000000000000420000000000010000010000001d000003fffdff02fefefe00000001000000014fdaea38c99641e0c8ffac000000020620010100000038000000100000000c00000000000000000400110000000000010100000000000000000000000000000000003f7fffffff0000000000000000",
		"LOWER_LINE": "0000000030000100000013000000100000000c0000000000000000420000000000010000010000001d000003fffdff02fefefe00000001000000014fdaea38c99641e0c8ffac000000020620010100000038000000100000000c00000000000000000400110000000000010100000000000000000000000000000000003e7fffffff0000000000000000",
		"OFFSET":     "0000000030000100000013000000100000000c0000000000000000420000000000010000010000001e000003fffdff02fefefe00000001000000014fdda9172f614a037ddfffac0000000206200101000000260000000800000006000000000000000004801200000001a9695690b3e5f44a2f105e30d3ffac",
	}
	for name, hx := range edgeHexes {
		b, err := hex.DecodeString(hx)
		if err != nil {
			t.Fatalf("%s hex: %v", name, err)
		}
		dEdge, err := jbig2.NewDecoderEmbedded(bytes.NewReader(b), nil)
		if err != nil {
			continue
		}
		if ppEdge, err := dEdge.DecodePacked(); err == nil {
			hasInk := false
			for _, v := range ppEdge.Data {
				if v != 0 {
					hasInk = true
					break
				}
			}
			if name == "OFFSET" {
				if !hasInk {
					t.Fatalf("OFFSET expected non-zero ink pixel per hayro-jbig2 invariant")
				}
			} else if hasInk {
				t.Fatalf("%s drew unexpected non-zero ink pixel after i32 edge placement", name)
			}
		}
	}
}

func TestConcurrentSharedGlobalsAndPerDecoderLimits(t *testing.T) {
	globalsBytes, err := os.ReadFile("testdata/pdf-embedded/serenityos/bitmap-p32-eof-obj6.globals.jb2")
	if err != nil {
		t.Fatalf("read globals: %v", err)
	}
	pageBytes, err := os.ReadFile("testdata/pdf-embedded/serenityos/bitmap-p32-eof-obj6.jb2")
	if err != nil {
		t.Fatalf("read page: %v", err)
	}

	okLimits := jbig2.DefaultLimits()
	sharedGlobals, err := jbig2.ParseGlobalsWithOptions(globalsBytes, okLimits)
	if err != nil {
		t.Fatalf("ParseGlobalsWithOptions: %v", err)
	}

	refDec, err := jbig2.NewDecoderEmbeddedWithGlobalsAndOptions(bytes.NewReader(pageBytes), sharedGlobals, okLimits)
	if err != nil {
		t.Fatalf("NewDecoderEmbeddedWithGlobalsAndOptions: %v", err)
	}
	refPP, err := refDec.DecodePacked()
	if err != nil {
		t.Fatalf("ref DecodePacked: %v", err)
	}
	if refPP.Width != 399 || refPP.Height != 400 {
		t.Fatalf("unexpected ref dims: %dx%d", refPP.Width, refPP.Height)
	}

	tightLimits := jbig2.DefaultLimits()
	tightLimits.MaxImagePixels = 1000 // 399*400 = 159,600 > 1000

	const workers = 8
	const iters = 6
	var wg sync.WaitGroup
	errCh := make(chan error, workers*iters*3)

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			d, err := jbig2.NewDecoderEmbeddedWithGlobalsAndOptions(bytes.NewReader(pageBytes), sharedGlobals, okLimits)
			if err != nil {
				errCh <- err
				return
			}
			for i := 0; i < iters; i++ {
				if i > 0 {
					if err := d.Reset(bytes.NewReader(pageBytes)); err != nil {
						errCh <- err
						return
					}
				}
				pp, err := d.DecodePacked()
				if err != nil {
					errCh <- err
					return
				}
				if !bytes.Equal(pp.Data, refPP.Data) {
					errCh <- errors.New("concurrent decoded pixels mismatch reference")
					return
				}

				// Interleave a tight per-decoder limit without affecting peer goroutines.
				dTight, err := jbig2.NewDecoderEmbeddedWithGlobalsAndOptions(bytes.NewReader(pageBytes), sharedGlobals, tightLimits)
				if err == nil {
					_, err = dTight.DecodePacked()
				}
				if !errors.Is(err, jbig2.ErrResourceBudget) {
					errCh <- errors.New("expected ErrResourceBudget on tight per-decoder MaxImagePixels")
					return
				}
			}
		}(w)
	}
	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatalf("concurrent worker error: %v", e)
	}
}

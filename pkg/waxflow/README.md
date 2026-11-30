# waxflow — vendored core (NovelHub)

This directory is a **trimmed vendor copy** of the core of
[github.com/colespringer/waxflow](https://github.com/colespringer/waxflow).

## Source & license

- **Upstream**: <https://github.com/colespringer/waxflow>
- **Version**: `v0.0.0-20261128210003-689f5a78b526` (pseudo-version, commit `689f5a7`)
- **License**: MIT, Copyright (c) 2026 Cole Springer — see `LICENSE` (preserved verbatim)
- **Originally copied on**: 2026-08-12 (`647ecd7`)
- **Updated on**: 2026-11-30 (`689f5a7`)
- Import paths rewritten: `github.com/colespringer/waxflow` → `novelhub/pkg/waxflow`

## Why vendored

NovelHub's audiobook merger (EPIC 9.1) depends on its core pipeline
(`Probe` / `OpenStream` / `MeasureLength` / `Concat` / `TranscodeMedia` → AAC-LC
M4B with chapters). Vendoring makes the build hermetic and requires zero
external Go module dependencies beyond the Go standard library.

## What was stripped (vs upstream)

Exactly what NovelHub does not run:

- `cli/`, `server/` (HTTP service incl. HLS), `client/`, `cue/`, `examples/`,
  `oracletest/`, server/CLI `internal/` (`admission`, `cache`, `config`,
  `gainspec`, `hls`, `jobs`, `meta`, `metrics`, `outshape`, `posixfs`, `sign`,
  `testutil`, `timeline`, `tofile`, `ulid`, `uploads`)
- `tests/` (integration suite), root `testdata/` (fixtures), `*_test.go` (many
  require the dropped `internal/testutil`)
- `Makefile`, `tools.mk`, `Dockerfile`, `compose.yaml`, `scripts/`, `MAINTENANCE.md`

Kept: `audio/`, `codec/` (`pcm`, `g711`, `adpcm`, `flac`, `alac`, `ape`,
`wavpack`, `mp3`, `aac` incl. HE-AAC v1/v2, `opus`, `vorbis`, `musepack`,
`wma`, `wmapro`, `wmalossless`, `wmavoice`), `container/` (`riff`, `aiff`,
`ogg`, `mp4`, `adts`, `mpa`, `flacn`, `mka`, `apen`, `wv`, `mpc`, `asf`, and
`container/internal/*`), `dsp/`, `format/`, `m3u8/`, `source/`, `waxerr/`,
core `internal/` helpers (`flight`, `lru`, `muxseek`, `reftext`, `satmath`),
root package (`waxflow.go`, `timeline.go` = `Concat`, `measure.go`, `options.go`,
`analyze.go`, `remux.go`, `cut.go`, `cutseg.go`, `segments.go`, `floatbuild_*.go`),
`docs/` (ADRs and notes), `LICENSE`, `THIRD-PARTY-NOTICES.md`, `README.md`.

## Usage contract & upstream notes (relevant to NovelHub)

- AAC supports **AAC-LC** (decode/encode) and **HE-AAC v1/v2** (SBR/PS
  decode/encode via `"he-aac"` / `HEAACv2`); AAC-LC encodes mono/stereo, and
  lossy outputs fold wider sources to stereo automatically unless overridden.
- Output `Format: "aac"` defaults to **progressive fragmented MP4 (fMP4)** with
  Nero `chpl` chapters; `Container: waxflow.ContainerProgressive` writes flat
  `moov+mdat` MP4 with both QuickTime text chapter tracks and `chpl`.
- `Engine.Probe` takes a `context.Context`; metadata/chapters/tags/progress ride
  via `waxflow.RunOption` (`WithChapters`, `WithTags`, `WithArt`,
  `WithProgress`, `WithMeasured`).
- `waxflow.MeasureLength` measures unknown or advisory track lengths without a
  full decode where headers/seeks suffice; `format.WithCloser` binds file
  closers to opened `format.Media`.
- Engines route through `waxflow.New()`.

## Update policy

Treat as frozen. Do not edit unless a bug forces it. To upgrade: re-copy the
kept dirs from upstream, re-run the import rewrite, and re-verify with the
merger integration tests (`internal/services/audiobook_service_test.go`).

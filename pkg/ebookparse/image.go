package ebookparse

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"

	"github.com/deepteams/webp"
)

// ConvertToWebP converts image data to WebP format if it results in a smaller file size.
func ConvertToWebP(data []byte) ([]byte, bool, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false, err
	}

	var buf bytes.Buffer
	err = webp.Encode(&buf, img, &webp.EncoderOptions{
		Quality: 75,
		Method:  4,
	})
	if err != nil {
		return nil, false, err
	}

	webpData := buf.Bytes()
	if len(webpData) < len(data) {
		return webpData, true, nil
	}
	return data, false, nil
}

const maxImagePixels = 40_000_000

func ValidateImage(data []byte, maxBytes int64) (string, error) {
	if len(data) == 0 || int64(len(data)) > maxBytes {
		return "", fmt.Errorf("image exceeds size limit")
	}

	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return "", fmt.Errorf("invalid or oversized image")
	}
	switch format {
	case "jpeg":
		return ".jpg", nil
	case "png":
		return ".png", nil
	case "gif":
		return ".gif", nil
	case "webp":
		return ".webp", nil
	case "bmp":
		return ".bmp", nil
	case "tiff":
		return ".tiff", nil
	default:
		return "", fmt.Errorf("unsupported image format")
	}
}

func IsBlankImage(data []byte) bool {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return false
	}

	bounds := img.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()
	if w < 1 || h < 1 {
		return true
	}

	const maxSamples = 2500
	stepX := w / 50
	stepY := h / 50
	if stepX < 1 {
		stepX = 1
	}
	if stepY < 1 {
		stepY = 1
	}

	total := 0
	nearWhite := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y += stepY {
		for x := bounds.Min.X; x < bounds.Max.X; x += stepX {
			r, g, b, a := img.At(x, y).RGBA()
			r8, g8, b8, a8 := r>>8, g>>8, b>>8, a>>8
			gray8 := ((19595*r + 38470*g + 7471*b + 1<<15) >> 16) >> 8

			if a8 < 16 || (r8 > 245 && g8 > 245 && b8 > 245) || gray8 > 245 {
				nearWhite++
			}
			total++
			if total >= maxSamples {
				goto done
			}
		}
	}
done:
	if total == 0 {
		return true
	}
	return float64(nearWhite)/float64(total) > 0.97
}

// IsSuitableNonBlankPDFCover checks blankness and PDF cover suitability in a single image decode.
func IsSuitableNonBlankPDFCover(data []byte) bool {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 100 || cfg.Height < 120 || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return false
	}
	if cfg.Width > cfg.Height*2 || cfg.Height > cfg.Width*3 {
		return false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return false
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w < 1 || h < 1 {
		return false
	}

	const maxSamples = 2500
	stepX, stepY := max(w/50, 1), max(h/50, 1)
	blankNearWhite, coverNearWhite, transparent, total := 0, 0, 0, 0
	for y := bounds.Min.Y; y < bounds.Max.Y && total < maxSamples; y += stepY {
		for x := bounds.Min.X; x < bounds.Max.X && total < maxSamples; x += stepX {
			r, g, b, a := img.At(x, y).RGBA()
			r8, g8, b8, a8 := r>>8, g>>8, b>>8, a>>8
			gray8 := ((19595*r + 38470*g + 7471*b + 1<<15) >> 16) >> 8

			if a8 < 16 || (r8 > 245 && g8 > 245 && b8 > 245) || gray8 > 245 {
				blankNearWhite++
			}
			if a8 < 32 {
				transparent++
			} else if r8 > 240 && g8 > 240 && b8 > 240 {
				coverNearWhite++
			}
			total++
		}
	}
	if total == 0 || float64(blankNearWhite)/float64(total) > 0.97 {
		return false
	}
	if float64(transparent)/float64(total) > 0.35 {
		return false
	}
	return float64(coverNearWhite+transparent)/float64(total) < 0.85
}

func IsSuitablePDFCover(data []byte) bool {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 100 || cfg.Height < 120 || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return false
	}
	// Reject wide horizontal banners or ultra-thin divider strips.
	if cfg.Width > cfg.Height*2 || cfg.Height > cfg.Width*3 {
		return false
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return false
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w < 1 || h < 1 {
		return false
	}

	const maxSamples = 2500
	stepX, stepY := max(w/50, 1), max(h/50, 1)
	nearWhite, transparent, total := 0, 0, 0
	for y := bounds.Min.Y; y < bounds.Max.Y && total < maxSamples; y += stepY {
		for x := bounds.Min.X; x < bounds.Max.X && total < maxSamples; x += stepX {
			r, g, b, a := img.At(x, y).RGBA()
			a8 := a >> 8
			if a8 < 32 {
				transparent++
			} else if r>>8 > 240 && g>>8 > 240 && b>>8 > 240 {
				nearWhite++
			}
			total++
		}
	}

	if total == 0 {
		return false
	}
	if float64(transparent)/float64(total) > 0.35 {
		return false
	}
	return float64(nearWhite+transparent)/float64(total) < 0.85
}

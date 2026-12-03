package middlewares

import (
	"strings"

	"github.com/gofiber/fiber/v3"

	"novelhub/internal/services"
	"novelhub/pkg/config"
	"novelhub/pkg/constants"
)

func RequestBodyLimit(settings services.SettingsService) fiber.Handler {
	return func(c fiber.Ctx) error {
		req := &c.RequestCtx().Request
		headerLen := int64(req.Header.ContentLength())
		// All configurable limits are >= 1 MiB, so an explicitly empty non-chunked request cannot exceed any limit.
		if headerLen == 0 && len(req.Body()) == 0 {
			return c.Next()
		}

		limit := int64(constants.MaxDefaultRequestBody)
		path := config.StripBasePath(c.Path())
		limits := settings.Limits()
		switch {
		case strings.HasPrefix(path, "/api/v1/upload/") && strings.HasSuffix(path, "/chunk"):
			limit = limits.UploadChunkBytes + constants.MultipartBodyOverhead
		case path == "/api/v1/settings/logo" || path == "/api/v1/setup/logo":
			limit = limits.SiteAssetBytes + constants.MultipartBodyOverhead
		case strings.HasPrefix(path, "/api/v1/reader/") && strings.HasSuffix(path, "/cover"):
			limit = limits.CoverBytes + constants.MultipartBodyOverhead
		case path == "/api/v1/soundscapes/upload":
			limit = limits.SoundscapeBytes + constants.MultipartBodyOverhead
		case path == "/api/v1/fonts/upload":
			limit = limits.FontBytes + constants.MultipartBodyOverhead
		}
		if headerLen > limit {
			return fiber.ErrRequestEntityTooLarge
		}
		if actual := int64(len(c.Body())); actual > limit {
			return fiber.ErrRequestEntityTooLarge
		}
		return c.Next()
	}
}

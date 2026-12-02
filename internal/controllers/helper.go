package controllers

import (
	"context"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"

	"novelhub/internal/dtos/response"
	"novelhub/internal/services"
	"novelhub/pkg/convert"

	"github.com/gofiber/fiber/v3"
)

func auditContext(c fiber.Ctx, timeout time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	actor := services.AuditActor{IP: c.IP()}
	if userID, ok := getUserIdFromLocals(c); ok {
		actor.UserID = userID
	}
	return services.WithAuditActor(ctx, actor), cancel
}

func getOptionalClaims(c fiber.Ctx) *response.JWTClaims {
	claims, ok := c.Locals("user_claims").(*response.JWTClaims)
	if !ok {
		return nil
	}
	return claims
}

func getUserClaims(c fiber.Ctx) (*response.JWTClaims, bool) {
	claims, ok := c.Locals("user_claims").(*response.JWTClaims)
	if !ok || claims == nil {
		return nil, false
	}
	return claims, true
}

func getUserIdFromLocals(ctx fiber.Ctx) (string, bool) {
	uidRaw := ctx.Locals("uid")
	if uidRaw == nil {
		return "", false
	}
	uidStr, ok := uidRaw.(string)
	if !ok {
		return "", false
	}
	userID, err := convert.ParseID(uidStr)
	if err != nil {
		return "", false
	}
	return userID, true
}

// SendLocalFile avoids fasthttp v1.80+ rejecting Windows drive-letter colons ("C:/...")
// when Fiber's SendFile uses osFS with an empty root, and disables Fiber's 10s inactive
// file-handle cache by default so Windows can delete files immediately after serving.
func SendLocalFile(c fiber.Ctx, filePath string, config ...fiber.SendFile) error {
	var cfg fiber.SendFile
	if len(config) > 0 {
		cfg = config[0]
	}
	// Negative CacheDuration sets SkipCache in Fiber v3, closing OS file handles on response finish.
	if cfg.CacheDuration == 0 {
		cfg.CacheDuration = -time.Second
	}
	if filePath != "" && cfg.FS == nil {
		if absPath, err := filepath.Abs(filePath); err == nil {
			if vol := filepath.VolumeName(absPath); vol != "" {
				root := vol + string(filepath.Separator)
				rel := strings.TrimPrefix(absPath, root)
				rel = strings.TrimLeft(filepath.ToSlash(rel), "/")
				if rel != "" {
					cfg.FS = os.DirFS(root)
					return c.SendFile(rel, cfg)
				}
			}
		}
	}
	return c.SendFile(filePath, cfg)
}

func downloadLocalFile(c fiber.Ctx, filePath string, filename ...string) error {
	if filePath != "" {
		if absPath, err := filepath.Abs(filePath); err == nil && filepath.VolumeName(absPath) != "" {
			fname := filepath.Base(absPath)
			if len(filename) > 0 && filename[0] != "" {
				fname = filepath.Base(filename[0])
			}
			fname = strings.NewReplacer("\r", "_", "\n", "_", `"`, "_").Replace(fname)
			if fname == "" || fname == "." || fname == string(filepath.Separator) {
				fname = "download"
			}
			if cd := mime.FormatMediaType("attachment", map[string]string{"filename": fname}); cd != "" {
				c.Set(fiber.HeaderContentDisposition, cd)
			} else {
				c.Set(fiber.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="%s"`, fname))
			}
			return SendLocalFile(c, absPath)
		}
	}
	return c.Download(filePath, filename...)
}

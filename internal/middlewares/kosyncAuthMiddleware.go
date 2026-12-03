package middlewares

import (
	"crypto/subtle"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"

	"novelhub/internal/dtos/response"
	"novelhub/internal/repositories"
	"novelhub/internal/services"
	"novelhub/pkg/constants"
)

const KosyncUsernameLocal = "kosync_username"

// KosyncAuth authenticates KOReader clients via x-auth-user and x-auth-key (MD5 hex of sync key).
func KosyncAuth(
	kosyncRepo repositories.KosyncRepository,
	userRepo repositories.UserRepository,
	permissionCache services.PermissionCache,
) fiber.Handler {
	var lastTouch sync.Map
	const touchIntervalNano = int64(time.Minute)

	return func(c fiber.Ctx) error {
		username := strings.ToLower(strings.TrimSpace(c.Get("x-auth-user")))
		authKey := strings.ToLower(strings.TrimSpace(c.Get("x-auth-key")))
		if username == "" || authKey == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"code": 2001, "message": "Unauthorized"})
		}

		cred, err := kosyncRepo.GetCredentialByUsername(c.Context(), username)
		if err != nil || cred == nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"code": 2001, "message": "Unauthorized"})
		}

		if subtle.ConstantTimeCompare([]byte(strings.ToLower(cred.AuthKeyMD5)), []byte(authKey)) != 1 {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"code": 2001, "message": "Unauthorized"})
		}

		user, err := userRepo.GetByID(c.Context(), cred.UserID)
		if err != nil || user == nil || user.IsDeleted {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"code": 2001, "message": "Unauthorized"})
		}

		claims := &response.JWTClaims{UId: user.ID, TokenVersion: user.TokenVersion}
		for _, role := range user.Roles {
			if role == nil {
				continue
			}
			claims.RoleIDs = append(claims.RoleIDs, role.ID)
			claims.Roles = append(claims.Roles, constants.RoleType(strings.ToUpper(role.Name)))
		}
		if slices.Contains(claims.Roles, constants.RoleTypeBanned) {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"message": "User account is banned"})
		}
		if permissionCache != nil && !permissionCache.CanRoles(claims.RoleIDs, claims.Roles, constants.PermTrackerSync, nil) {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"message": "Permission denied to sync reading progress"})
		}

		c.Locals("uid", user.ID)
		c.Locals("user_claims", claims)
		c.Locals(KosyncUsernameLocal, cred.Username)

		now := time.Now().UnixNano()
		if prev, ok := lastTouch.Load(user.ID); !ok || now-prev.(int64) >= touchIntervalNano {
			lastTouch.Store(user.ID, now)
			_ = kosyncRepo.TouchCredential(c.Context(), user.ID)
		}
		return c.Next()
	}
}

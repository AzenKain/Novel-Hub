package routes

import (
	"novelhub/internal/controllers"
	"novelhub/internal/middlewares"
	"novelhub/internal/repositories"
	"novelhub/internal/services"
	"novelhub/pkg/constants"

	"github.com/gofiber/fiber/v3"
)

func SyncRoutes(
	app fiber.Router,
	syncController *controllers.SyncController,
	kosyncRepo repositories.KosyncRepository,
	userRepo repositories.UserRepository,
	permissionCache services.PermissionCache,
) {
	koreader := app.Group("/v1/sync/koreader")
	koreader.Get("/healthcheck", syncController.KosyncHealthcheck)
	koreader.Post("/users/create", syncController.KosyncRegisterDisabled)

	kosyncAuth := middlewares.KosyncAuth(kosyncRepo, userRepo, permissionCache)
	koreader.Get("/users/auth", kosyncAuth, syncController.KosyncAuthCheck)
	koreader.Get("/syncs/progress/:document", kosyncAuth, syncController.KosyncGetProgress)
	koreader.Put("/syncs/progress", kosyncAuth, syncController.KosyncPushProgress)

	jwtAuth := middlewares.JwtAccess(userRepo)
	permSync := middlewares.RequirePermission(permissionCache, constants.PermTrackerSync)

	// Registered directly on routes rather than app.Group("/v1/sync", jwtAuth) so
	// JWT middleware never intercepts /v1/sync/koreader/* requests.
	app.Get("/v1/sync/progress/:bookId", jwtAuth, permSync, syncController.GetProgress)
	app.Put("/v1/sync/progress", jwtAuth, permSync, syncController.UpdateProgress)

	setup := app.Group("/v1/sync/koreader-setup", jwtAuth, permSync)
	setup.Get("/", syncController.GetKosyncSetup)
	setup.Post("/regenerate", syncController.RegenerateKosyncSetup)
	setup.Delete("/", syncController.RevokeKosyncSetup)
}

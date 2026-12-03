package routes

import (
	"github.com/gofiber/fiber/v3"

	"novelhub/internal/controllers"
	"novelhub/internal/middlewares"
	"novelhub/internal/repositories"
	"novelhub/internal/services"
	"novelhub/pkg/constants"
)

func BookRequestRoutes(
	router fiber.Router,
	controller *controllers.BookRequestController,
	userRepo repositories.UserRepository,
	permissionCache services.PermissionCache,
) {
	group := router.Group("/book-requests")
	group.Use(middlewares.JwtAccess(userRepo))

	group.Get("", middlewares.RequireAnyPermission(permissionCache, constants.PermBookRequestCreate, constants.PermBookRequestManage), controller.List)
	group.Post("", middlewares.RequirePermission(permissionCache, constants.PermBookRequestCreate), controller.Create)
	group.Patch("/:id", middlewares.RequirePermission(permissionCache, constants.PermBookRequestManage), controller.Review)
	group.Put("/:id", middlewares.RequirePermission(permissionCache, constants.PermBookRequestManage), controller.Review)
	group.Delete("/:id", middlewares.RequireAnyPermission(permissionCache, constants.PermBookRequestCreate, constants.PermBookRequestManage), controller.Delete)
}

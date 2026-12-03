package routes

import (
	"github.com/gofiber/fiber/v3"

	"novelhub/internal/controllers"
	"novelhub/internal/middlewares"
	"novelhub/internal/repositories"
	"novelhub/internal/services"
	"novelhub/pkg/constants"
)

func ReadAlongRoutes(
	router fiber.Router,
	controller *controllers.ReadAlongController,
	userRepo repositories.UserRepository,
	bookRepo repositories.BookDBRepository,
	permissionCache services.PermissionCache,
) {
	group := router.Group("/books/:book_id/read-along")
	group.Get("", middlewares.OptionalJwtAccess(userRepo), middlewares.RequirePermission(permissionCache, constants.PermBookRead, middlewares.BookLibraryAttr(bookRepo, "book_id")), controller.List)
	group.Post("", middlewares.JwtAccess(userRepo), middlewares.RequireAnyPermission(permissionCache, constants.PermBookEdit, constants.PermBookRead), controller.Link)
	group.Delete("/:linkId", middlewares.JwtAccess(userRepo), middlewares.RequireAnyPermission(permissionCache, constants.PermBookEdit, constants.PermBookRead), controller.Unlink)
}

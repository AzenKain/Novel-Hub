package controllers

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"novelhub/internal/dtos/request"
	"novelhub/internal/dtos/response"
	"novelhub/internal/services"
	"novelhub/pkg/apperrors"
	"novelhub/pkg/constants"
	"novelhub/pkg/validator"
)

type ReadAlongController struct {
	service         services.ReadAlongService
	permissionCache services.PermissionCache
}

func NewReadAlongController(service services.ReadAlongService, permissionCache services.PermissionCache) *ReadAlongController {
	return &ReadAlongController{
		service:         service,
		permissionCache: permissionCache,
	}
}

func (c *ReadAlongController) List(ctx fiber.Ctx) error {
	reqCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	bookID := ctx.Params("book_id")
	links, err := c.service.ListForBook(reqCtx, bookID, getOptionalClaims(ctx))
	if err != nil {
		return apperrors.HandleError(ctx, err)
	}
	return ctx.JSON(response.CommonResponse{Status: true, Data: links})
}

func (c *ReadAlongController) Link(ctx fiber.Ctx) error {
	reqCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	userID, ok := getUserIdFromLocals(ctx)
	if !ok {
		return ctx.Status(fiber.StatusUnauthorized).JSON(response.CommonResponse{Status: false, Message: "unauthorized"})
	}

	var dto request.UpsertReadAlongDto
	if errs := validator.ValidateBodyDto(ctx, &dto); errs != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{Status: false, Errors: errs})
	}

	link, err := c.service.Link(reqCtx, userID, ctx.Params("book_id"), dto)
	if err != nil {
		return apperrors.HandleError(ctx, err)
	}
	return ctx.Status(fiber.StatusCreated).JSON(response.CommonResponse{Status: true, Data: link})
}

func (c *ReadAlongController) Unlink(ctx fiber.Ctx) error {
	reqCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	userID, ok := getUserIdFromLocals(ctx)
	if !ok {
		return ctx.Status(fiber.StatusUnauthorized).JSON(response.CommonResponse{Status: false, Message: "unauthorized"})
	}

	canEdit := c.permissionCache != nil && c.permissionCache.Can(reqCtx, userID, constants.PermBookEdit, nil)
	if err := c.service.Unlink(reqCtx, userID, ctx.Params("book_id"), ctx.Params("linkId"), canEdit); err != nil {
		return apperrors.HandleError(ctx, err)
	}
	return ctx.JSON(response.CommonResponse{Status: true})
}

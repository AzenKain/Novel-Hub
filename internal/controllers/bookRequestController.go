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

type BookRequestController struct {
	service         services.BookRequestService
	permissionCache services.PermissionCache
}

func NewBookRequestController(service services.BookRequestService, permissionCache services.PermissionCache) *BookRequestController {
	return &BookRequestController{
		service:         service,
		permissionCache: permissionCache,
	}
}

func (c *BookRequestController) canManageRequests(ctx context.Context, fiberCtx fiber.Ctx) bool {
	claims, _ := fiberCtx.Locals("user_claims").(*response.JWTClaims)
	if claims == nil || c.permissionCache == nil {
		return false
	}
	return c.permissionCache.Can(ctx, claims.UId, constants.PermBookRequestManage, nil)
}

func (c *BookRequestController) List(ctx fiber.Ctx) error {
	reqCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	userID, ok := getUserIdFromLocals(ctx)
	if !ok {
		return ctx.Status(fiber.StatusUnauthorized).JSON(response.CommonResponse{Status: false, Message: "unauthorized"})
	}

	dto := &request.ListBookRequestsQuery{Limit: 20}
	if errs := validator.ValidateQueryDto(ctx, dto); errs != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{Status: false, Errors: errs})
	}
	if dto.Limit <= 0 || dto.Limit > 100 {
		dto.Limit = 20
	}

	canManage := c.canManageRequests(reqCtx, ctx)
	items, total, err := c.service.List(reqCtx, userID, canManage, dto)
	if err != nil {
		return apperrors.HandleError(ctx, err)
	}

	page := (dto.Offset / dto.Limit) + 1
	return ctx.Status(fiber.StatusOK).JSON(response.BuildPaginatedResponse(items, total, page, dto.Limit))
}

func (c *BookRequestController) Create(ctx fiber.Ctx) error {
	reqCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	userID, ok := getUserIdFromLocals(ctx)
	if !ok {
		return ctx.Status(fiber.StatusUnauthorized).JSON(response.CommonResponse{Status: false, Message: "unauthorized"})
	}

	var dto request.CreateBookRequestDto
	if errs := validator.ValidateBodyDto(ctx, &dto); errs != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{Status: false, Errors: errs})
	}

	res, err := c.service.Create(reqCtx, userID, &dto)
	if err != nil {
		return apperrors.HandleError(ctx, err)
	}
	return ctx.Status(fiber.StatusCreated).JSON(response.CommonResponse{Status: true, Data: res})
}

func (c *BookRequestController) Review(ctx fiber.Ctx) error {
	reqCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	userID, ok := getUserIdFromLocals(ctx)
	if !ok {
		return ctx.Status(fiber.StatusUnauthorized).JSON(response.CommonResponse{Status: false, Message: "unauthorized"})
	}

	id := ctx.Params("id")
	if id == "" {
		return apperrors.HandleError(ctx, apperrors.New(apperrors.ErrBadRequest, "missing request id"))
	}

	var dto request.UpdateBookRequestStatusDto
	if errs := validator.ValidateBodyDto(ctx, &dto); errs != nil {
		return ctx.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{Status: false, Errors: errs})
	}

	res, err := c.service.Review(reqCtx, id, userID, &dto)
	if err != nil {
		return apperrors.HandleError(ctx, err)
	}
	return ctx.Status(fiber.StatusOK).JSON(response.CommonResponse{Status: true, Data: res})
}

func (c *BookRequestController) Delete(ctx fiber.Ctx) error {
	reqCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	userID, ok := getUserIdFromLocals(ctx)
	if !ok {
		return ctx.Status(fiber.StatusUnauthorized).JSON(response.CommonResponse{Status: false, Message: "unauthorized"})
	}

	id := ctx.Params("id")
	if id == "" {
		return apperrors.HandleError(ctx, apperrors.New(apperrors.ErrBadRequest, "missing request id"))
	}

	canManage := c.canManageRequests(reqCtx, ctx)
	if err := c.service.Delete(reqCtx, id, userID, canManage); err != nil {
		return apperrors.HandleError(ctx, err)
	}
	return ctx.Status(fiber.StatusOK).JSON(response.CommonResponse{Status: true, Message: "Request deleted"})
}

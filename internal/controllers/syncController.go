package controllers

import (
	"context"
	"strings"
	"time"

	"novelhub/internal/dtos/request"
	"novelhub/internal/dtos/response"
	"novelhub/internal/services"
	"novelhub/pkg/apperrors"
	"novelhub/pkg/validator"

	"github.com/gofiber/fiber/v3"
)

type SyncController struct {
	syncService     services.SyncService
	settingsService services.SettingsService
}

func NewSyncController(syncService services.SyncService, settingsService services.SettingsService) *SyncController {
	return &SyncController{syncService: syncService, settingsService: settingsService}
}

func (ctrl *SyncController) GetProgress(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	bookID := c.Params("bookId")
	userID, _ := getUserIdFromLocals(c)

	res, err := ctrl.syncService.GetProgress(ctx, userID, bookID, getOptionalClaims(c))
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(response.CommonResponse{Status: true, Data: res})
}

func (ctrl *SyncController) UpdateProgress(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dto := &request.ProgressSyncDto{}
	if errs := validator.ValidateBodyDto(c, dto); errs != nil {
		return c.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{Status: false, Errors: errs})
	}

	userID, _ := getUserIdFromLocals(c)
	res, err := ctrl.syncService.UpdateProgress(ctx, userID, dto, getOptionalClaims(c))
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(response.CommonResponse{Status: true, Data: res})
}

func (ctrl *SyncController) GetKosyncSetup(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	claims, ok := getUserClaims(c)
	if !ok {
		return apperrors.HandleError(c, apperrors.New(apperrors.ErrUnauthorized, "Authentication required"))
	}
	res, err := ctrl.syncService.EnsureKosyncSetup(ctx, claims.UId, getBaseURL(c, ctrl.settingsService))
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(response.CommonResponse{Status: true, Data: res})
}

func (ctrl *SyncController) RegenerateKosyncSetup(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	claims, ok := getUserClaims(c)
	if !ok {
		return apperrors.HandleError(c, apperrors.New(apperrors.ErrUnauthorized, "Authentication required"))
	}
	res, err := ctrl.syncService.RegenerateKosyncSetup(ctx, claims.UId, getBaseURL(c, ctrl.settingsService))
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(response.CommonResponse{Status: true, Message: "KOReader sync credentials regenerated", Data: res})
}

func (ctrl *SyncController) RevokeKosyncSetup(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	claims, ok := getUserClaims(c)
	if !ok {
		return apperrors.HandleError(c, apperrors.New(apperrors.ErrUnauthorized, "Authentication required"))
	}
	if err := ctrl.syncService.RevokeKosyncSetup(ctx, claims.UId); err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(response.CommonResponse{Status: true, Message: "KOReader sync credentials revoked"})
}

func (ctrl *SyncController) KosyncAuthCheck(c fiber.Ctx) error {
	return c.JSON(response.KosyncAuthResponse{Authorized: "OK"})
}

func (ctrl *SyncController) KosyncHealthcheck(c fiber.Ctx) error {
	return c.JSON(response.KosyncHealthResponse{State: "OK"})
}

func (ctrl *SyncController) KosyncRegisterDisabled(c fiber.Ctx) error {
	return c.Status(fiber.StatusPaymentRequired).JSON(fiber.Map{
		"code":    2005,
		"message": "User registration is disabled. Generate KOReader sync credentials from your NovelHub profile.",
	})
}

func (ctrl *SyncController) KosyncGetProgress(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	document := c.Params("document")
	userID, _ := getUserIdFromLocals(c)

	res, err := ctrl.syncService.KosyncGetProgress(ctx, userID, document, getOptionalClaims(c))
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(res)
}

func (ctrl *SyncController) KosyncPushProgress(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dto := &request.KosyncPushProgressDto{}
	if errs := validator.ValidateBodyDto(c, dto); errs != nil {
		return c.Status(fiber.StatusBadRequest).JSON(response.CommonResponse{Status: false, Errors: errs})
	}
	if strings.TrimSpace(dto.Document) == "" {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"code":    2004,
			"message": "Field 'document' not provided.",
		})
	}

	userID, _ := getUserIdFromLocals(c)
	res, err := ctrl.syncService.KosyncPushProgress(ctx, userID, dto, getOptionalClaims(c))
	if err != nil {
		return apperrors.HandleError(c, err)
	}
	return c.JSON(res)
}

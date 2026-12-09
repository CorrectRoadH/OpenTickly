package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	"opentoggl/backend/apps/backend/internal/identity/application"
	"opentoggl/backend/apps/backend/internal/identity/domain"
)

func (handler *Handler) LoginTwoFactor(ctx context.Context, request webapi.TwoFactorLoginRequest) Response {
	auth, err := handler.service.CompleteTwoFactorLogin(ctx, request.ChallengeToken, application.TwoFactorMethod(request.Method), request.Code)
	if err != nil {
		return handler.twoFactorError(ctx, err, http.StatusUnauthorized)
	}
	return handler.loginResponse(ctx, auth)
}

func (handler *Handler) GetTwoFactorStatus(ctx context.Context, sessionID string) Response {
	user, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.twoFactorError(ctx, err, http.StatusBadRequest)
	}
	status, err := handler.service.TwoFactorStatus(ctx, user.ID)
	if err != nil {
		return handler.twoFactorError(ctx, err, http.StatusBadRequest)
	}
	return Response{StatusCode: http.StatusOK, Body: webapi.TwoFactorStatus{
		Available: status.Available, Enabled: status.EnabledAt != nil, EnabledAt: status.EnabledAt,
		RecoveryCodesRemaining: status.RecoveryCodesRemaining,
	}}
}

func (handler *Handler) SetupTwoFactor(ctx context.Context, sessionID string, request webapi.TwoFactorPasswordRequest) Response {
	user, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.twoFactorError(ctx, err, http.StatusBadRequest)
	}
	setup, err := handler.service.SetupTwoFactor(ctx, user.ID, sessionID, request.Password)
	if err != nil {
		return handler.twoFactorError(ctx, err, http.StatusBadRequest)
	}
	return Response{StatusCode: http.StatusOK, Body: webapi.TwoFactorSetup{Secret: setup.Secret, OtpauthUri: setup.URI}}
}

func (handler *Handler) EnableTwoFactor(ctx context.Context, sessionID string, request webapi.TwoFactorCodeRequest) Response {
	user, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.twoFactorError(ctx, err, http.StatusBadRequest)
	}
	codes, err := handler.service.EnableTwoFactor(ctx, user.ID, sessionID, request.Code)
	if err != nil {
		return handler.twoFactorError(ctx, err, http.StatusBadRequest)
	}
	return Response{StatusCode: http.StatusOK, Body: webapi.TwoFactorRecoveryCodes{RecoveryCodes: codes}}
}

func (handler *Handler) DisableTwoFactor(ctx context.Context, sessionID string, request webapi.TwoFactorPasswordRequest) Response {
	user, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.twoFactorError(ctx, err, http.StatusBadRequest)
	}
	if err := handler.service.DisableTwoFactor(ctx, user.ID, sessionID, request.Password); err != nil {
		return handler.twoFactorError(ctx, err, http.StatusBadRequest)
	}
	return Response{StatusCode: http.StatusNoContent}
}

func (handler *Handler) RegenerateTwoFactorRecoveryCodes(ctx context.Context, sessionID string, request webapi.TwoFactorPasswordRequest) Response {
	user, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.twoFactorError(ctx, err, http.StatusBadRequest)
	}
	codes, err := handler.service.RegenerateTwoFactorRecoveryCodes(ctx, user.ID, sessionID, request.Password)
	if err != nil {
		return handler.twoFactorError(ctx, err, http.StatusBadRequest)
	}
	return Response{StatusCode: http.StatusOK, Body: webapi.TwoFactorRecoveryCodes{RecoveryCodes: codes}}
}

func (handler *Handler) twoFactorError(ctx context.Context, err error, invalidCodeStatus int) Response {
	status, code, message := http.StatusInternalServerError, "internal_error", "Internal Server Error"
	switch {
	case errors.Is(err, application.ErrInvalidTwoFactorCode):
		status, code, message = invalidCodeStatus, "invalid_two_factor_code", err.Error()
	case errors.Is(err, application.ErrTwoFactorExpired):
		status, code, message = http.StatusUnauthorized, "two_factor_challenge_expired", err.Error()
	case errors.Is(err, application.ErrTwoFactorUnavailable):
		status, code, message = http.StatusServiceUnavailable, "two_factor_unavailable", err.Error()
	case errors.Is(err, application.ErrTwoFactorAlreadyEnabled):
		status, code, message = http.StatusConflict, "two_factor_already_enabled", err.Error()
	case errors.Is(err, application.ErrTwoFactorNotEnabled):
		status, code, message = http.StatusConflict, "two_factor_not_enabled", err.Error()
	case errors.Is(err, application.ErrTwoFactorSetupRequired):
		status, code, message = http.StatusConflict, "two_factor_setup_required", err.Error()
	case errors.Is(err, application.ErrInvalidTwoFactorPassword):
		status, code, message = http.StatusForbidden, "invalid_password", err.Error()
	case errors.Is(err, application.ErrSessionNotFound),
		errors.Is(err, domain.ErrUserDeactivated),
		errors.Is(err, domain.ErrUserDeleted),
		errors.Is(err, domain.ErrUserNotFound):
		status, code, message = http.StatusUnauthorized, "unauthorized", "Unauthorized"
	default:
		logger := handler.logger
		if logger == nil {
			logger = slog.Default()
		}
		logger.ErrorContext(ctx, "identity two-factor request failed", "error", err.Error())
	}
	return Response{StatusCode: status, Body: webapi.TwoFactorError{Code: code, Message: message}}
}

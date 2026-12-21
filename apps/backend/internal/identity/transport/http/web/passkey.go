package web

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	"opentoggl/backend/apps/backend/internal/identity/application"
	"opentoggl/backend/apps/backend/internal/identity/domain"

	"github.com/samber/lo"
)

func (handler *Handler) ListPasskeys(ctx context.Context, sessionID string) Response {
	user, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.passkeyError(ctx, err, http.StatusUnauthorized)
	}
	available, summaries, err := handler.service.ListPasskeys(ctx, user.ID)
	if err != nil {
		return handler.passkeyError(ctx, err, http.StatusBadRequest)
	}
	items := make([]webapi.PasskeySummary, 0, len(summaries))
	for _, s := range summaries {
		items = append(items, passkeySummaryToWeb(s))
	}
	return Response{
		StatusCode: http.StatusOK,
		Body: webapi.PasskeyListResponse{
			Available: available,
			Passkeys:  items,
		},
	}
}

func (handler *Handler) BeginPasskeyRegistration(ctx context.Context, sessionID string) Response {
	user, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.passkeyError(ctx, err, http.StatusUnauthorized)
	}
	result, err := handler.service.BeginPasskeyRegistration(ctx, user.ID)
	if err != nil {
		return handler.passkeyError(ctx, err, http.StatusBadRequest)
	}
	body, err := passkeyBeginToWeb(result)
	if err != nil {
		return handler.passkeyError(ctx, err, http.StatusInternalServerError)
	}
	return Response{StatusCode: http.StatusOK, Body: body}
}

func (handler *Handler) FinishPasskeyRegistration(
	ctx context.Context,
	sessionID string,
	request webapi.PasskeyRegisterFinishRequest,
) Response {
	user, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.passkeyError(ctx, err, http.StatusUnauthorized)
	}
	rawCredential, err := json.Marshal(request.Credential)
	if err != nil {
		return Response{StatusCode: http.StatusBadRequest, Body: webapi.PasskeyError{Code: "invalid_passkey", Message: "Invalid passkey payload"}}
	}
	summary, err := handler.service.FinishPasskeyRegistration(
		ctx,
		user.ID,
		request.ChallengeToken,
		lo.FromPtr(request.Name),
		rawCredential,
	)
	if err != nil {
		return handler.passkeyError(ctx, err, http.StatusBadRequest)
	}
	return Response{StatusCode: http.StatusCreated, Body: passkeySummaryToWeb(summary)}
}

func (handler *Handler) RenamePasskey(
	ctx context.Context,
	sessionID string,
	passkeyID int64,
	request webapi.PasskeyRenameRequest,
) Response {
	user, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.passkeyError(ctx, err, http.StatusUnauthorized)
	}
	summary, err := handler.service.RenamePasskey(ctx, user.ID, passkeyID, request.Name)
	if err != nil {
		return handler.passkeyError(ctx, err, http.StatusBadRequest)
	}
	return Response{StatusCode: http.StatusOK, Body: passkeySummaryToWeb(summary)}
}

func (handler *Handler) DeletePasskey(ctx context.Context, sessionID string, passkeyID int64) Response {
	user, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.passkeyError(ctx, err, http.StatusUnauthorized)
	}
	if err := handler.service.DeletePasskey(ctx, user.ID, passkeyID); err != nil {
		return handler.passkeyError(ctx, err, http.StatusBadRequest)
	}
	return Response{StatusCode: http.StatusNoContent}
}

func (handler *Handler) BeginPasskeyLogin(ctx context.Context) Response {
	result, err := handler.service.BeginPasskeyLogin(ctx)
	if err != nil {
		return handler.passkeyError(ctx, err, http.StatusBadRequest)
	}
	body, err := passkeyBeginToWeb(result)
	if err != nil {
		return handler.passkeyError(ctx, err, http.StatusInternalServerError)
	}
	return Response{StatusCode: http.StatusOK, Body: body}
}

func (handler *Handler) FinishPasskeyLogin(
	ctx context.Context,
	request webapi.PasskeyLoginFinishRequest,
) Response {
	rawCredential, err := json.Marshal(request.Credential)
	if err != nil {
		return Response{StatusCode: http.StatusUnauthorized, Body: webapi.PasskeyError{Code: "invalid_passkey", Message: "Invalid passkey payload"}}
	}
	auth, err := handler.service.FinishPasskeyLogin(ctx, request.ChallengeToken, rawCredential)
	if err != nil {
		return handler.passkeyError(ctx, err, http.StatusUnauthorized)
	}
	return handler.loginResponse(ctx, auth)
}

func passkeyBeginToWeb(result application.PasskeyBeginResult) (webapi.PasskeyBeginResponse, error) {
	var body webapi.PasskeyBeginResponse
	body.ChallengeToken = result.ChallengeToken
	if err := json.Unmarshal(result.OptionsRaw, &body.Options); err != nil {
		return webapi.PasskeyBeginResponse{}, err
	}
	return body, nil
}

func passkeySummaryToWeb(summary application.PasskeySummary) webapi.PasskeySummary {
	transports := summary.Transports
	if transports == nil {
		transports = []string{}
	}
	return webapi.PasskeySummary{
		Id:             int(summary.ID),
		Name:           summary.Name,
		CreatedAt:      summary.CreatedAt,
		LastUsedAt:     summary.LastUsedAt,
		BackupEligible: summary.BackupEligible,
		BackupState:    summary.BackupState,
		Transports:     transports,
	}
}

func (handler *Handler) passkeyError(ctx context.Context, err error, invalidStatus int) Response {
	status, code, message := http.StatusInternalServerError, "internal_error", "Internal Server Error"
	switch {
	case errors.Is(err, application.ErrPasskeysUnavailable):
		status, code, message = http.StatusServiceUnavailable, "passkeys_unavailable", err.Error()
	case errors.Is(err, domain.ErrPasskeyNameInvalid):
		status, code, message = http.StatusBadRequest, "invalid_passkey_name", err.Error()
	case errors.Is(err, application.ErrPasskeyChallengeExpired):
		status, code, message = http.StatusUnauthorized, "passkey_challenge_expired", err.Error()
	case errors.Is(err, application.ErrPasskeyCloned):
		status, code, message = http.StatusUnauthorized, "passkey_cloned", err.Error()
	case errors.Is(err, application.ErrInvalidPasskey):
		status, code, message = invalidStatus, "invalid_passkey", err.Error()
	case errors.Is(err, application.ErrPasskeyNotFound):
		status, code, message = http.StatusNotFound, "passkey_not_found", err.Error()
	case errors.Is(err, application.ErrPasskeyAlreadyRegistered):
		status, code, message = http.StatusConflict, "passkey_already_registered", err.Error()
	case errors.Is(err, application.ErrPasskeyLimitReached):
		status, code, message = http.StatusConflict, "passkey_limit_reached", err.Error()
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
		logger.ErrorContext(ctx, "identity passkey request failed", "error", err.Error())
	}
	return Response{StatusCode: status, Body: webapi.PasskeyError{Code: code, Message: message}}
}

package web

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/samber/lo"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	"opentoggl/backend/apps/backend/internal/identity/application"
	"opentoggl/backend/apps/backend/internal/identity/domain"

	openapi_types "github.com/oapi-codegen/runtime/types"
)

type Response struct {
	StatusCode int
	Body       any
	SessionID  string
}

type RegisterRequest struct {
	Email    string `json:"email"`
	FullName string `json:"fullname"`
	Password string `json:"password"`
	Timezone string `json:"timezone"`
}

type LoginRequest = webapi.LoginRequest

type ProfileRequest struct {
	CurrentPassword    string `json:"current_password"`
	Password           string `json:"password"`
	Email              string `json:"email"`
	FullName           string `json:"fullname"`
	Timezone           string `json:"timezone"`
	BeginningOfWeek    *int   `json:"beginning_of_week"`
	CountryID          *int64 `json:"country_id"`
	DefaultWorkspaceID *int64 `json:"default_workspace_id"`
}

type PreferencesRequest struct {
	DateFormat      string                `json:"date_format"`
	LanguageCode    string                `json:"language_code"`
	TimeOfDayFormat string                `json:"timeofday_format"`
	AlphaFeatures   []domain.AlphaFeature `json:"alpha_features"`
}

type SessionShellData struct {
	CurrentOrganizationID    *int
	CurrentWorkspaceID       *int
	OrganizationSubscription webapi.SubscriptionView
	WorkspaceSubscription    webapi.SubscriptionView
	Organizations            []webapi.OrganizationSettings
	Workspaces               []webapi.WorkspaceSettings
	WorkspaceCapabilities    webapi.CapabilitySnapshot
	WorkspaceQuota           webapi.QuotaWindow
}

type PreferencesResponse struct {
	AlphaFeatures       []domain.AlphaFeature `json:"alpha_features"`
	BeginningOfWeek     int                   `json:"beginningOfWeek"`
	CollapseTimeEntries bool                  `json:"collapseTimeEntries"`
	DateFormat          string                `json:"date_format"`
	DurationFormat      string                `json:"duration_format"`
	HideSidebarRight    bool                  `json:"hide_sidebar_right"`
	LanguageCode        string                `json:"language_code"`
	ManualEntryMode     string                `json:"manualEntryMode"`
	ManualMode          bool                  `json:"manualMode"`
	PgTimeZoneName      string                `json:"pg_time_zone_name"`
	ReportsCollapse     bool                  `json:"reports_collapse"`
	TimeOfDayFormat     string                `json:"timeofday_format"`
}

type SessionShellProvider interface {
	SessionShell(context.Context, application.UserSnapshot) (SessionShellData, error)
}

// SiteURLReader returns the public site URL configured by the instance admin.
type SiteURLReader interface {
	ReadSiteURL(ctx context.Context) string
}

type Handler struct {
	service       *application.Service
	shellProvider SessionShellProvider
	siteURL       SiteURLReader
	logger        *slog.Logger
}

func NewHandler(service *application.Service) *Handler {
	return &Handler{
		service: service,
		logger:  slog.Default(),
	}
}

func NewHandlerWithShell(service *application.Service, shellProvider SessionShellProvider, siteURL SiteURLReader) *Handler {
	return &Handler{
		service:       service,
		shellProvider: shellProvider,
		siteURL:       siteURL,
		logger:        slog.Default(),
	}
}

func (handler *Handler) Register(ctx context.Context, request RegisterRequest) Response {
	return handler.register(ctx, request, false)
}

// RegisterPreVerified registers a user whose email has already been verified
// out-of-band (e.g. via a workspace invite link). The email-verification
// flow is skipped and a session is issued immediately.
func (handler *Handler) RegisterPreVerified(ctx context.Context, request RegisterRequest) Response {
	return handler.register(ctx, request, true)
}

func (handler *Handler) register(ctx context.Context, request RegisterRequest, emailAlreadyVerified bool) Response {
	result, err := handler.service.Register(ctx, application.RegisterInput{
		Email:                request.Email,
		FullName:             request.FullName,
		Password:             request.Password,
		Timezone:             request.Timezone,
		EmailAlreadyVerified: emailAlreadyVerified,
	})
	if err != nil {
		return handler.mapError(ctx, "register", err)
	}

	if result.VerificationRequired {
		return Response{
			StatusCode: 200,
			Body: webapi.RegistrationPendingVerification{
				Email:                     openapi_types.Email(result.Email),
				EmailVerificationRequired: true,
			},
		}
	}

	bootstrap, err := handler.sessionBootstrap(ctx, result.Session.User)
	if err != nil {
		return handler.mapError(ctx, "register", err)
	}

	return Response{
		StatusCode: 201,
		Body:       bootstrap,
		SessionID:  result.Session.SessionID,
	}
}

func (handler *Handler) VerifyEmail(ctx context.Context, token string) Response {
	auth, err := handler.service.VerifyEmail(ctx, token)
	if err != nil {
		return handler.mapError(ctx, "verify_email", err)
	}

	bootstrap, err := handler.sessionBootstrap(ctx, auth.User)
	if err != nil {
		return handler.mapError(ctx, "verify_email", err)
	}

	return Response{
		StatusCode: 200,
		Body:       bootstrap,
		SessionID:  auth.SessionID,
	}
}

func (handler *Handler) Login(ctx context.Context, request LoginRequest) Response {
	auth, err := handler.service.LoginBasic(ctx, domain.BasicCredentials{
		Username: request.Email,
		Password: request.Password,
	})
	var challenge *application.TwoFactorChallenge
	if errors.As(err, &challenge) {
		return Response{StatusCode: 202, Body: webapi.TwoFactorChallenge{
			ChallengeToken: challenge.Token,
			ExpiresAt:      challenge.ExpiresAt,
			Methods:        []webapi.TwoFactorMethod{webapi.TwoFactorMethodTOTP, webapi.TwoFactorMethodRecoveryCode},
		}}
	}
	if err != nil {
		return handler.mapError(ctx, "login", err)
	}
	return handler.loginResponse(ctx, auth)
}

func (handler *Handler) loginResponse(ctx context.Context, auth application.AuthenticatedSession) Response {
	bootstrap, err := handler.sessionBootstrap(ctx, auth.User)
	if err != nil {
		return handler.mapError(ctx, "login", err)
	}

	return Response{
		StatusCode: 200,
		Body:       bootstrap,
		SessionID:  auth.SessionID,
	}
}

func (handler *Handler) Logout(ctx context.Context, sessionID string) Response {
	if err := handler.service.Logout(ctx, sessionID); err != nil {
		return handler.mapError(ctx, "logout", err)
	}

	return Response{StatusCode: 204}
}

func (handler *Handler) GetSession(ctx context.Context, sessionID string) Response {
	user, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.mapError(ctx, "get_session", err)
	}

	bootstrap, err := handler.sessionBootstrap(ctx, user)
	if err != nil {
		return handler.mapError(ctx, "get_session", err)
	}

	return Response{
		StatusCode: 200,
		Body:       bootstrap,
	}
}

func (handler *Handler) GetProfile(ctx context.Context, sessionID string) Response {
	user, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.mapError(ctx, "get_profile", err)
	}

	return Response{
		StatusCode: 200,
		Body:       profileBody(user, user.DefaultWorkspaceID),
	}
}

func (handler *Handler) UpdateProfile(ctx context.Context, sessionID string, request ProfileRequest) Response {
	user, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.mapError(ctx, "update_profile", err)
	}

	updated, err := handler.service.UpdateProfile(ctx, user.ID, domain.ProfileUpdate{
		CurrentPassword:    request.CurrentPassword,
		Password:           request.Password,
		Email:              request.Email,
		FullName:           request.FullName,
		Timezone:           request.Timezone,
		BeginningOfWeek:    request.BeginningOfWeek,
		CountryID:          request.CountryID,
		DefaultWorkspaceID: request.DefaultWorkspaceID,
	})
	if err != nil {
		return handler.mapError(ctx, "update_profile", err)
	}

	return Response{
		StatusCode: 200,
		Body:       profileBody(updated, updated.DefaultWorkspaceID),
	}
}

/*
ResetAPIToken rotates the current user's API token and returns the updated token
using the minimal web shell response shape.
*/
func (handler *Handler) ResetAPIToken(ctx context.Context, sessionID string) Response {
	user, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.mapError(ctx, "reset_api_token", err)
	}

	token, err := handler.service.ResetAPIToken(ctx, user.ID)
	if err != nil {
		return handler.mapError(ctx, "reset_api_token", err)
	}

	return Response{
		StatusCode: 200,
		Body:       webapi.CurrentUserAPIToken{ApiToken: token},
	}
}

func (handler *Handler) GetPreferences(ctx context.Context, sessionID string, client string) Response {
	user, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.mapError(ctx, "get_preferences", err)
	}

	preferences, err := handler.service.GetPreferences(ctx, user.ID, client)
	if err != nil {
		return handler.mapError(ctx, "get_preferences", err)
	}

	return Response{
		StatusCode: 200,
		Body:       preferencesBody(user, preferences),
	}
}

func (handler *Handler) UpdatePreferences(ctx context.Context, sessionID string, client string, request PreferencesRequest) Response {
	user, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.mapError(ctx, "update_preferences", err)
	}

	update := domain.Preferences{
		DateFormat:      request.DateFormat,
		LanguageCode:    request.LanguageCode,
		TimeOfDayFormat: normalizeTimeOfDayFormat(request.TimeOfDayFormat),
		AlphaFeatures:   request.AlphaFeatures,
	}

	if err := handler.service.UpdatePreferences(ctx, user.ID, client, update); err != nil {
		return handler.mapError(ctx, "update_preferences", err)
	}

	updatedUser, err := handler.service.ResolveCurrentUser(ctx, sessionID)
	if err != nil {
		return handler.mapError(ctx, "update_preferences", err)
	}
	preferences, err := handler.service.GetPreferences(ctx, updatedUser.ID, client)
	if err != nil {
		return handler.mapError(ctx, "update_preferences", err)
	}

	return Response{
		StatusCode: 200,
		Body:       preferencesBody(updatedUser, preferences),
	}
}

func (handler *Handler) sessionBootstrap(
	ctx context.Context,
	user application.UserSnapshot,
) (webapi.SessionBootstrap, error) {
	shell := SessionShellData{
		Organizations: []webapi.OrganizationSettings{},
		Workspaces:    []webapi.WorkspaceSettings{},
	}
	if handler.shellProvider != nil {
		resolved, err := handler.shellProvider.SessionShell(ctx, user)
		if err != nil {
			return webapi.SessionBootstrap{}, err
		}
		shell = resolved
		if shell.Organizations == nil {
			shell.Organizations = []webapi.OrganizationSettings{}
		}
		if shell.Workspaces == nil {
			shell.Workspaces = []webapi.WorkspaceSettings{}
		}
	}

	defaultWorkspaceID := user.DefaultWorkspaceID
	defaultWorkspaceExists := lo.ContainsBy(shell.Workspaces, func(workspace webapi.WorkspaceSettings) bool {
		return int64(workspace.Id) == defaultWorkspaceID
	})
	if !defaultWorkspaceExists && shell.CurrentWorkspaceID != nil {
		defaultWorkspaceID = int64(*shell.CurrentWorkspaceID)
	}

	var siteURL string
	if handler.siteURL != nil {
		siteURL = handler.siteURL.ReadSiteURL(ctx)
	}

	return webapi.SessionBootstrap{
		CurrentOrganizationId:    shell.CurrentOrganizationID,
		CurrentWorkspaceId:       shell.CurrentWorkspaceID,
		OrganizationSubscription: shell.OrganizationSubscription,
		User:                     profileBody(user, defaultWorkspaceID),
		WorkspaceSubscription:    shell.WorkspaceSubscription,
		Organizations:            shell.Organizations,
		Workspaces:               shell.Workspaces,
		WorkspaceCapabilities:    shell.WorkspaceCapabilities,
		WorkspaceQuota:           shell.WorkspaceQuota,
		SiteUrl:                  siteURL,
	}, nil
}

func profileBody(user application.UserSnapshot, defaultWorkspaceID int64) webapi.CurrentUserProfile {
	return webapi.CurrentUserProfile{
		N2faEnabled:        user.TwoFactorEnabled,
		ApiToken:           user.APIToken,
		BeginningOfWeek:    user.BeginningOfWeek,
		CountryId:          int(user.CountryID),
		DefaultWorkspaceId: int(defaultWorkspaceID),
		Email:              openapi_types.Email(user.Email),
		Fullname:           user.FullName,
		HasPassword:        user.HasPassword,
		Id:                 int(user.ID),
		ImageUrl:           webAvatarURL(user.AvatarStorageKey),
		IsInstanceAdmin:    user.IsInstanceAdmin,
		Timezone:           user.Timezone,
	}
}

func preferencesBody(user application.UserSnapshot, preferences domain.Preferences) PreferencesResponse {
	return PreferencesResponse{
		AlphaFeatures:       preferences.AlphaFeatures,
		BeginningOfWeek:     user.BeginningOfWeek,
		CollapseTimeEntries: false,
		DateFormat:          preferences.DateFormat,
		DurationFormat:      "improved",
		HideSidebarRight:    false,
		LanguageCode:        preferences.LanguageCode,
		ManualEntryMode:     "timer",
		ManualMode:          false,
		PgTimeZoneName:      user.Timezone,
		ReportsCollapse:     false,
		TimeOfDayFormat:     preferences.TimeOfDayFormat,
	}
}

func (handler *Handler) mapError(ctx context.Context, operation string, err error) Response {
	switch {
	case errors.Is(err, domain.ErrInvalidEmail),
		errors.Is(err, domain.ErrInvalidFullName),
		errors.Is(err, domain.ErrInvalidPassword),
		errors.Is(err, domain.ErrCurrentPasswordRequired),
		errors.Is(err, domain.ErrCurrentPasswordInvalid),
		errors.Is(err, domain.ErrInvalidDateFormat),
		errors.Is(err, domain.ErrInvalidTimeOfDayFormat),
		errors.Is(err, domain.ErrInvalidTimezone),
		errors.Is(err, domain.ErrPreferencesFieldProtected),
		errors.Is(err, application.ErrUnknownAlphaFeature),
		errors.Is(err, application.ErrUnknownPreferencesClient):
		return Response{StatusCode: 400, Body: err.Error()}
	case errors.Is(err, application.ErrSessionNotFound):
		return Response{StatusCode: 401, Body: "Unauthorized"}
	case errors.Is(err, application.ErrRegistrationClosed):
		return Response{StatusCode: 403, Body: "Registration is currently closed."}
	case errors.Is(err, domain.ErrEmailAlreadyRegistered):
		return Response{StatusCode: 409, Body: err.Error()}
	case errors.Is(err, domain.ErrUserPendingVerification):
		return Response{StatusCode: 403, Body: "Email verification is required. Please check your inbox."}
	case errors.Is(err, application.ErrTwoFactorLoginRequired):
		return Response{StatusCode: 403, Body: err.Error()}
	case errors.Is(err, application.ErrVerificationTokenInvalid):
		return Response{StatusCode: 400, Body: "Invalid verification token."}
	case errors.Is(err, application.ErrVerificationTokenExpired):
		return Response{StatusCode: 400, Body: "Verification token has expired."}
	case errors.Is(err, domain.ErrUserNotFound):
		return Response{StatusCode: 404, Body: "User does not exist."}
	case errors.Is(err, domain.ErrInvalidCredentials):
		return Response{StatusCode: 403, Body: "Incorrect password."}
	case errors.Is(err, domain.ErrUserDeactivated),
		errors.Is(err, domain.ErrUserDeleted):
		return Response{StatusCode: 403, Body: "Account is disabled."}
	default:
		logger := handler.logger
		if logger == nil {
			logger = slog.Default()
		}
		logger.ErrorContext(ctx, "identity web handler error", "operation", operation, "error", err.Error())
		return Response{StatusCode: 500, Body: err.Error()}
	}
}

func normalizeTimeOfDayFormat(value string) string {
	if strings.TrimSpace(value) == "h:mm a" {
		return "h:mm A"
	}
	return value
}

func webAvatarURL(storageKey string) *string {
	if storageKey == "" {
		return nil
	}
	url := "/files/" + storageKey
	return &url
}

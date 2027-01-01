package bootstrap

import (
	"errors"
	"net/http"
	"strings"

	httpapp "opentoggl/backend/apps/backend/internal/http"
	publictrackapi "opentoggl/backend/apps/backend/internal/http/generated/publictrack"
	"opentoggl/backend/apps/backend/internal/http/httperror"
	"opentoggl/backend/apps/backend/internal/http/inprocess"
	application "opentoggl/backend/apps/backend/internal/identity/application"
	identitydomain "opentoggl/backend/apps/backend/internal/identity/domain"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/labstack/echo/v5"
)

const publicTrackUserContextKey = "public_track_user"

func newPublicTrackRoutes(handlers *routeHandlers) (httpapp.RouteRegistrar, error) {
	swagger, err := publictrackapi.GetSwagger()
	if err != nil {
		return nil, err
	}

	allowTrackTimeEntryCreationWithoutWorkspacePath(swagger)
	swagger = withAbsoluteTrackPaths(swagger, "/api/v9")
	allowTrackTaskIDNullClearing(swagger)
	validator, err := httpapp.NewOpenAPIValidator(swagger, skipPublicTrackOpenAPIValidation, handlers.authenticatePublicTrack)
	if err != nil {
		return nil, err
	}

	return func(server *echo.Echo) {
		group := server.Group("/api/v9")
		group.Use(validator)
		group.Use(memberAccessPolicy(handlers))
		group.Use(newAuditLogMiddleware(handlers))
		openAPIServer := newPublicTrackOpenAPIServer(handlers)
		publictrackapi.RegisterHandlers(group, openAPIServer)
		group.POST(trackTimeEntriesPath, openAPIServer.PostTimeEntries)
	}, nil
}

func withAbsoluteTrackPaths(swagger *openapi3.T, basePath string) *openapi3.T {
	swagger.Servers = nil

	trimmedBasePath := strings.TrimRight(strings.TrimSpace(basePath), "/")
	if trimmedBasePath == "" || swagger.Paths == nil {
		return swagger
	}

	updatedPaths := openapi3.NewPathsWithCapacity(swagger.Paths.Len())
	for path, item := range swagger.Paths.Map() {
		updatedPaths.Set(trimmedBasePath+path, item)
	}
	swagger.Paths = updatedPaths
	return swagger
}

// allowTrackTaskIDNullClearing relaxes the `timeentry.Payload` schema so that
// `task_id` / `tid` accept an explicit JSON null as a clearing signal. The
// upstream Toggl swagger (which we treat as read-only per CLAUDE.md) only
// marks `project_id` / `pid` as `x-nullable`; without this in-memory patch the
// OpenAPI request validator rejects `task_id: null` with a 400 before the
// handler can interpret it, so switching a time entry's project while a task
// is still attached leaves the stale `task_id` in place and fails with
// "catalog task not found" on the server-side reference check.
func allowTrackTaskIDNullClearing(swagger *openapi3.T) {
	if swagger == nil || swagger.Components == nil || swagger.Components.Schemas == nil {
		return
	}
	payload := swagger.Components.Schemas["timeentry.Payload"]
	if payload == nil || payload.Value == nil || payload.Value.Properties == nil {
		return
	}
	for _, field := range []string{"task_id", "tid"} {
		prop := payload.Value.Properties[field]
		if prop == nil || prop.Value == nil {
			continue
		}
		prop.Value.Nullable = true
	}
}

func skipPublicTrackOpenAPIValidation(ctx *echo.Context) bool {
	path := strings.TrimSpace(ctx.Request().URL.Path)

	// The upstream swagger spec lacks consumes: ["multipart/form-data"] on
	// several file-upload endpoints, so the OAPI validator tries to parse the
	// multipart body as JSON. Skip validation for these; the handlers validate
	// uploads themselves.
	if ctx.Request().Method == http.MethodPost && isMultipartUploadPath(path) {
		return true
	}

	if ctx.Request().Method != http.MethodPatch {
		return false
	}

	if !strings.HasPrefix(path, "/api/v9/workspaces/") {
		return false
	}
	if strings.HasSuffix(path, "/stop") || !strings.Contains(path, "/time_entries/") {
		return false
	}

	// The public Track OpenAPI spec defines both:
	//   /workspaces/{workspace_id}/time_entries/{time_entry_id}
	//   /workspaces/{workspace_id}/time_entries/{time_entry_ids}
	//
	// OAPI path resolution can misclassify PATCH requests against the batch path
	// as "method not allowed" because the single-entry path item does not expose
	// PATCH. Skipping validator matching for batch-style time-entry PATCH keeps
	// routing deterministic while the request is still validated by the handler
	// bind + application layer below.
	return true
}

func isMultipartUploadPath(path string) bool {
	switch {
	case path == "/api/v9/avatars":
		return true
	case strings.HasPrefix(path, "/api/v9/workspaces/") && strings.HasSuffix(path, "/logo"):
		return true
	case strings.HasPrefix(path, "/api/v9/workspaces/") && strings.HasSuffix(path, "/expenses/upload"):
		return true
	default:
		return false
	}
}

func publicTrackCredentials(ctx *echo.Context) (identitydomain.BasicCredentials, error) {
	username, password, ok := ctx.Request().BasicAuth()
	if !ok {
		return identitydomain.BasicCredentials{}, httperror.New(http.StatusForbidden, "User does not have access to this resource.")
	}

	return identitydomain.BasicCredentials{
		Username: username,
		Password: password,
	}, nil
}

func (handlers *routeHandlers) publicTrackUser(ctx *echo.Context) (*application.UserSnapshot, error) {
	if cached, ok := ctx.Get(publicTrackUserContextKey).(*application.UserSnapshot); ok && cached != nil {
		return cached, nil
	}

	// A trusted in-process caller (MCP dispatch for an OAuth grant) takes
	// precedence; network requests cannot carry it.
	if userID, ok := inprocess.UserID(ctx.Request().Context()); ok {
		user, resolveErr := handlers.identityApp.ResolveUserByID(ctx.Request().Context(), userID)
		switch {
		case resolveErr == nil:
			ctx.Set(publicTrackUserContextKey, &user)
			return &user, nil
		case errors.Is(resolveErr, identitydomain.ErrUserNotFound),
			errors.Is(resolveErr, identitydomain.ErrInvalidCredentials),
			errors.Is(resolveErr, identitydomain.ErrUserDeactivated),
			errors.Is(resolveErr, identitydomain.ErrUserDeleted):
			return nil, httperror.New(http.StatusForbidden, "User does not have access to this resource.").WithCause(resolveErr)
		default:
			return nil, httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(resolveErr)
		}
	}

	credentials, err := publicTrackCredentials(ctx)
	if err == nil {
		user, resolveErr := handlers.identityApp.ResolveBasicUser(ctx.Request().Context(), credentials)
		switch {
		case resolveErr == nil:
			ctx.Set(publicTrackUserContextKey, &user)
			return &user, nil
		case errors.Is(resolveErr, application.ErrTwoFactorUseAPIToken):
			return nil, httperror.New(http.StatusForbidden, resolveErr.Error())
		case errors.Is(resolveErr, identitydomain.ErrInvalidCredentials),
			errors.Is(resolveErr, identitydomain.ErrUserDeactivated),
			errors.Is(resolveErr, identitydomain.ErrUserDeleted):
			return nil, httperror.New(http.StatusForbidden, "User does not have access to this resource.").WithCause(err)
		default:
			return nil, httperror.New(http.StatusInternalServerError, "Internal Server Error").WithCause(err)
		}
	}

	currentSessionID := sessionID(ctx)
	if currentSessionID == "" {
		return nil, err
	}

	user, resolveErr := handlers.identityApp.ResolveCurrentUser(ctx.Request().Context(), currentSessionID)
	switch {
	case resolveErr == nil:
		ctx.Set(publicTrackUserContextKey, &user)
		return &user, nil
	case errors.Is(resolveErr, application.ErrSessionNotFound),
		errors.Is(resolveErr, identitydomain.ErrInvalidCredentials),
		errors.Is(resolveErr, identitydomain.ErrUserDeactivated),
		errors.Is(resolveErr, identitydomain.ErrUserDeleted):
		return nil, httperror.New(http.StatusForbidden, "User does not have access to this resource.")
	default:
		return nil, httperror.New(http.StatusInternalServerError, "Internal Server Error")
	}
}

func (handlers *routeHandlers) authenticatePublicTrack(c *echo.Context) error {
	_, err := handlers.publicTrackUser(c)
	return err
}

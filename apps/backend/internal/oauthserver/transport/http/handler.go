// Package http serves the OAuth 2.1 protocol endpoints: discovery, authorize,
// token, revoke, and dynamic client registration.
package http

import (
	"context"
	"errors"
	"html/template"
	"log/slog"
	"net/http"

	"opentoggl/backend/apps/backend/internal/oauthserver/application"
	"opentoggl/backend/apps/backend/internal/oauthserver/domain"

	"github.com/labstack/echo/v5"
)

const maxRequestBody = 64 << 10

// Limiter throttles client registration per caller IP.
type Limiter interface {
	Allow(key string) (bool, error)
}

type Handler struct {
	service  *application.Service
	register Limiter
}

func NewHandler(service *application.Service, registerLimiter Limiter) *Handler {
	return &Handler{service: service, register: registerLimiter}
}

// Register mounts the protocol endpoints. Discovery, token, revoke and
// register answer CORS requests from any origin: they never read cookies.
func (handler *Handler) Register(server *echo.Echo) {
	server.GET("/.well-known/oauth-authorization-server", cors(handler.authorizationServerMetadata))
	server.GET("/.well-known/oauth-protected-resource/mcp", cors(handler.protectedResourceMetadata))
	server.GET("/oauth/authorize", handler.authorize)
	server.POST("/oauth/token", cors(handler.token))
	server.POST("/oauth/revoke", cors(handler.revoke))
	server.POST("/oauth/register", cors(handler.registerClient))
	for _, path := range []string{
		"/.well-known/oauth-authorization-server", "/.well-known/oauth-protected-resource/mcp",
		"/oauth/token", "/oauth/revoke", "/oauth/register",
	} {
		server.OPTIONS(path, cors(func(ctx *echo.Context) error { return ctx.NoContent(http.StatusNoContent) }))
	}
}

func cors(next echo.HandlerFunc) echo.HandlerFunc {
	return func(ctx *echo.Context) error {
		headers := ctx.Response().Header()
		headers.Set("Access-Control-Allow-Origin", "*")
		headers.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		headers.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, MCP-Protocol-Version")
		headers.Set("Access-Control-Max-Age", "86400")
		return next(ctx)
	}
}

func noStore(ctx *echo.Context) {
	ctx.Response().Header().Set("Cache-Control", "no-store")
	ctx.Response().Header().Set("Pragma", "no-cache")
}

type errorResponse struct {
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description,omitempty"`
}

// writeError renders protocol and infrastructure errors as RFC 6749 JSON.
func writeError(ctx *echo.Context, err error) error {
	noStore(ctx)
	var protocolErr *application.Error
	switch {
	case errors.As(err, &protocolErr):
		status := http.StatusBadRequest
		if protocolErr.Code == application.CodeInvalidClient {
			status = http.StatusUnauthorized
		}
		return ctx.JSON(status, errorResponse{Error: protocolErr.Code, ErrorDescription: protocolErr.Description})
	case errors.Is(err, application.ErrUnavailable):
		return ctx.JSON(http.StatusServiceUnavailable, errorResponse{Error: "temporarily_unavailable", ErrorDescription: err.Error()})
	default:
		logError(ctx.Request().Context(), err)
		return ctx.JSON(http.StatusInternalServerError, errorResponse{Error: "server_error"})
	}
}

func logError(ctx context.Context, err error) {
	slog.ErrorContext(ctx, "oauth request failed", "error", err.Error())
}

func (handler *Handler) site(ctx *echo.Context) (domain.Site, bool, error) {
	site, err := handler.service.Site(ctx.Request().Context())
	if err != nil {
		return domain.Site{}, false, writeError(ctx, err)
	}
	return site, true, nil
}

var errorPage = template.Must(template.New("oauth-error").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Authorization failed · OpenTickly</title>
<style>body{font-family:system-ui,sans-serif;max-width:32rem;margin:4rem auto;padding:0 1rem;color:#1f1f1f}</style>
</head><body><h1>Authorization failed</h1><p>{{.}}</p><p>Return to the application and try connecting again.</p></body></html>`))

func renderErrorPage(ctx *echo.Context, status int, message string) error {
	noStore(ctx)
	ctx.Response().Header().Set("Content-Type", "text/html; charset=utf-8")
	ctx.Response().Header().Set("Referrer-Policy", "no-referrer")
	ctx.Response().WriteHeader(status)
	return errorPage.Execute(ctx.Response(), message)
}

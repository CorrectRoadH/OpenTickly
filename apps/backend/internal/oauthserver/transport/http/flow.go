package http

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"time"

	"opentoggl/backend/apps/backend/internal/oauthserver/application"
	"opentoggl/backend/apps/backend/internal/oauthserver/domain"

	"github.com/labstack/echo/v5"
)

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

// registrationResponse is the RFC 7591 §3.2.1 client information response.
type registrationResponse struct {
	ClientID                string   `json:"client_id"`
	ClientIDIssuedAt        int64    `json:"client_id_issued_at"`
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

func (handler *Handler) authorize(ctx *echo.Context) error {
	query := ctx.Request().URL.Query()
	for _, values := range query {
		if len(values) > 1 {
			return renderErrorPage(ctx, http.StatusBadRequest, "The authorization request repeats a parameter.")
		}
	}
	target, err := handler.service.StartAuthorization(ctx.Request().Context(), application.AuthorizeParams{
		ResponseType:        query.Get("response_type"),
		ClientID:            query.Get("client_id"),
		RedirectURI:         query.Get("redirect_uri"),
		CodeChallenge:       query.Get("code_challenge"),
		CodeChallengeMethod: query.Get("code_challenge_method"),
		State:               query.Get("state"),
		Resource:            query.Get("resource"),
		Scope:               query.Get("scope"),
	})
	var pageErr *application.PageError
	switch {
	case err == nil:
		noStore(ctx)
		return ctx.Redirect(http.StatusFound, target)
	case errors.As(err, &pageErr):
		return renderErrorPage(ctx, http.StatusBadRequest, pageErr.Message)
	case errors.Is(err, application.ErrUnavailable):
		return renderErrorPage(ctx, http.StatusServiceUnavailable, "OAuth is not available until the administrator configures the site URL.")
	default:
		logError(ctx.Request().Context(), err)
		return renderErrorPage(ctx, http.StatusInternalServerError, "Something went wrong. Try again later.")
	}
}

func (handler *Handler) token(ctx *echo.Context) error {
	form, err := parseForm(ctx)
	if err != nil {
		return writeError(ctx, err)
	}
	var response application.TokenResponse
	switch form.Get("grant_type") {
	case "authorization_code":
		response, err = handler.service.ExchangeCode(ctx.Request().Context(), application.CodeExchange{
			Code:         form.Get("code"),
			RedirectURI:  form.Get("redirect_uri"),
			ClientID:     form.Get("client_id"),
			CodeVerifier: form.Get("code_verifier"),
			Resource:     form.Get("resource"),
		})
	case "refresh_token":
		response, err = handler.service.Refresh(ctx.Request().Context(), application.RefreshRequest{
			RefreshToken: form.Get("refresh_token"),
			ClientID:     form.Get("client_id"),
			Scope:        form.Get("scope"),
		})
	case "":
		err = &application.Error{Code: application.CodeInvalidRequest, Description: "grant_type is required"}
	default:
		err = &application.Error{Code: application.CodeUnsupportedGrantType, Description: "grant_type must be authorization_code or refresh_token"}
	}
	if err != nil {
		return writeError(ctx, err)
	}
	noStore(ctx)
	return ctx.JSON(http.StatusOK, tokenResponse{
		AccessToken:  response.AccessToken,
		TokenType:    "Bearer",
		ExpiresIn:    response.ExpiresIn,
		RefreshToken: response.RefreshToken,
		Scope:        domain.JoinScopes(response.Scopes),
	})
}

func (handler *Handler) revoke(ctx *echo.Context) error {
	form, err := parseForm(ctx)
	if err == nil {
		err = handler.service.Revoke(ctx.Request().Context(), form.Get("token"), form.Get("client_id"))
	}
	if err != nil {
		return writeError(ctx, err)
	}
	noStore(ctx)
	return ctx.NoContent(http.StatusOK)
}

func (handler *Handler) registerClient(ctx *echo.Context) error {
	allowed, err := handler.register.Allow(ctx.RealIP())
	if err != nil {
		return writeError(ctx, err)
	}
	if !allowed {
		noStore(ctx)
		return ctx.JSON(http.StatusTooManyRequests, errorResponse{Error: "rate_limited", ErrorDescription: "Too many client registrations. Try again later."})
	}
	if mediaType(ctx) != "application/json" {
		return writeError(ctx, &application.Error{Code: application.CodeInvalidClientMetadata, Description: "the request body must be application/json"})
	}
	var metadata domain.ClientMetadata
	decoder := json.NewDecoder(http.MaxBytesReader(ctx.Response(), ctx.Request().Body, maxRequestBody))
	if err := decoder.Decode(&metadata); err != nil {
		return writeError(ctx, &application.Error{Code: application.CodeInvalidClientMetadata, Description: "the request body is not valid client metadata"})
	}
	client, err := handler.service.RegisterClient(ctx.Request().Context(), metadata)
	if err != nil {
		return writeError(ctx, err)
	}
	noStore(ctx)
	return ctx.JSON(http.StatusCreated, registrationResponse{
		ClientID:                client.ID,
		ClientIDIssuedAt:        time.Now().Unix(),
		ClientName:              client.Name,
		RedirectURIs:            client.RedirectURIs,
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		ResponseTypes:           []string{"code"},
		TokenEndpointAuthMethod: "none",
	})
}

// parseForm reads a form-encoded body; repeated parameters are rejected
// (RFC 6749 §3.1).
func parseForm(ctx *echo.Context) (url.Values, error) {
	if mediaType(ctx) != "application/x-www-form-urlencoded" {
		return nil, &application.Error{Code: application.CodeInvalidRequest, Description: "the request body must be application/x-www-form-urlencoded"}
	}
	request := ctx.Request()
	request.Body = http.MaxBytesReader(ctx.Response(), request.Body, maxRequestBody)
	if err := request.ParseForm(); err != nil {
		return nil, &application.Error{Code: application.CodeInvalidRequest, Description: "the request body could not be parsed"}
	}
	for _, values := range request.PostForm {
		if len(values) > 1 {
			return nil, &application.Error{Code: application.CodeInvalidRequest, Description: "a parameter is repeated"}
		}
	}
	return request.PostForm, nil
}

func mediaType(ctx *echo.Context) string {
	value, _, err := mime.ParseMediaType(ctx.Request().Header.Get("Content-Type"))
	if err != nil {
		return ""
	}
	return value
}

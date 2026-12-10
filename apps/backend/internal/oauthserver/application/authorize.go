package application

import (
	"context"
	"errors"
	"net/url"

	"opentoggl/backend/apps/backend/internal/oauthserver/domain"
)

// AuthorizeParams are the query parameters of GET /oauth/authorize.
type AuthorizeParams struct {
	ResponseType        string
	ClientID            string
	RedirectURI         string
	CodeChallenge       string
	CodeChallengeMethod string
	State               string
	Resource            string
	Scope               string
}

// StartAuthorization validates an authorization request and returns where the
// browser goes next: the consent page, or the client with an error. Client
// and redirect_uri problems return *PageError and must never redirect.
func (service *Service) StartAuthorization(ctx context.Context, params AuthorizeParams) (string, error) {
	site, err := service.Site(ctx)
	if err != nil {
		return "", err
	}
	client, err := service.ResolveClient(ctx, params.ClientID)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidClient) || errors.Is(err, domain.ErrInvalidClientMetadata) {
			return "", &PageError{Message: "The application's client_id is not valid."}
		}
		return "", err
	}
	if !domain.MatchRedirectURI(client.RedirectURIs, params.RedirectURI) {
		return "", &PageError{Message: "The application's redirect_uri is not registered."}
	}

	fail := func(code, description string) (string, error) {
		return errorRedirect(site, params.RedirectURI, params.State, code, description), nil
	}
	if params.ResponseType != "code" {
		return fail(CodeUnsupportedResponseType, "response_type must be code")
	}
	if params.Resource != site.Resource() {
		return fail(CodeInvalidTarget, "resource must be "+site.Resource())
	}
	if params.CodeChallengeMethod != domain.CodeChallengeMethodS256 || !domain.ValidCodeChallenge(params.CodeChallenge) {
		return fail(CodeInvalidRequest, "a PKCE code_challenge with code_challenge_method=S256 is required")
	}
	if params.State == "" {
		return fail(CodeInvalidRequest, "state is required")
	}
	scopes, err := domain.ParseScopes(params.Scope)
	if err != nil {
		return fail(CodeInvalidScope, "unknown scope")
	}

	id, err := domain.NewSecret()
	if err != nil {
		return "", err
	}
	request := domain.AuthorizationRequest{
		ID:            id,
		ClientID:      client.ID,
		ClientName:    client.Name,
		RedirectURI:   params.RedirectURI,
		State:         params.State,
		CodeChallenge: params.CodeChallenge,
		Scopes:        scopes,
		Resource:      params.Resource,
		ExpiresAt:     service.now().Add(domain.AuthorizationRequestTTL),
	}
	if err := service.store.InsertAuthorizationRequest(ctx, request); err != nil {
		return "", err
	}
	return site.Endpoint("/oauth/consent?" + url.Values{"request": {id}}.Encode()), nil
}

func errorRedirect(site domain.Site, redirectURI, state, code, description string) string {
	values := url.Values{"error": {code}, "iss": {site.Issuer}}
	if description != "" {
		values.Set("error_description", description)
	}
	if state != "" {
		values.Set("state", state)
	}
	return withQuery(redirectURI, values)
}

// withQuery adds values to a redirect URI, keeping its existing query.
func withQuery(redirectURI string, values url.Values) string {
	parsed, err := url.Parse(redirectURI)
	if err != nil {
		return redirectURI
	}
	query := parsed.Query()
	for key, list := range values {
		query[key] = list
	}
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

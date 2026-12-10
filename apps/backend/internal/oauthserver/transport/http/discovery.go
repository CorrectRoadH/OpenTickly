package http

import (
	"net/http"

	"opentoggl/backend/apps/backend/internal/oauthserver/domain"

	"github.com/labstack/echo/v5"
)

// authorizationServerMetadata is RFC 8414 metadata.
type authorizationServerMetadata struct {
	Issuer                                     string   `json:"issuer"`
	AuthorizationEndpoint                      string   `json:"authorization_endpoint"`
	TokenEndpoint                              string   `json:"token_endpoint"`
	RevocationEndpoint                         string   `json:"revocation_endpoint"`
	RegistrationEndpoint                       string   `json:"registration_endpoint"`
	ScopesSupported                            []string `json:"scopes_supported"`
	ResponseTypesSupported                     []string `json:"response_types_supported"`
	GrantTypesSupported                        []string `json:"grant_types_supported"`
	CodeChallengeMethodsSupported              []string `json:"code_challenge_methods_supported"`
	TokenEndpointAuthMethodsSupported          []string `json:"token_endpoint_auth_methods_supported"`
	RevocationEndpointAuthMethodsSupported     []string `json:"revocation_endpoint_auth_methods_supported"`
	ClientIDMetadataDocumentSupported          bool     `json:"client_id_metadata_document_supported"`
	AuthorizationResponseIssParameterSupported bool     `json:"authorization_response_iss_parameter_supported"`
}

// protectedResourceMetadata is RFC 9728 metadata for /mcp.
type protectedResourceMetadata struct {
	Resource               string   `json:"resource"`
	AuthorizationServers   []string `json:"authorization_servers"`
	ScopesSupported        []string `json:"scopes_supported"`
	BearerMethodsSupported []string `json:"bearer_methods_supported"`
}

func (handler *Handler) authorizationServerMetadata(ctx *echo.Context) error {
	site, ok, err := handler.site(ctx)
	if !ok {
		return err
	}
	return ctx.JSON(http.StatusOK, authorizationServerMetadata{
		Issuer:                                     site.Issuer,
		AuthorizationEndpoint:                      site.Endpoint("/oauth/authorize"),
		TokenEndpoint:                              site.Endpoint("/oauth/token"),
		RevocationEndpoint:                         site.Endpoint("/oauth/revoke"),
		RegistrationEndpoint:                       site.Endpoint("/oauth/register"),
		ScopesSupported:                            domain.ScopeStrings(domain.SupportedScopes),
		ResponseTypesSupported:                     []string{"code"},
		GrantTypesSupported:                        []string{"authorization_code", "refresh_token"},
		CodeChallengeMethodsSupported:              []string{domain.CodeChallengeMethodS256},
		TokenEndpointAuthMethodsSupported:          []string{"none"},
		RevocationEndpointAuthMethodsSupported:     []string{"none"},
		ClientIDMetadataDocumentSupported:          true,
		AuthorizationResponseIssParameterSupported: true,
	})
}

func (handler *Handler) protectedResourceMetadata(ctx *echo.Context) error {
	site, ok, err := handler.site(ctx)
	if !ok {
		return err
	}
	return ctx.JSON(http.StatusOK, protectedResourceMetadata{
		Resource:               site.Resource(),
		AuthorizationServers:   []string{site.Issuer},
		ScopesSupported:        domain.ScopeStrings(domain.SupportedScopes),
		BearerMethodsSupported: []string{"header"},
	})
}

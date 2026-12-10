package application

import (
	"context"

	"opentoggl/backend/apps/backend/internal/oauthserver/domain"
)

const registeredClientIDPrefix = "otk_client_"

// RegisterClient creates a public client (RFC 7591). No secret is issued.
func (service *Service) RegisterClient(ctx context.Context, metadata domain.ClientMetadata) (domain.Client, error) {
	if _, err := service.Site(ctx); err != nil {
		return domain.Client{}, err
	}
	for _, uri := range metadata.RedirectURIs {
		if domain.ValidateRedirectURI(uri) != nil {
			return domain.Client{}, oauthError(CodeInvalidRedirectURI, "redirect_uris must be https, loopback http, or a private-use scheme, without fragments")
		}
	}
	secret, err := domain.NewSecret()
	if err != nil {
		return domain.Client{}, err
	}
	client, err := domain.NewRegisteredClient(registeredClientIDPrefix+secret, metadata)
	if err != nil {
		return domain.Client{}, oauthError(CodeInvalidClientMetadata, "client metadata is invalid; only public clients using authorization_code with PKCE are supported")
	}
	if err := service.store.InsertRegisteredClient(ctx, client, service.now()); err != nil {
		return domain.Client{}, err
	}
	return client, nil
}

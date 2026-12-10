package application

import (
	"context"
	"net/url"
	"time"

	"opentoggl/backend/apps/backend/internal/oauthserver/domain"
)

// PendingRequest is what the consent page shows.
type PendingRequest struct {
	ClientName   string
	ClientHost   string
	RedirectHost string
	Scopes       []domain.Scope
	ExpiresAt    time.Time
}

// PendingAuthorizationRequest returns a request that can still be decided.
func (service *Service) PendingAuthorizationRequest(ctx context.Context, id string) (PendingRequest, error) {
	if _, err := service.Site(ctx); err != nil {
		return PendingRequest{}, err
	}
	request, err := service.store.AuthorizationRequest(ctx, id)
	if err == domain.ErrNotFound || (err == nil && !request.Pending(service.now())) {
		return PendingRequest{}, ErrRequestNotFound
	}
	if err != nil {
		return PendingRequest{}, err
	}
	return PendingRequest{
		ClientName:   request.ClientName,
		ClientHost:   domain.ClientIDHost(request.ClientID),
		RedirectHost: domain.RedirectHost(request.RedirectURI),
		Scopes:       request.Scopes,
		ExpiresAt:    request.ExpiresAt,
	}, nil
}

// ApproveAuthorizationRequest consumes the request, creates the grant and a
// single-use code, and returns the client redirect carrying code, state, iss.
// The caller has already authenticated userID through a web session.
func (service *Service) ApproveAuthorizationRequest(ctx context.Context, id string, userID int64) (string, error) {
	site, err := service.Site(ctx)
	if err != nil {
		return "", err
	}
	code, err := domain.NewSecret()
	if err != nil {
		return "", err
	}
	var request domain.AuthorizationRequest
	err = service.store.InTx(ctx, func(tx Tx) error {
		now := service.now()
		var err error
		request, err = consumePending(ctx, tx, id, now)
		if err != nil {
			return err
		}
		grantID, err := tx.InsertGrant(ctx, domain.Grant{
			UserID:     userID,
			ClientID:   request.ClientID,
			ClientName: request.ClientName,
			Scopes:     request.Scopes,
			Resource:   request.Resource,
			CreatedAt:  now,
		})
		if err != nil {
			return err
		}
		return tx.InsertAuthorizationCode(ctx, domain.AuthorizationCode{
			Hash:          domain.HashSecret(code),
			GrantID:       grantID,
			ClientID:      request.ClientID,
			UserID:        userID,
			RedirectURI:   request.RedirectURI,
			CodeChallenge: request.CodeChallenge,
			Scopes:        request.Scopes,
			Resource:      request.Resource,
			ExpiresAt:     now.Add(domain.AuthorizationCodeTTL),
		})
	})
	if err != nil {
		return "", err
	}
	return withQuery(request.RedirectURI, url.Values{
		"code": {code}, "state": {request.State}, "iss": {site.Issuer},
	}), nil
}

// DenyAuthorizationRequest consumes the request and returns the access_denied
// redirect.
func (service *Service) DenyAuthorizationRequest(ctx context.Context, id string) (string, error) {
	site, err := service.Site(ctx)
	if err != nil {
		return "", err
	}
	var request domain.AuthorizationRequest
	err = service.store.InTx(ctx, func(tx Tx) error {
		var err error
		request, err = consumePending(ctx, tx, id, service.now())
		return err
	})
	if err != nil {
		return "", err
	}
	return errorRedirect(site, request.RedirectURI, request.State, CodeAccessDenied, ""), nil
}

func consumePending(ctx context.Context, tx Tx, id string, now time.Time) (domain.AuthorizationRequest, error) {
	request, err := tx.AuthorizationRequestForUpdate(ctx, id)
	if err == domain.ErrNotFound || (err == nil && !request.Pending(now)) {
		return domain.AuthorizationRequest{}, ErrRequestNotFound
	}
	if err != nil {
		return domain.AuthorizationRequest{}, err
	}
	return request, tx.ConsumeAuthorizationRequest(ctx, id, now)
}

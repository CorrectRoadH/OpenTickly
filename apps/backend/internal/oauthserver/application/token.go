package application

import (
	"context"
	"errors"
	"time"

	"opentoggl/backend/apps/backend/internal/oauthserver/domain"
)

// CodeExchange is a grant_type=authorization_code request.
type CodeExchange struct {
	Code         string
	RedirectURI  string
	ClientID     string
	CodeVerifier string
	Resource     string
}

// RefreshRequest is a grant_type=refresh_token request.
type RefreshRequest struct {
	RefreshToken string
	ClientID     string
	Scope        string
}

// TokenResponse is the issued token pair.
type TokenResponse struct {
	AccessToken  string
	ExpiresIn    int64
	RefreshToken string
	Scopes       []domain.Scope
}

// errFamilyRevoked carries a protocol error out of a transaction that must
// still commit (it has revoked a token family).
type errFamilyRevoked struct{ err *Error }

func (err errFamilyRevoked) Error() string { return err.err.Error() }

var errInvalidGrant = oauthError(CodeInvalidGrant, "the grant is invalid, expired, or revoked")

// ExchangeCode redeems an authorization code. A second use of a code revokes
// every token issued from it.
func (service *Service) ExchangeCode(ctx context.Context, request CodeExchange) (TokenResponse, error) {
	if request.Code == "" || request.RedirectURI == "" || request.ClientID == "" || request.CodeVerifier == "" || request.Resource == "" {
		return TokenResponse{}, oauthError(CodeInvalidRequest, "code, redirect_uri, client_id, code_verifier and resource are required")
	}
	site, err := service.Site(ctx)
	if err != nil {
		return TokenResponse{}, err
	}
	var response TokenResponse
	err = service.inTxCommittingRevocations(ctx, func(tx Tx) error {
		now := service.now()
		code, err := tx.AuthorizationCodeForUpdate(ctx, domain.HashSecret(request.Code))
		if err == domain.ErrNotFound {
			return errInvalidGrant
		}
		if err != nil {
			return err
		}
		if code.ConsumedAt != nil {
			if err := tx.RevokeGrant(ctx, code.GrantID, now); err != nil {
				return err
			}
			return errFamilyRevoked{errInvalidGrant}
		}
		switch {
		case !now.Before(code.ExpiresAt), code.ClientID != request.ClientID, code.RedirectURI != request.RedirectURI:
			return errInvalidGrant
		case request.Resource != code.Resource || code.Resource != site.Resource():
			return oauthError(CodeInvalidTarget, "resource does not match the authorization request")
		case !domain.VerifyS256(code.CodeChallenge, request.CodeVerifier):
			return errInvalidGrant
		}
		if err := tx.ConsumeAuthorizationCode(ctx, code.Hash, now); err != nil {
			return err
		}
		grant, err := tx.GrantForUpdate(ctx, code.GrantID)
		if err != nil {
			return err
		}
		if err := service.requireUsableGrant(ctx, grant); err != nil {
			return err
		}
		response, err = service.issueTokens(ctx, tx, grant, code.Scopes, now)
		return err
	})
	return response, err
}

// Refresh rotates a refresh token. Reusing a rotated token revokes the family.
func (service *Service) Refresh(ctx context.Context, request RefreshRequest) (TokenResponse, error) {
	if request.RefreshToken == "" || request.ClientID == "" {
		return TokenResponse{}, oauthError(CodeInvalidRequest, "refresh_token and client_id are required")
	}
	site, err := service.Site(ctx)
	if err != nil {
		return TokenResponse{}, err
	}
	var response TokenResponse
	err = service.inTxCommittingRevocations(ctx, func(tx Tx) error {
		now := service.now()
		token, err := tx.TokenForUpdate(ctx, domain.HashSecret(request.RefreshToken))
		if err == domain.ErrNotFound || (err == nil && token.Kind != domain.TokenKindRefresh) {
			return errInvalidGrant
		}
		if err != nil {
			return err
		}
		grant, err := tx.GrantForUpdate(ctx, token.GrantID)
		if err != nil {
			return err
		}
		if grant.ClientID != request.ClientID {
			return errInvalidGrant
		}
		if token.RotatedAt != nil {
			if err := tx.RevokeGrant(ctx, grant.ID, now); err != nil {
				return err
			}
			return errFamilyRevoked{errInvalidGrant}
		}
		if !token.Usable(now) || grant.Resource != site.Resource() {
			return errInvalidGrant
		}
		if err := service.requireUsableGrant(ctx, grant); err != nil {
			return err
		}
		scopes, err := domain.NarrowScopes(grant.Scopes, request.Scope)
		if err != nil {
			return oauthError(CodeInvalidScope, "scope may only narrow the granted scopes")
		}
		if err := tx.RotateToken(ctx, token.Hash, now); err != nil {
			return err
		}
		response, err = service.issueTokens(ctx, tx, grant, scopes, now)
		return err
	})
	return response, err
}

// Revoke revokes the family of an access or refresh token (RFC 7009). Unknown
// tokens, and tokens of another client, are ignored.
func (service *Service) Revoke(ctx context.Context, token, clientID string) error {
	if token == "" {
		return oauthError(CodeInvalidRequest, "token is required")
	}
	if _, err := service.Site(ctx); err != nil {
		return err
	}
	return service.store.InTx(ctx, func(tx Tx) error {
		stored, err := tx.TokenForUpdate(ctx, domain.HashSecret(token))
		if err == domain.ErrNotFound {
			return nil
		}
		if err != nil {
			return err
		}
		grant, err := tx.GrantForUpdate(ctx, stored.GrantID)
		if err != nil {
			return err
		}
		if clientID != "" && clientID != grant.ClientID {
			return nil
		}
		return tx.RevokeGrant(ctx, grant.ID, service.now())
	})
}

func (service *Service) requireUsableGrant(ctx context.Context, grant domain.Grant) error {
	if grant.RevokedAt != nil {
		return errInvalidGrant
	}
	active, err := service.users.IsActiveUser(ctx, grant.UserID)
	if err != nil {
		return err
	}
	if !active {
		return errInvalidGrant
	}
	return nil
}

func (service *Service) issueTokens(ctx context.Context, tx Tx, grant domain.Grant, scopes []domain.Scope, now time.Time) (TokenResponse, error) {
	refreshExpiry := domain.RefreshTokenExpiry(now, grant.CreatedAt)
	if !now.Before(refreshExpiry) {
		return TokenResponse{}, errInvalidGrant
	}
	access, err := domain.NewToken(domain.TokenKindAccess)
	if err != nil {
		return TokenResponse{}, err
	}
	refresh, err := domain.NewToken(domain.TokenKindRefresh)
	if err != nil {
		return TokenResponse{}, err
	}
	for _, token := range []domain.Token{
		{Hash: domain.HashSecret(access), Kind: domain.TokenKindAccess, GrantID: grant.ID, Scopes: scopes, ExpiresAt: now.Add(domain.AccessTokenLifetime), CreatedAt: now},
		{Hash: domain.HashSecret(refresh), Kind: domain.TokenKindRefresh, GrantID: grant.ID, Scopes: grant.Scopes, ExpiresAt: refreshExpiry, CreatedAt: now},
	} {
		if err := tx.InsertToken(ctx, token); err != nil {
			return TokenResponse{}, err
		}
	}
	if err := tx.TouchGrant(ctx, grant.ID, now); err != nil {
		return TokenResponse{}, err
	}
	return TokenResponse{
		AccessToken:  access,
		ExpiresIn:    int64(domain.AccessTokenLifetime / time.Second),
		RefreshToken: refresh,
		Scopes:       scopes,
	}, nil
}

// inTxCommittingRevocations runs fn in a transaction. A family revocation
// commits before its protocol error is returned; any other error rolls back.
func (service *Service) inTxCommittingRevocations(ctx context.Context, fn func(Tx) error) error {
	var revoked errFamilyRevoked
	err := service.store.InTx(ctx, func(tx Tx) error {
		err := fn(tx)
		if errors.As(err, &revoked) {
			return nil
		}
		return err
	})
	if err != nil {
		return err
	}
	if revoked.err != nil {
		return revoked.err
	}
	return nil
}

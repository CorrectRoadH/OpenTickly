package application

import "errors"

// OAuth error codes (RFC 6749 §4.1.2.1 and §5.2, RFC 7591 §3.2.2, RFC 8707).
const (
	CodeInvalidRequest          = "invalid_request"
	CodeInvalidClient           = "invalid_client"
	CodeInvalidGrant            = "invalid_grant"
	CodeUnsupportedGrantType    = "unsupported_grant_type"
	CodeUnsupportedResponseType = "unsupported_response_type"
	CodeInvalidScope            = "invalid_scope"
	CodeInvalidTarget           = "invalid_target"
	CodeAccessDenied            = "access_denied"
	CodeInvalidRedirectURI      = "invalid_redirect_uri"
	CodeInvalidClientMetadata   = "invalid_client_metadata"
)

var (
	// ErrUnavailable means the site URL is missing or not usable as an issuer.
	ErrUnavailable = errors.New("oauth authorization is unavailable: site URL is missing, invalid, or could not be read")
	// ErrRequestNotFound means an authorization request is unknown, expired, or consumed.
	ErrRequestNotFound = errors.New("authorization request not found")
	// ErrGrantNotFound means the grant does not exist for the user or is already revoked.
	ErrGrantNotFound = errors.New("oauth grant not found")
)

// Error is a protocol error returned by the token, revoke, and register endpoints.
type Error struct {
	Code        string
	Description string
}

func (err *Error) Error() string { return err.Code + ": " + err.Description }

func oauthError(code, description string) *Error {
	return &Error{Code: code, Description: description}
}

// PageError is an authorization error that must be shown to the user instead
// of redirecting, because the client or redirect_uri cannot be trusted.
type PageError struct {
	Message string
}

func (err *PageError) Error() string { return err.Message }

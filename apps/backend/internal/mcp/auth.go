package mcpserver

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
)

// callerKey is the TokenInfo.Extra entry carrying the verified caller; tool
// handlers read it from the request instead of capturing it in a closure.
const callerKey = "opentickly.caller"

// credentialTypeKey is the TokenInfo.Extra entry naming the credential type.
const credentialTypeKey = "credential"

const (
	credentialAPIToken = "api_token"
	credentialOAuth    = "oauth"
)

// Scopes understood by the MCP tools (docs/mcp/oauth.md).
const (
	scopeTimeRead  = "time:read"
	scopeTimeWrite = "time:write"
)

// allScopes is what an API-token bearer holds and what a 401 challenge asks for.
var allScopes = []string{scopeTimeRead, scopeTimeWrite}

const oauthAccessTokenPrefix = "otk_at_"

// OAuthTokenVerifier checks an OAuth access token issued for /mcp. valid is
// false for an unknown, expired or revoked token, a foreign resource, or an
// inactive user; a non-nil error means the backend could not decide.
type OAuthTokenVerifier func(ctx context.Context, token string) (userID int64, scopes []string, expiresAt time.Time, valid bool, err error)

// OAuth enables OAuth access tokens at /mcp. ResourceMetadataURL returns the
// RFC 9728 metadata URL, or false while OAuth is unavailable (no site URL).
type OAuth struct {
	Verify              OAuthTokenVerifier
	ResourceMetadataURL func(ctx context.Context) (string, bool)
}

// caller is the verified identity a tool call acts for. API-token callers
// forward their token; OAuth callers dispatch with the in-process principal.
type caller struct {
	credential string
	token      string
	userID     int64
	origin     clientOrigin
}

var errAuthUnavailable = errors.New("Authentication unavailable")

// authState carries per-request facts between the verifier and the response
// writer: whether the backend failed, and the resource metadata URL.
type authState struct {
	unavailable      bool
	resourceMetadata string
}

type authStateKey struct{}

func tokenVerifier(authenticate TokenAuthenticator, oauth *OAuth) auth.TokenVerifier {
	return func(ctx context.Context, token string, request *http.Request) (*auth.TokenInfo, error) {
		if strings.HasPrefix(token, oauthAccessTokenPrefix) {
			return verifyOAuth(ctx, oauth, token, request)
		}
		userID, valid, err := authenticate(ctx, token)
		if err != nil {
			return nil, markUnavailable(request)
		}
		if !valid {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{
			UserID: strconv.FormatInt(userID, 10),
			Scopes: slices.Clone(allScopes),
			Extra: map[string]any{
				credentialTypeKey: credentialAPIToken,
				callerKey:         caller{credential: credentialAPIToken, token: token, userID: userID, origin: originOf(request)},
			},
		}, nil
	}
}

func verifyOAuth(ctx context.Context, oauth *OAuth, token string, request *http.Request) (*auth.TokenInfo, error) {
	if oauth == nil {
		return nil, auth.ErrInvalidToken
	}
	userID, scopes, expiresAt, valid, err := oauth.Verify(ctx, token)
	if err != nil {
		return nil, markUnavailable(request)
	}
	if !valid {
		return nil, auth.ErrInvalidToken
	}
	return &auth.TokenInfo{
		UserID:     strconv.FormatInt(userID, 10),
		Scopes:     scopes,
		Expiration: expiresAt,
		Extra: map[string]any{
			credentialTypeKey: credentialOAuth,
			callerKey:         caller{credential: credentialOAuth, userID: userID, origin: originOf(request)},
		},
	}, nil
}

func markUnavailable(request *http.Request) error {
	if state, ok := request.Context().Value(authStateKey{}).(*authState); ok {
		state.unavailable = true
	}
	return errAuthUnavailable
}

// basicToBearer converts Toggl-style Basic `<token>:api_token` to a Bearer
// header. Any other Basic credential, including an OAuth access token, is left
// as is and rejected downstream: OAuth tokens are accepted in the header only.
func basicToBearer(request *http.Request) *http.Request {
	token, password, ok := request.BasicAuth()
	if !ok || password != "api_token" || token == "" || strings.ContainsAny(token, " \t\r\n") ||
		strings.HasPrefix(token, oauthAccessTokenPrefix) {
		return request
	}
	converted := request.Clone(request.Context())
	converted.Header.Set("Authorization", "Bearer "+token)
	return converted
}

// withAuthStatus maps a backend verification failure to 503 and sets the
// WWW-Authenticate challenge of 401 responses.
func withAuthStatus(w http.ResponseWriter, request *http.Request, oauth *OAuth) (*http.Request, http.ResponseWriter) {
	state := &authState{}
	if oauth != nil {
		if metadata, available := oauth.ResourceMetadataURL(request.Context()); available {
			state.resourceMetadata = metadata
		}
	}
	request = request.WithContext(context.WithValue(request.Context(), authStateKey{}, state))
	return request, &authStatusWriter{ResponseWriter: w, state: state}
}

type authStatusWriter struct {
	http.ResponseWriter
	state *authState
}

func (w *authStatusWriter) WriteHeader(code int) {
	switch {
	case code == http.StatusUnauthorized:
		w.Header().Set("WWW-Authenticate", w.state.challenge(w.Header().Get("WWW-Authenticate")))
	case code == http.StatusInternalServerError && w.state.unavailable:
		code = http.StatusServiceUnavailable
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *authStatusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// challenge builds the 401 challenge. With OAuth available it points the
// client at the protected resource metadata and asks for every scope.
func (state *authState) challenge(current string) string {
	if state.resourceMetadata == "" {
		if current == "" {
			return `Bearer realm="OpenTickly MCP"`
		}
		return current
	}
	params := []string{}
	if strings.Contains(current, `error="invalid_token"`) {
		params = append(params, `error="invalid_token"`)
	}
	params = append(params,
		`resource_metadata="`+state.resourceMetadata+`"`,
		`scope="`+strings.Join(allScopes, " ")+`"`)
	return "Bearer " + strings.Join(params, ", ")
}

// insufficientScope writes the RFC 6750 §3.1 403 challenge for a tool call
// whose token lacks the scope the tool requires.
func insufficientScope(w http.ResponseWriter, state *authState, scope string) {
	params := []string{`error="insufficient_scope"`, `scope="` + scope + `"`}
	if state != nil && state.resourceMetadata != "" {
		params = append(params, `resource_metadata="`+state.resourceMetadata+`"`)
	}
	w.Header().Set("WWW-Authenticate", "Bearer "+strings.Join(params, ", "))
	http.Error(w, "insufficient scope: this tool requires "+scope, http.StatusForbidden)
}

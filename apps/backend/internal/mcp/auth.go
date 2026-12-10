package mcpserver

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/auth"
)

// callerKey is the TokenInfo.Extra entry carrying the verified caller; tool
// handlers read it from the request instead of capturing it in a closure.
const callerKey = "opentickly.caller"

// credentialAPIToken is the only credential type today. A future OAuth access
// token adds a second type; tokenVerifier then dispatches on it.
const credentialAPIToken = "api_token"

// credentialTypeKey is the TokenInfo.Extra entry naming the credential type.
const credentialTypeKey = "credential_type"

type caller struct {
	token  string
	origin clientOrigin
}

var errAuthUnavailable = errors.New("Authentication unavailable")

// authState lets the verifier tell the response writer that the backend, not the
// token, was the reason verification failed.
type authState struct{ unavailable bool }

type authStateKey struct{}

func tokenVerifier(authenticate TokenAuthenticator) auth.TokenVerifier {
	return func(ctx context.Context, token string, request *http.Request) (*auth.TokenInfo, error) {
		// Only API tokens exist so far; OAuth access tokens will be told apart here.
		userID, valid, err := authenticate(ctx, token)
		if err != nil {
			if state, ok := request.Context().Value(authStateKey{}).(*authState); ok {
				state.unavailable = true
			}
			return nil, errAuthUnavailable
		}
		if !valid {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{
			UserID: strconv.FormatInt(userID, 10),
			Extra: map[string]any{
				credentialTypeKey: credentialAPIToken,
				callerKey:         caller{token: token, origin: originOf(request)},
			},
		}, nil
	}
}

// basicToBearer converts Toggl-style Basic `<token>:api_token` to a Bearer
// header. Any other Basic credential is left as is and rejected downstream.
func basicToBearer(request *http.Request) *http.Request {
	token, password, ok := request.BasicAuth()
	if !ok || password != "api_token" || token == "" || strings.ContainsAny(token, " \t\r\n") {
		return request
	}
	converted := request.Clone(request.Context())
	converted.Header.Set("Authorization", "Bearer "+token)
	return converted
}

// withAuthStatus maps a backend verification failure to 503 and adds the
// WWW-Authenticate challenge to 401 responses.
func withAuthStatus(w http.ResponseWriter, request *http.Request) (*http.Request, http.ResponseWriter) {
	state := &authState{}
	request = request.WithContext(context.WithValue(request.Context(), authStateKey{}, state))
	return request, &authStatusWriter{ResponseWriter: w, state: state}
}

type authStatusWriter struct {
	http.ResponseWriter
	state *authState
}

func (w *authStatusWriter) WriteHeader(code int) {
	switch {
	case code == http.StatusUnauthorized && w.Header().Get("WWW-Authenticate") == "":
		w.Header().Set("WWW-Authenticate", `Bearer realm="OpenTickly MCP"`)
	case code == http.StatusInternalServerError && w.state.unavailable:
		code = http.StatusServiceUnavailable
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *authStatusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

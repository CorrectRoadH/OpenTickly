// Package mcpserver exposes selected OpenTickly API operations over MCP.
package mcpserver

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"opentoggl/backend/apps/backend/internal/buildinfo"
)

// TokenAuthenticator resolves an API token to its active user. valid is false for
// an unknown or deactivated user; a non-nil error means the backend could not
// decide, not that the token is invalid.
type TokenAuthenticator func(ctx context.Context, token string) (userID int64, valid bool, err error)

// NewHandler serves the MCP endpoint. Requests are authenticated per call with
// the caller's API token (Bearer, or Toggl-style Basic `<token>:api_token`) or,
// when oauth is non-nil, an OAuth access token. Tool calls are dispatched in
// process to api: API-token callers forward their token, OAuth callers carry
// the trusted in-process principal.
func NewHandler(api http.Handler, authenticate TokenAuthenticator, oauth *OAuth) http.Handler {
	server, scopes := newServer(api)
	transport := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless:                    true,
		JSONResponse:                 true,
		MaxRequestBodyBytes:          1 << 20,
		PropagateRequestCancellation: true,
	})
	// API tokens do not expire. The 401 challenge (resource metadata and scope)
	// depends on the current site URL, so authStatusWriter writes it per request;
	// scopes are per tool, so they are checked by the scope guard, not here.
	bearer := auth.RequireBearerToken(tokenVerifier(authenticate, oauth), &auth.RequireBearerTokenOptions{AllowMissingExpiration: true})
	protected := bearer(http.NewCrossOriginProtection().Handler(scopes.guard(transport)))
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		request, w = withAuthStatus(w, basicToBearer(request), oauth)
		protected.ServeHTTP(w, request)
	})
}

// tools registers tools on server and records the scope each one declares.
type tools struct {
	server *mcp.Server
	api    http.Handler
	scopes toolScopes
}

func newServer(api http.Handler) (*mcp.Server, toolScopes) {
	registry := &tools{
		server: mcp.NewServer(&mcp.Implementation{Name: "opentickly", Version: buildinfo.Version}, nil),
		api:    api,
		scopes: toolScopes{},
	}
	addReadTools(registry)
	addTimeEntryTools(registry)
	return registry.server, registry.scopes
}

// addAPITool registers a tool that requires scope. Its handler receives an API
// client bound to the caller and origin, and returns typed structured output.
func addAPITool[In, Out any](registry *tools, scope string, tool *mcp.Tool, handler func(context.Context, apiClient, In) (Out, error)) {
	registry.scopes[tool.Name] = scope
	api := registry.api
	if tool.Annotations == nil {
		tool.Annotations = &mcp.ToolAnnotations{}
	}
	openWorld := false
	tool.Annotations.OpenWorldHint = &openWorld
	mcp.AddTool(registry.server, tool, func(ctx context.Context, request *mcp.CallToolRequest, input In) (*mcp.CallToolResult, Out, error) {
		var zero Out
		if request.Extra == nil || request.Extra.TokenInfo == nil || !slices.Contains(request.Extra.TokenInfo.Scopes, scope) {
			return nil, zero, errors.New("insufficient_scope: this tool requires " + scope)
		}
		client, err := clientFor(api, request)
		if err != nil {
			return nil, zero, err
		}
		output, err := handler(ctx, client, input)
		return nil, output, err
	})
}

func clientFor(api http.Handler, request *mcp.CallToolRequest) (apiClient, error) {
	if request.Extra == nil || request.Extra.TokenInfo == nil {
		return apiClient{}, errors.New("missing caller credentials")
	}
	identity, ok := request.Extra.TokenInfo.Extra[callerKey].(caller)
	if !ok {
		return apiClient{}, errors.New("missing caller credentials")
	}
	return apiClient{handler: api, caller: identity}, nil
}

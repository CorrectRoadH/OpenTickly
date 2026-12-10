// Package mcpserver exposes selected OpenTickly API operations over MCP.
package mcpserver

import (
	"context"
	"errors"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"opentoggl/backend/apps/backend/internal/buildinfo"
)

// TokenAuthenticator resolves an API token to its active user. valid is false for
// an unknown or deactivated user; a non-nil error means the backend could not
// decide, not that the token is invalid.
type TokenAuthenticator func(ctx context.Context, token string) (userID int64, valid bool, err error)

// NewHandler serves the MCP endpoint. Requests are authenticated per call with
// the caller's API token (Bearer, or Toggl-style Basic `<token>:api_token`);
// tool calls are dispatched in process to api with that same token.
func NewHandler(api http.Handler, authenticate TokenAuthenticator) http.Handler {
	server := newServer(api)
	transport := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless:                    true,
		JSONResponse:                 true,
		MaxRequestBodyBytes:          1 << 20,
		PropagateRequestCancellation: true,
	})
	// OAuth discovery (ResourceMetadataURL) is deliberately not advertised: there is
	// no authorization server yet. API tokens do not expire.
	bearer := auth.RequireBearerToken(tokenVerifier(authenticate), &auth.RequireBearerTokenOptions{AllowMissingExpiration: true})
	protected := bearer(http.NewCrossOriginProtection().Handler(transport))
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		request, w = withAuthStatus(w, basicToBearer(request))
		protected.ServeHTTP(w, request)
	})
}

func newServer(api http.Handler) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "opentickly", Version: buildinfo.Version}, nil)
	addReadTools(server, api)
	addTimeEntryTools(server, api)
	return server
}

// addAPITool registers a tool whose handler receives an API client bound to the
// caller's token and origin, and returns typed structured output.
func addAPITool[In, Out any](server *mcp.Server, api http.Handler, tool *mcp.Tool, handler func(context.Context, apiClient, In) (Out, error)) {
	if tool.Annotations == nil {
		tool.Annotations = &mcp.ToolAnnotations{}
	}
	openWorld := false
	tool.Annotations.OpenWorldHint = &openWorld
	mcp.AddTool(server, tool, func(ctx context.Context, request *mcp.CallToolRequest, input In) (*mcp.CallToolResult, Out, error) {
		var zero Out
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
	return apiClient{handler: api, token: identity.token, origin: identity.origin}, nil
}

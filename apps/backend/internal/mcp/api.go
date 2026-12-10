package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"

	"opentoggl/backend/apps/backend/internal/http/inprocess"
)

const maxToolResponseBytes = 1 << 20

type apiClient struct {
	handler http.Handler
	caller  caller
}

// clientOrigin carries the network identity of the original MCP caller so
// in-process API requests are attributed to the real client, not the server.
// The API's Echo instance has no IPExtractor, so RealIP() resolves to RemoteAddr;
// the proxy headers are forwarded as well for audit logging.
type clientOrigin struct {
	remoteAddr   string
	forwardedFor string
	realIP       string
}

func originOf(request *http.Request) clientOrigin {
	return clientOrigin{
		remoteAddr:   request.RemoteAddr,
		forwardedFor: request.Header.Get("X-Forwarded-For"),
		realIP:       request.Header.Get("X-Real-IP"),
	}
}

func (origin clientOrigin) apply(request *http.Request) {
	if origin.remoteAddr != "" {
		request.RemoteAddr = origin.remoteAddr
	}
	if origin.forwardedFor != "" {
		request.Header.Set("X-Forwarded-For", origin.forwardedFor)
	}
	if origin.realIP != "" {
		request.Header.Set("X-Real-IP", origin.realIP)
	}
}

func workspacePath(workspaceID int64, resource string) string {
	return "/api/v9/workspaces/" + strconv.FormatInt(workspaceID, 10) + "/" + resource
}

func timeEntryPath(workspaceID, entryID int64) string {
	return workspacePath(workspaceID, "time_entries") + "/" + strconv.FormatInt(entryID, 10)
}

// call dispatches an API request in process and decodes the JSON response into T.
// An empty or null response yields the zero value.
func call[T any](ctx context.Context, client apiClient, method, path string, body any) (T, error) {
	var result T
	data, err := client.do(ctx, method, path, body)
	if err != nil {
		return result, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return result, nil
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return result, fmt.Errorf("unreadable OpenTickly API response: %w", err)
	}
	return result, nil
}

func (client apiClient) do(ctx context.Context, method, path string, body any) ([]byte, error) {
	var payload io.Reader = http.NoBody
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, "http://localhost"+path, payload)
	if err != nil {
		return nil, err
	}
	// API-token callers forward their token. OAuth callers have none; they
	// carry the trusted in-process principal, which no network request can set.
	if client.caller.credential == credentialOAuth {
		request = request.WithContext(inprocess.WithUser(ctx, client.caller.userID))
	} else {
		request.SetBasicAuth(client.caller.token, "api_token")
	}
	client.caller.origin.apply(request)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	// Dispatch in process through the public API so its authorization and audit
	// middleware apply to MCP calls exactly as they do to ordinary API requests.
	client.handler.ServeHTTP(response, request)
	data := response.Body.Bytes()
	if len(data) > maxToolResponseBytes {
		return nil, fmt.Errorf("API response exceeds MCP output limit")
	}
	if response.Code < http.StatusOK || response.Code >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("OpenTickly API returned HTTP %d: %s", response.Code, strings.TrimSpace(string(data)))
	}
	return data, nil
}

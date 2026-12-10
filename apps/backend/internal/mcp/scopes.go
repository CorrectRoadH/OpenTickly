package mcpserver

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/auth"
)

const maxRequestBodyBytes = 1 << 20

// toolScopes maps each tool name to the scope it declares.
type toolScopes map[string]string

// rpcMessage is the part of a JSON-RPC request the scope guard reads.
type rpcMessage struct {
	Method string `json:"method"`
	Params struct {
		Name string `json:"name"`
	} `json:"params"`
}

// guard rejects a tools/call whose token lacks the tool's scope with HTTP 403
// insufficient_scope before the MCP transport runs the tool.
func (scopes toolScopes) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		info := auth.TokenInfoFromContext(request.Context())
		if info == nil || hasAllScopes(info) {
			next.ServeHTTP(w, request)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, request.Body, maxRequestBodyBytes))
		if err != nil {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		request.Body = io.NopCloser(bytes.NewReader(body))
		state, _ := request.Context().Value(authStateKey{}).(*authState)
		for _, message := range rpcMessages(body) {
			if message.Method != "tools/call" {
				continue
			}
			if scope, known := scopes[message.Params.Name]; known && !slices.Contains(info.Scopes, scope) {
				insufficientScope(w, state, scope)
				return
			}
		}
		next.ServeHTTP(w, request)
	})
}

func hasAllScopes(info *auth.TokenInfo) bool {
	for _, scope := range allScopes {
		if !slices.Contains(info.Scopes, scope) {
			return false
		}
	}
	return true
}

// rpcMessages decodes a single JSON-RPC message or a batch; anything else is
// left to the transport to reject.
func rpcMessages(body []byte) []rpcMessage {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var batch []rpcMessage
		_ = json.Unmarshal(trimmed, &batch)
		return batch
	}
	var message rpcMessage
	if json.Unmarshal(trimmed, &message) != nil {
		return nil
	}
	return []rpcMessage{message}
}

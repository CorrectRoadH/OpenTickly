// Package inprocess carries a trusted caller identity on requests the backend
// builds and dispatches to itself (the MCP endpoint calling Track v9 routes
// for an OAuth caller). The value lives in a Go context.Context under an
// unexported key, so no network request can set it.
package inprocess

import "context"

type userKey struct{}

// WithUser returns a context whose in-process caller is userID. Only code that
// constructs its own requests (the MCP package) may call it.
func WithUser(ctx context.Context, userID int64) context.Context {
	return context.WithValue(ctx, userKey{}, userID)
}

// UserID returns the in-process caller, if any.
func UserID(ctx context.Context) (int64, bool) {
	userID, ok := ctx.Value(userKey{}).(int64)
	return userID, ok && userID > 0
}

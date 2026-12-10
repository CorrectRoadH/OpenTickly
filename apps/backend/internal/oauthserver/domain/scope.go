package domain

import (
	"errors"
	"slices"
	"strings"
)

// Scope is an OAuth scope understood by the MCP endpoint.
type Scope string

const (
	ScopeTimeRead  Scope = "time:read"
	ScopeTimeWrite Scope = "time:write"
)

// SupportedScopes lists every scope in canonical order.
var SupportedScopes = []Scope{ScopeTimeRead, ScopeTimeWrite}

// ScopeOfflineAccess is accepted and advertised by the authorization server
// but never granted: refresh tokens are always issued, so it is dropped from
// every parsed scope set.
const ScopeOfflineAccess = "offline_access"

// AuthorizationServerScopes lists the scopes the authorization server
// advertises: the granted scopes plus offline_access.
func AuthorizationServerScopes() []string {
	return append(ScopeStrings(SupportedScopes), ScopeOfflineAccess)
}

var ErrInvalidScope = errors.New("invalid scope")

// ParseScopes parses a space-delimited scope parameter. An empty parameter
// means time:read; an unknown scope fails. The result is deduplicated and in
// canonical order.
func ParseScopes(raw string) ([]Scope, error) {
	fields := requestedFields(raw)
	if len(fields) == 0 {
		return []Scope{ScopeTimeRead}, nil
	}
	requested := make([]Scope, 0, len(fields))
	for _, field := range fields {
		scope := Scope(field)
		if !slices.Contains(SupportedScopes, scope) {
			return nil, ErrInvalidScope
		}
		requested = append(requested, scope)
	}
	return canonicalScopes(requested), nil
}

// requestedFields splits a scope parameter and drops offline_access.
func requestedFields(raw string) []string {
	fields := strings.Fields(raw)
	return slices.DeleteFunc(fields, func(field string) bool { return field == ScopeOfflineAccess })
}

// NarrowScopes returns the scopes requested on refresh. An empty request keeps
// the granted scopes; a request may only remove scopes, never add them.
func NarrowScopes(granted []Scope, raw string) ([]Scope, error) {
	if len(requestedFields(raw)) == 0 {
		return canonicalScopes(granted), nil
	}
	requested, err := ParseScopes(raw)
	if err != nil {
		return nil, err
	}
	for _, scope := range requested {
		if !slices.Contains(granted, scope) {
			return nil, ErrInvalidScope
		}
	}
	return requested, nil
}

// ScopeStrings converts scopes to strings in their current order.
func ScopeStrings(scopes []Scope) []string {
	values := make([]string, len(scopes))
	for i, scope := range scopes {
		values[i] = string(scope)
	}
	return values
}

// ScopesFromStrings converts stored scope strings back to scopes.
func ScopesFromStrings(values []string) []Scope {
	scopes := make([]Scope, len(values))
	for i, value := range values {
		scopes[i] = Scope(value)
	}
	return canonicalScopes(scopes)
}

// JoinScopes renders the space-delimited scope parameter.
func JoinScopes(scopes []Scope) string {
	return strings.Join(ScopeStrings(scopes), " ")
}

func canonicalScopes(scopes []Scope) []Scope {
	result := make([]Scope, 0, len(SupportedScopes))
	for _, supported := range SupportedScopes {
		if slices.Contains(scopes, supported) {
			result = append(result, supported)
		}
	}
	return result
}

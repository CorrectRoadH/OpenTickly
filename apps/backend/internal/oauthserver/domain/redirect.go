package domain

import (
	"errors"
	"net/url"
	"slices"
	"strings"
)

var ErrInvalidRedirectURI = errors.New("invalid redirect_uri")

const maxRedirectURILength = 2048

var loopbackHosts = []string{"127.0.0.1", "::1", "localhost"}

// Schemes that can never be a redirect target, even when listed in metadata.
var forbiddenRedirectSchemes = []string{"javascript", "data", "file", "vbscript", "about", "blob", "ftp", "ws", "wss"}

// ValidateRedirectURI enforces the registration rules: https, loopback http,
// or a private-use scheme; never a fragment or userinfo.
func ValidateRedirectURI(raw string) error {
	if raw == "" || len(raw) > maxRedirectURILength || strings.Contains(raw, "#") {
		return ErrInvalidRedirectURI
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.User != nil {
		return ErrInvalidRedirectURI
	}
	scheme := strings.ToLower(parsed.Scheme)
	switch {
	case scheme == "https":
		if parsed.Hostname() == "" {
			return ErrInvalidRedirectURI
		}
	case scheme == "http":
		if !isLoopbackRedirect(parsed) {
			return ErrInvalidRedirectURI
		}
	case slices.Contains(forbiddenRedirectSchemes, scheme):
		return ErrInvalidRedirectURI
	}
	return nil
}

// MatchRedirectURI matches a requested redirect_uri exactly against the
// client's registered list. For loopback http URIs only the port may differ
// (RFC 8252 §7.3).
func MatchRedirectURI(registered []string, requested string) bool {
	if ValidateRedirectURI(requested) != nil {
		return false
	}
	if slices.Contains(registered, requested) {
		return true
	}
	requestedURL, err := url.Parse(requested)
	if err != nil || requestedURL.Scheme != "http" || !isLoopbackRedirect(requestedURL) {
		return false
	}
	for _, candidate := range registered {
		registeredURL, err := url.Parse(candidate)
		if err != nil || registeredURL.Scheme != "http" || !isLoopbackRedirect(registeredURL) {
			continue
		}
		if registeredURL.Hostname() == requestedURL.Hostname() &&
			registeredURL.EscapedPath() == requestedURL.EscapedPath() &&
			registeredURL.RawQuery == requestedURL.RawQuery {
			return true
		}
	}
	return false
}

// RedirectHost is the host shown on the consent screen; for a private-use
// scheme without a host it is the scheme.
func RedirectHost(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if host := parsed.Hostname(); host != "" {
		return host
	}
	return parsed.Scheme
}

func isLoopbackRedirect(parsed *url.URL) bool {
	if !slices.Contains(loopbackHosts, parsed.Hostname()) {
		return false
	}
	port := parsed.Port()
	return port == "" || isDigits(port)
}

func isDigits(value string) bool {
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return value != ""
}

package domain

import (
	"errors"
	"net/url"
	"slices"
	"strings"
)

var ErrSiteUnavailable = errors.New("site URL is not configured for OAuth")

// Site is the authorization server identity derived from the instance site URL.
type Site struct {
	Issuer string
}

// ParseSite accepts the configured site URL when it is HTTPS, or plain HTTP on
// a loopback host for development. The issuer has no trailing slash.
func ParseSite(raw string) (Site, error) {
	issuer := strings.TrimRight(strings.TrimSpace(raw), "/")
	parsed, err := url.Parse(issuer)
	if issuer == "" || err != nil || parsed.Hostname() == "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.Fragment != "" || strings.Contains(issuer, "#") {
		return Site{}, ErrSiteUnavailable
	}
	switch parsed.Scheme {
	case "https":
	case "http":
		if !slices.Contains(loopbackHosts, parsed.Hostname()) {
			return Site{}, ErrSiteUnavailable
		}
	default:
		return Site{}, ErrSiteUnavailable
	}
	return Site{Issuer: issuer}, nil
}

// Resource is the protected resource identifier of the MCP endpoint.
func (site Site) Resource() string { return site.Issuer + "/mcp" }

// ProtectedResourceMetadataURL is the RFC 9728 metadata URL of /mcp.
func (site Site) ProtectedResourceMetadataURL() string {
	return site.Issuer + "/.well-known/oauth-protected-resource/mcp"
}

func (site Site) Endpoint(path string) string { return site.Issuer + path }

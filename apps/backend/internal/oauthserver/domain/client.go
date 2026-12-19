package domain

import (
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalidClient         = errors.New("invalid client")
	ErrInvalidClientMetadata = errors.New("invalid client metadata")
)

const (
	maxClientNameLength  = 120
	maxRedirectURIs      = 10
	tokenAuthMethodNone  = "none"
	grantAuthorization   = "authorization_code"
	responseTypeCode     = "code"
	metadataURLSchemeTag = "https://"
)

// ClientMetadata is the subset of RFC 7591 client metadata used by CIMD
// documents and DCR requests.
type ClientMetadata struct {
	ClientID                string   `json:"client_id,omitempty"`
	ClientName              string   `json:"client_name,omitempty"`
	RedirectURIs            []string `json:"redirect_uris"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method,omitempty"`
	GrantTypes              []string `json:"grant_types,omitempty"`
	ResponseTypes           []string `json:"response_types,omitempty"`
	ClientSecret            string   `json:"client_secret,omitempty"`
}

// IsMetadataURLClientID reports whether a client_id names a Client ID Metadata
// Document rather than a registered client.
func IsMetadataURLClientID(clientID string) bool {
	return strings.HasPrefix(clientID, metadataURLSchemeTag)
}

// ValidateMetadataURL enforces the CIMD client_id URL rules: HTTPS on port 443
// with a path, no credentials, fragment or dot segments.
func ValidateMetadataURL(clientID string) error {
	parsed, err := url.Parse(clientID)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil ||
		strings.Contains(clientID, "#") || parsed.Opaque != "" {
		return ErrInvalidClient
	}
	if port := parsed.Port(); port != "" && port != "443" {
		return ErrInvalidClient
	}
	if parsed.Path == "" || parsed.Path == "/" {
		return ErrInvalidClient
	}
	for _, segment := range strings.Split(parsed.Path, "/") {
		if segment == "." || segment == ".." {
			return ErrInvalidClient
		}
	}
	return nil
}

// ClientIDHost returns the host of a CIMD client_id, or "" for DCR clients.
func ClientIDHost(clientID string) string {
	if !IsMetadataURLClientID(clientID) {
		return ""
	}
	parsed, err := url.Parse(clientID)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

// ParseClientMetadataDocument validates a fetched CIMD document for clientID.
func ParseClientMetadataDocument(clientID string, document []byte) (Client, error) {
	var metadata ClientMetadata
	if err := json.Unmarshal(document, &metadata); err != nil {
		return Client{}, ErrInvalidClientMetadata
	}
	if metadata.ClientID != clientID || strings.TrimSpace(metadata.ClientName) == "" {
		return Client{}, ErrInvalidClientMetadata
	}
	return metadata.client(clientID, metadata.ClientName)
}

// NewRegisteredClient validates a DCR request for a public client. A missing
// client_name falls back to the first redirect URI's host.
func NewRegisteredClient(clientID string, metadata ClientMetadata) (Client, error) {
	if metadata.ClientID != "" {
		return Client{}, ErrInvalidClientMetadata
	}
	name := strings.TrimSpace(metadata.ClientName)
	if name == "" && len(metadata.RedirectURIs) > 0 {
		name = RedirectHost(metadata.RedirectURIs[0])
	}
	return metadata.client(clientID, name)
}

func (metadata ClientMetadata) client(clientID, name string) (Client, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "", utf8.RuneCountInString(name) > maxClientNameLength, strings.ContainsAny(name, "\r\n\t"):
		return Client{}, ErrInvalidClientMetadata
	case len(metadata.RedirectURIs) == 0, len(metadata.RedirectURIs) > maxRedirectURIs:
		return Client{}, ErrInvalidClientMetadata
	case metadata.TokenEndpointAuthMethod != "" && metadata.TokenEndpointAuthMethod != tokenAuthMethodNone:
		return Client{}, ErrInvalidClientMetadata
	case metadata.ClientSecret != "":
		return Client{}, ErrInvalidClientMetadata
	case !supportsAuthorizationCode(metadata.GrantTypes):
		return Client{}, ErrInvalidClientMetadata
	case !subset(metadata.ResponseTypes, responseTypeCode):
		return Client{}, ErrInvalidClientMetadata
	}
	for _, uri := range metadata.RedirectURIs {
		if err := ValidateRedirectURI(uri); err != nil {
			return Client{}, ErrInvalidClientMetadata
		}
	}
	return Client{ID: clientID, Name: name, RedirectURIs: slices.Clone(metadata.RedirectURIs)}, nil
}

// supportsAuthorizationCode reports whether a client can use the
// authorization code flow. An empty list means authorization_code (RFC 7591).
// Grant types the server does not support, such as jwt-bearer in claude.ai's
// metadata document, are ignored: the token endpoint never issues them.
func supportsAuthorizationCode(grantTypes []string) bool {
	return len(grantTypes) == 0 || slices.Contains(grantTypes, grantAuthorization)
}

func subset(values []string, allowed ...string) bool {
	for _, value := range values {
		if !slices.Contains(allowed, value) {
			return false
		}
	}
	return true
}

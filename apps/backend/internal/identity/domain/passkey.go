package domain

import (
	"encoding/binary"
	"errors"
	"net"
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	DefaultPasskeyName   = "Passkey"
	MaxPasskeyNameLength = 100
)

var ErrPasskeyNameInvalid = errors.New("passkey name must be between 1 and 100 characters")

// ParseWebAuthnRP derives the Relying Party ID and canonical origin from the
// administrator-configured site_url. Only HTTPS domain origins and
// http://localhost (for local development and E2E) are accepted.
func ParseWebAuthnRP(rawSiteURL string) (rpID string, rpOrigin string, ok bool) {
	trimmed := strings.TrimSpace(rawSiteURL)
	if trimmed == "" {
		return "", "", false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return "", "", false
	}
	scheme := strings.ToLower(parsed.Scheme)
	hostname := strings.ToLower(parsed.Hostname())
	if hostname == "" {
		return "", "", false
	}
	switch scheme {
	case "https":
		if net.ParseIP(hostname) != nil {
			return "", "", false
		}
	case "http":
		if hostname != "localhost" {
			return "", "", false
		}
	default:
		return "", "", false
	}
	origin := scheme + "://" + strings.ToLower(parsed.Host)
	return hostname, origin, true
}

func NormalizePasskeyName(raw string, allowDefault bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		if allowDefault {
			return DefaultPasskeyName, nil
		}
		return "", ErrPasskeyNameInvalid
	}
	if utf8.RuneCountInString(trimmed) > MaxPasskeyNameLength {
		return "", ErrPasskeyNameInvalid
	}
	return trimmed, nil
}

func WebAuthnUserHandle(userID int64) []byte {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(userID))
	return buf[:]
}

func ParseWebAuthnUserHandle(handle []byte) (int64, bool) {
	if len(handle) != 8 {
		return 0, false
	}
	id := int64(binary.BigEndian.Uint64(handle))
	if id <= 0 {
		return 0, false
	}
	return id, true
}

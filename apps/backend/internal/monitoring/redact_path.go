package monitoring

import "strings"

// secretPathPrefixes lists routes whose last path segment is a bearer
// credential. Logs and error reports must not store it.
var secretPathPrefixes = []string{
	"/api/v9/ical/workspace_user/",
}

// RedactRequestPath replaces the credential segment of a secret-bearing route
// with "[redacted]" and returns every other path unchanged.
func RedactRequestPath(path string) string {
	for _, prefix := range secretPathPrefixes {
		if strings.HasPrefix(path, prefix) && len(path) > len(prefix) {
			return prefix + "[redacted]"
		}
	}
	return path
}

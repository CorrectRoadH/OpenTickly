package monitoring

import "regexp"

// secretPathSegment matches routes whose last path segment is a bearer
// credential (the Toggl iCal feed token). Logs and error reports must not
// store it.
var secretPathSegment = regexp.MustCompile(`(/api/v9/ical/workspace_user/)[^/?#\s"'<>]+`)

// RedactRequestPath replaces the credential segment of a secret-bearing route
// with "[redacted]". It accepts a path, an absolute URL, or free text such as
// an error message, and returns everything else unchanged.
func RedactRequestPath(value string) string {
	return secretPathSegment.ReplaceAllString(value, "${1}[redacted]")
}

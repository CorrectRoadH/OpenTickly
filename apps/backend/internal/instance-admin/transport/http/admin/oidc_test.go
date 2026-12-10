package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	adminapi "opentoggl/backend/apps/backend/internal/http/generated/admin"
	"opentoggl/backend/apps/backend/internal/instance-admin/application"

	"github.com/labstack/echo/v5"
)

type stubOIDCDiscoverer struct{ err error }

func (stub stubOIDCDiscoverer) Discover(context.Context, string) (application.OIDCDiscovery, error) {
	return application.OIDCDiscovery{}, stub.err
}

// The discovery test must not become a probe of the server's own network: the
// dial error names internal hosts and ports, so only its class is reported.
func TestOIDCDiscoveryTestNeverReturnsTheNetworkCause(t *testing.T) {
	cause := errors.New("Get \"https://10.0.0.5:8443/.well-known/openid-configuration\": dial tcp 10.0.0.5:8443: connect: connection refused")
	cases := map[string]error{
		"private or local network": fmt.Errorf("%w: %w", application.ErrOIDCDiscoveryForbiddenTarget, cause),
		"not an https URL":         fmt.Errorf("%w: %w", application.ErrOIDCDiscoveryInsecureEndpoint, cause),
		"Could not load":           fmt.Errorf("%w: %w", application.ErrOIDCDiscoveryFailed, cause),
		"Could not load ":          cause,
	}
	for want, discoveryErr := range cases {
		service, err := application.NewService(application.Config{
			Bootstrap: stubStore{}, RegistrationPolicy: stubStore{}, InstanceUsers: stubStore{},
			InstanceConfig: stubStore{}, OIDCConfig: stubStore{}, OrgLister: stubStore{},
			UserCreator: stubStore{}, EmailSender: &stubEmailSender{}, Clock: stubStore{},
			OIDCDiscoverer: stubOIDCDiscoverer{err: discoveryErr},
		})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/admin/v1/sso/oidc/test", strings.NewReader(`{"issuer_url":"https://idp.example.com"}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		if err := NewHandler(service, nil, nil).TestInstanceOidcConfig(echo.New().NewContext(req, rec)); err != nil {
			t.Fatal(err)
		}
		var result adminapi.OidcDiscoveryResult
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusOK || result.Ok {
			t.Fatalf("%q: status=%d ok=%v", want, rec.Code, result.Ok)
		}
		if !strings.Contains(result.Message, strings.TrimSpace(want)) {
			t.Fatalf("message %q does not describe the failure class %q", result.Message, want)
		}
		for _, leak := range []string{"10.0.0.5", "8443", "dial tcp", "connection refused"} {
			if strings.Contains(rec.Body.String(), leak) {
				t.Fatalf("response leaks %q: %s", leak, rec.Body.String())
			}
		}
	}
}

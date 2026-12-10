package bootstrap

import (
	"context"
	"net/http"
	"testing"
	"time"

	webapi "opentoggl/backend/apps/backend/internal/http/generated/web"
	instanceadminpostgres "opentoggl/backend/apps/backend/internal/instance-admin/infra/postgres"
)

func TestOAuthGrantsRevokedWhenTwoFactorChanges(t *testing.T) {
	f := newOAuthFixture(t)
	password := webapi.TwoFactorPasswordRequest{Password: oauthTestPassword}

	tokens := f.connect("")
	setup := twoFactorBody[webapi.TwoFactorSetup](t,
		performJSONRequest(t, f.app, http.MethodPost, twoFactorAccount+"/setup", password, f.cookie), http.StatusOK)
	twoFactorBody[webapi.TwoFactorRecoveryCodes](t, performJSONRequest(t, f.app, http.MethodPost, twoFactorAccount+"/enable",
		webapi.TwoFactorCodeRequest{Code: generateTwoFactorTestCode(t, setup.Secret, time.Now())}, f.cookie), http.StatusOK)
	if f.verifies(tokens.AccessToken) {
		t.Fatal("enabling 2FA left an OAuth grant usable")
	}

	tokens = f.connect("")
	if response := performJSONRequest(t, f.app, http.MethodPost, twoFactorAccount+"/disable", password, f.cookie); response.Code != http.StatusNoContent {
		t.Fatalf("disable 2FA returned %d: %s", response.Code, response.Body)
	}
	if f.verifies(tokens.AccessToken) {
		t.Fatal("disabling 2FA left an OAuth grant usable")
	}
}

func TestOAuthGrantsRevokedWhenInstanceAdminDisablesUser(t *testing.T) {
	f := newOAuthFixture(t)
	tokens := f.connect("")
	users := oauthRevokingInstanceUsers{InstanceUserStore: instanceadminpostgres.NewStore(f.db.Pool), oauth: f.app.oauthApp}
	if err := users.DisableUser(context.Background(), f.userID); err != nil {
		t.Fatal(err)
	}
	if f.verifies(tokens.AccessToken) {
		t.Fatal("an instance-admin disable left an OAuth grant usable")
	}
}

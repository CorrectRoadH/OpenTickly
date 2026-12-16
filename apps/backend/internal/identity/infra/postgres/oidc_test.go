package postgres_test

import (
	"context"
	"errors"
	"testing"

	"opentoggl/backend/apps/backend/internal/identity/application"
	"opentoggl/backend/apps/backend/internal/identity/domain"
	identitypostgres "opentoggl/backend/apps/backend/internal/identity/infra/postgres"
	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"
)

const testIssuer = "https://accounts.google.com"

func seedOIDCConfig(t *testing.T, db *pgtest.Database, enabled bool) {
	t.Helper()
	if _, err := db.Pool.Exec(context.Background(), `INSERT INTO instance_admin_oidc_config (id, enabled, issuer_url, client_id) VALUES (1, $1, $2, 'cid')
		ON CONFLICT (id) DO UPDATE SET enabled = EXCLUDED.enabled, issuer_url = EXCLUDED.issuer_url`, enabled, testIssuer); err != nil {
		t.Fatalf("seed oidc config: %v", err)
	}
}

func seedUser(t *testing.T, db *pgtest.Database, id int64, email string) {
	t.Helper()
	user, err := domain.RegisterUser(domain.RegisterParams{ID: id, Email: email, FullName: "Seed", Password: "password-1", APIToken: "tok-" + email, Timezone: "UTC"})
	if err != nil {
		t.Fatalf("build user: %v", err)
	}
	if err := identitypostgres.NewUserRepository(db.Pool).Save(context.Background(), user); err != nil {
		t.Fatalf("save user: %v", err)
	}
}

func newUser(t *testing.T, id int64, email string) *domain.User {
	t.Helper()
	user, err := domain.RegisterUser(domain.RegisterParams{ID: id, Email: email, FullName: "Provisioned", Password: "random-password", APIToken: "tok-new-" + email, Timezone: "UTC"})
	if err != nil {
		t.Fatalf("build new user: %v", err)
	}
	return user
}

func TestOIDCLoginLinksVerifiedEmailThenReusesBinding(t *testing.T) {
	db := pgtest.OpenEphemeral(t)
	ctx := context.Background()
	seedOIDCConfig(t, db, true)
	seedUser(t, db, 7001, "yuri@example.com")
	repo := identitypostgres.NewOIDCRepository(db.Pool)

	identity := application.OIDCIdentity{ConfigRevision: 1, Issuer: testIssuer, Subject: "sub-1", Email: "Yuri@Example.com", EmailVerified: true}
	first, err := repo.Login(ctx, application.OIDCLoginWrite{Identity: identity, AllowEmailLink: true, SessionID: "sess-1"})
	if err != nil {
		t.Fatalf("first login: %v", err)
	}
	if !first.Linked || first.Provisioned || first.User.ID() != 7001 {
		t.Fatalf("expected link to existing user, got %+v", first)
	}

	// Second login must resolve through the binding even if the email changed
	// at the provider and linking is no longer allowed.
	identity.Email = "other@elsewhere.com"
	second, err := repo.Login(ctx, application.OIDCLoginWrite{Identity: identity, AllowEmailLink: false, SessionID: "sess-2"})
	if err != nil {
		t.Fatalf("second login: %v", err)
	}
	if second.Linked || second.Provisioned || second.User.ID() != 7001 {
		t.Fatalf("expected binding reuse, got %+v", second)
	}
	var owner int64
	if err := db.Pool.QueryRow(ctx, `SELECT user_id FROM identity_sessions WHERE id='sess-2'`).Scan(&owner); err != nil || owner != 7001 {
		t.Fatalf("session not issued: owner=%d err=%v", owner, err)
	}
}

func TestOIDCLoginProvisionsWhenAllowed(t *testing.T) {
	db := pgtest.OpenEphemeral(t)
	ctx := context.Background()
	seedOIDCConfig(t, db, true)
	repo := identitypostgres.NewOIDCRepository(db.Pool)

	identity := application.OIDCIdentity{ConfigRevision: 1, Issuer: testIssuer, Subject: "sub-new", Email: "new@example.com", EmailVerified: true}
	result, err := repo.Login(ctx, application.OIDCLoginWrite{Identity: identity, AllowEmailLink: true, NewUser: newUser(t, 7100, "new@example.com"), SessionID: "sess-new"})
	if err != nil {
		t.Fatalf("provision: %v", err)
	}
	if !result.Provisioned || result.User.ID() != 7100 {
		t.Fatalf("expected provisioning, got %+v", result)
	}
}

func TestOIDCLoginRejectsUnknownIdentityWithoutProvisioning(t *testing.T) {
	db := pgtest.OpenEphemeral(t)
	ctx := context.Background()
	seedOIDCConfig(t, db, true)
	repo := identitypostgres.NewOIDCRepository(db.Pool)

	identity := application.OIDCIdentity{ConfigRevision: 1, Issuer: testIssuer, Subject: "sub-x", Email: "nobody@example.com", EmailVerified: true}
	_, err := repo.Login(ctx, application.OIDCLoginWrite{Identity: identity, AllowEmailLink: true, SessionID: "sess-x"})
	if !errors.Is(err, application.ErrOIDCAccountNotFound) {
		t.Fatalf("expected account not found, got %v", err)
	}

	seedUser(t, db, 7200, "nobody@example.com")
	_, err = repo.Login(ctx, application.OIDCLoginWrite{Identity: identity, AllowEmailLink: false, SessionID: "sess-y"})
	if !errors.Is(err, application.ErrOIDCAccountNotFound) {
		t.Fatalf("link must be refused when the application disallowed it, got %v", err)
	}
	var count int
	if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM identity_oidc_bindings`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("no binding may be written on rejection, count=%d err=%v", count, err)
	}
}

func TestOIDCLoginFailsClosedWhenDisabledOrIssuerDiffers(t *testing.T) {
	db := pgtest.OpenEphemeral(t)
	ctx := context.Background()
	repo := identitypostgres.NewOIDCRepository(db.Pool)
	identity := application.OIDCIdentity{ConfigRevision: 1, Issuer: testIssuer, Subject: "sub", Email: "a@example.com", EmailVerified: true}

	if _, err := repo.Login(ctx, application.OIDCLoginWrite{Identity: identity, AllowEmailLink: true, SessionID: "s0"}); !errors.Is(err, application.ErrSSOConfigurationChanged) {
		t.Fatalf("no config row must fail closed, got %v", err)
	}
	seedOIDCConfig(t, db, false)
	if _, err := repo.Login(ctx, application.OIDCLoginWrite{Identity: identity, AllowEmailLink: true, SessionID: "s1"}); !errors.Is(err, application.ErrSSOConfigurationChanged) {
		t.Fatalf("disabled config must fail closed, got %v", err)
	}
	seedOIDCConfig(t, db, true)
	identity.Issuer = "https://other.example"
	if _, err := repo.Login(ctx, application.OIDCLoginWrite{Identity: identity, AllowEmailLink: true, SessionID: "s2"}); !errors.Is(err, application.ErrSSOConfigurationChanged) {
		t.Fatalf("issuer mismatch must fail closed, got %v", err)
	}
}

func TestOIDCLoginRejectsSecondIdentityForSameUser(t *testing.T) {
	db := pgtest.OpenEphemeral(t)
	ctx := context.Background()
	seedOIDCConfig(t, db, true)
	seedUser(t, db, 7300, "dup@example.com")
	repo := identitypostgres.NewOIDCRepository(db.Pool)

	base := application.OIDCIdentity{ConfigRevision: 1, Issuer: testIssuer, Subject: "sub-a", Email: "dup@example.com", EmailVerified: true}
	if _, err := repo.Login(ctx, application.OIDCLoginWrite{Identity: base, AllowEmailLink: true, SessionID: "s1"}); err != nil {
		t.Fatalf("first link: %v", err)
	}
	base.Subject = "sub-b"
	if _, err := repo.Login(ctx, application.OIDCLoginWrite{Identity: base, AllowEmailLink: true, SessionID: "s2"}); !errors.Is(err, application.ErrSSOBindingTaken) {
		t.Fatalf("a second subject for the same user must be rejected, got %v", err)
	}
}

// A provider assertion alone must not take over an account that guards the
// instance or that asked for a second factor; an existing binding still works.
func TestOIDCLoginNeverLinksProtectedAccountsByEmail(t *testing.T) {
	db := pgtest.OpenEphemeral(t)
	ctx := context.Background()
	seedOIDCConfig(t, db, true)
	seedUser(t, db, 7101, "admin@example.com")
	seedUser(t, db, 7102, "totp@example.com")
	seedUser(t, db, 7103, "pending-totp@example.com")
	if _, err := db.Pool.Exec(ctx, `UPDATE identity_users SET is_instance_admin = true WHERE id = 7101`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `INSERT INTO identity_user_totp (user_id, secret_ciphertext, enabled_at) VALUES (7102, 'x', now()), (7103, 'x', NULL)`); err != nil {
		t.Fatal(err)
	}
	repo := identitypostgres.NewOIDCRepository(db.Pool)
	login := func(subject, email, session string) (application.OIDCStoredLogin, error) {
		identity := application.OIDCIdentity{ConfigRevision: 1, Issuer: testIssuer, Subject: subject, Email: email, EmailVerified: true}
		return repo.Login(ctx, application.OIDCLoginWrite{Identity: identity, AllowEmailLink: true, SessionID: session})
	}

	for _, email := range []string{"admin@example.com", "totp@example.com"} {
		if _, err := login("sub-"+email, email, "sess-"+email); !errors.Is(err, application.ErrOIDCLinkNotAllowed) {
			t.Fatalf("%s: expected link refusal, got %v", email, err)
		}
	}
	var bindings, sessions int
	if err := db.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM identity_oidc_bindings), (SELECT count(*) FROM identity_sessions)`).Scan(&bindings, &sessions); err != nil || bindings != 0 || sessions != 0 {
		t.Fatalf("a refused link must leave no binding or session: bindings=%d sessions=%d err=%v", bindings, sessions, err)
	}

	if result, err := login("sub-pending", "pending-totp@example.com", "sess-pending"); err != nil || !result.Linked {
		t.Fatalf("an unfinished TOTP enrollment must not block linking: %+v %v", result, err)
	}

	if _, err := db.Pool.Exec(ctx, `INSERT INTO identity_oidc_bindings (issuer, subject, user_id) VALUES ($1, 'sub-bound-admin', 7101)`, testIssuer); err != nil {
		t.Fatal(err)
	}
	if result, err := login("sub-bound-admin", "admin@example.com", "sess-bound"); err != nil || result.User.ID() != 7101 {
		t.Fatalf("an existing binding must keep working for a protected account: %+v %v", result, err)
	}
}

func TestOIDCAdminAutoLinkRequiresPinnedConfigAndNoTOTP(t *testing.T) {
	db := pgtest.OpenEphemeral(t)
	ctx := context.Background()
	seedOIDCConfig(t, db, true)
	seedUser(t, db, 7401, "owner@example.com")
	seedUser(t, db, 7402, "mfa@example.com")
	if _, err := db.Pool.Exec(ctx, `UPDATE identity_users SET is_instance_admin=true WHERE id IN (7401,7402); INSERT INTO identity_user_totp (user_id,secret_ciphertext,enabled_at) VALUES(7402,'x',now())`); err != nil {
		t.Fatal(err)
	}
	identity := application.OIDCIdentity{ConfigRevision: 1, Issuer: testIssuer, Subject: "owner", Email: "owner@example.com", EmailVerified: true}
	login := func(issuer, client string, want error) {
		t.Helper()
		repo := identitypostgres.NewOIDCRepository(db.Pool).WithAdminAutoLink(issuer, client)
		got, err := repo.Login(ctx, application.OIDCLoginWrite{Identity: identity, AllowEmailLink: true, SessionID: "owner-session"})
		if !errors.Is(err, want) {
			t.Fatalf("login: got %v want %v", err, want)
		}
		if want == nil && (!got.Linked || got.User.ID() != 7401) {
			t.Fatal("did not link existing admin")
		}
	}
	login(testIssuer, "wrong", application.ErrOIDCLinkNotAllowed)
	login(testIssuer+"/", "cid", application.ErrOIDCLinkNotAllowed)
	identity.ConfigRevision = 2
	login(testIssuer, "cid", application.ErrSSOConfigurationChanged)
	identity.ConfigRevision = 1
	identity.EmailVerified = false
	login(testIssuer, "cid", application.ErrOIDCAccountNotFound)
	identity.EmailVerified = true
	identity.Email = "mfa@example.com"
	login(testIssuer, "cid", application.ErrOIDCLinkNotAllowed)
	identity.Email = "OWNER@example.com"
	login(testIssuer, "cid", nil)
}

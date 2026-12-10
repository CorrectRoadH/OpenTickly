package bootstrap

import (
	"bytes"
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	instanceadmindomain "opentoggl/backend/apps/backend/internal/instance-admin/domain"
	instanceadminpostgres "opentoggl/backend/apps/backend/internal/instance-admin/infra/postgres"
	"opentoggl/backend/apps/backend/internal/platform"
	platformconfig "opentoggl/backend/apps/backend/internal/platform/config"
	"opentoggl/backend/apps/backend/internal/secretbox"
	"opentoggl/backend/apps/backend/internal/testsupport/pgtest"
)

func TestConfigFromEnvironmentReadsOIDCSettings(t *testing.T) {
	env := map[string]string{
		"PORT": "8080", "DATABASE_URL": "postgres://db/opentoggl", "REDIS_URL": "redis://cache:6379/0",
		"OPENTOGGL_OIDC_ALLOW_PRIVATE_TARGETS": "true", "OPENTOGGL_OIDC_ENCRYPTION_KEY": "key-material",
	}
	cfg, err := ConfigFromEnvironment(func(name string) string { return env[name] })
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.OIDC.AllowPrivateTargets || cfg.OIDC.EncryptionKey != "key-material" {
		t.Fatalf("OIDC settings not read: %+v", cfg.OIDC)
	}
	delete(env, "OPENTOGGL_OIDC_ALLOW_PRIVATE_TARGETS")
	if cfg, err = ConfigFromEnvironment(func(name string) string { return env[name] }); err != nil || cfg.OIDC.AllowPrivateTargets {
		t.Fatalf("private provider targets must be refused by default: %+v %v", cfg.OIDC, err)
	}
}

func TestNewAppRejectsMalformedOIDCEncryptionKey(t *testing.T) {
	_, err := NewApp(Config{Server: ServerConfig{ListenAddress: ":0"}, Database: DatabaseConfig{PrimaryDSN: "postgres://db/opentoggl"}, Redis: RedisConfig{Address: "redis://cache:6379/0"}, OIDC: OIDCConfig{EncryptionKey: "not-a-key"}})
	if err == nil || !strings.Contains(err.Error(), "OPENTOGGL_OIDC_ENCRYPTION_KEY") {
		t.Fatalf("expected the key to be rejected at startup, got %v", err)
	}
}

// A stored client secret that the configured key cannot open must stop the
// server at startup instead of failing every login later.
func TestOIDCStartupRequiresTheKeyThatSealedTheStoredSecret(t *testing.T) {
	db := pgtest.OpenEphemeral(t)
	box := func(seed byte) *secretbox.Box {
		box, err := secretbox.New("OPENTOGGL_OIDC_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{seed}, 32)))
		if err != nil {
			t.Fatal(err)
		}
		return box
	}
	handles := func(secretBox *secretbox.Box) *platform.Handles {
		handles := platform.NewHandles(platformconfig.StartupConfig{Database: DatabaseConfig{PrimaryDSN: db.ConnString()}, Redis: RedisConfig{Address: "redis://127.0.0.1:6379/0"}})
		t.Cleanup(handles.Database.Close)
		handles.OIDC.SecretBox = secretBox
		return handles
	}
	if err := verifyOIDCStartup(handles(nil)); err != nil {
		t.Fatalf("an instance without OIDC must start without the key: %v", err)
	}
	store := instanceadminpostgres.NewStore(db.Pool).WithOIDCSecretBox(box(1))
	if _, err := store.SaveOIDCConfig(context.Background(), instanceadmindomain.OIDCConfig{ClientSecret: "client-secret", UpdatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := verifyOIDCStartup(handles(box(1))); err != nil {
		t.Fatalf("the sealing key must start: %v", err)
	}
	for name, secretBox := range map[string]*secretbox.Box{"missing key": nil, "another key": box(2)} {
		if err := verifyOIDCStartup(handles(secretBox)); err == nil || !strings.Contains(err.Error(), "OPENTOGGL_OIDC_ENCRYPTION_KEY") {
			t.Fatalf("%s: expected startup to fail naming the key, got %v", name, err)
		}
	}
}

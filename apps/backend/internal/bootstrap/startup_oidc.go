package bootstrap

import (
	"context"
	"fmt"

	instanceadminpostgres "opentoggl/backend/apps/backend/internal/instance-admin/infra/postgres"
	"opentoggl/backend/apps/backend/internal/platform"
)

// verifyOIDCStartup refuses to start when a client secret is stored that
// OPENTOGGL_OIDC_ENCRYPTION_KEY is missing for or cannot decrypt, instead of
// failing later on every login.
func verifyOIDCStartup(handles *platform.Handles) error {
	ctx, cancel := context.WithTimeout(context.Background(), startupDependencyProbeTimeout)
	defer cancel()
	store := instanceadminpostgres.NewStore(handles.Database.Pool()).WithOIDCSecretBox(handles.OIDC.SecretBox)
	if _, err := store.GetOIDCConfig(ctx); err != nil {
		return fmt.Errorf("check stored OpenID Connect configuration: %w", err)
	}
	return nil
}

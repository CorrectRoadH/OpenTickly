package bootstrap

import (
	"context"
	"errors"
	"fmt"

	identitypostgres "opentoggl/backend/apps/backend/internal/identity/infra/postgres"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The serve command migrates the database before App.Start checks enrollment.
func verifyTOTPStartup(cfg Config, pool *pgxpool.Pool) error {
	if cfg.TOTPEncryptionKey != "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), startupDependencyProbeTimeout)
	defer cancel()
	enabled, err := identitypostgres.NewTwoFactorRepository(pool).HasEnabledUsers(ctx)
	if err != nil {
		return fmt.Errorf("check existing two-factor enrollments: %w", err)
	}
	if enabled {
		return errors.New("OPENTOGGL_TOTP_ENCRYPTION_KEY is required because users have two-factor authentication enabled")
	}
	return nil
}

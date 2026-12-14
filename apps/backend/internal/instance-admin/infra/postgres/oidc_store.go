package postgres

import (
	"context"
	"errors"
	"fmt"

	"opentoggl/backend/apps/backend/internal/instance-admin/domain"
	"opentoggl/backend/apps/backend/internal/secretbox"

	"github.com/jackc/pgx/v5"
)

// --- InstanceOIDCConfigStore ---

const oidcConfigColumns = `enabled, provider_name, issuer_url, client_id, client_secret_ciphertext, allowed_email_domains, auto_provision, allow_any_email_domain, revision, updated_at`

// oidcClientSecretContext binds the ciphertext to its column so it cannot be
// replayed into another encrypted field.
const oidcClientSecretContext = "instance_admin_oidc_config.client_secret"

// WithOIDCSecretBox sets the cipher for the OIDC client secret. Without it a
// client secret can be neither stored nor read.
func (s *Store) WithOIDCSecretBox(box *secretbox.Box) *Store {
	s.oidcSecretBox = box
	return s
}

func (s *Store) GetOIDCConfig(ctx context.Context) (domain.OIDCConfig, error) {
	cfg, err := s.scanOIDCConfig(s.pool.QueryRow(ctx, `SELECT `+oidcConfigColumns+` FROM instance_admin_oidc_config WHERE id = 1`))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.OIDCConfig{}, nil
	}
	if err != nil {
		return domain.OIDCConfig{}, fmt.Errorf("instance-admin get oidc config: %w", err)
	}
	return cfg, nil
}

// SaveOIDCConfig upserts the singleton row under a row lock. The caller's
// Revision must match the stored one (zero when no row exists yet). When the
// issuer or client changed, every binding is dropped in the same transaction.
func (s *Store) SaveOIDCConfig(ctx context.Context, next domain.OIDCConfig) (domain.OIDCConfig, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.OIDCConfig{}, fmt.Errorf("instance-admin save oidc config: %w", err)
	}
	defer tx.Rollback(ctx)

	current, err := s.scanOIDCConfig(tx.QueryRow(ctx, `SELECT `+oidcConfigColumns+` FROM instance_admin_oidc_config WHERE id = 1 FOR UPDATE`))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return domain.OIDCConfig{}, fmt.Errorf("instance-admin lock oidc config: %w", err)
	}
	if current.Revision != next.Revision {
		return domain.OIDCConfig{}, domain.ErrOIDCConfigConflict
	}
	saved := next
	saved.Revision = current.Revision + 1
	if saved.AllowedEmailDomains == nil {
		saved.AllowedEmailDomains = []string{}
	}
	ciphertext, err := s.sealOIDCClientSecret(saved.ClientSecret)
	if err != nil {
		return domain.OIDCConfig{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO instance_admin_oidc_config (id, enabled, provider_name, issuer_url, client_id, client_secret_ciphertext, allowed_email_domains, auto_provision, allow_any_email_domain, revision, updated_at)
		VALUES (1, $1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (id) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			provider_name = EXCLUDED.provider_name,
			issuer_url = EXCLUDED.issuer_url,
			client_id = EXCLUDED.client_id,
			client_secret_ciphertext = EXCLUDED.client_secret_ciphertext,
			allowed_email_domains = EXCLUDED.allowed_email_domains,
			auto_provision = EXCLUDED.auto_provision,
			allow_any_email_domain = EXCLUDED.allow_any_email_domain,
			revision = EXCLUDED.revision,
			updated_at = EXCLUDED.updated_at`,
		saved.Enabled, saved.ProviderName, saved.IssuerURL, saved.ClientID, ciphertext,
		saved.AllowedEmailDomains, saved.AutoProvision, saved.AllowAnyEmailDomain, saved.Revision, saved.UpdatedAt,
	); err != nil {
		return domain.OIDCConfig{}, fmt.Errorf("instance-admin upsert oidc config: %w", err)
	}
	if current.TrustChanged(saved) {
		if _, err := tx.Exec(ctx, `DELETE FROM identity_oidc_bindings`); err != nil {
			return domain.OIDCConfig{}, fmt.Errorf("instance-admin reset oidc bindings: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.OIDCConfig{}, fmt.Errorf("instance-admin save oidc config: %w", err)
	}
	return saved, nil
}

func (s *Store) sealOIDCClientSecret(secret string) ([]byte, error) {
	if secret == "" {
		return nil, nil
	}
	if s.oidcSecretBox == nil {
		return nil, &domain.OIDCValidationError{Field: "client_secret", Reason: "OPENTOGGL_OIDC_ENCRYPTION_KEY must be set on the server before a client secret can be stored"}
	}
	ciphertext, err := s.oidcSecretBox.Seal(secret, oidcClientSecretContext)
	if err != nil {
		return nil, fmt.Errorf("instance-admin encrypt oidc client secret: %w", err)
	}
	return ciphertext, nil
}

func (s *Store) scanOIDCConfig(row pgx.Row) (domain.OIDCConfig, error) {
	var cfg domain.OIDCConfig
	var ciphertext []byte
	err := row.Scan(&cfg.Enabled, &cfg.ProviderName, &cfg.IssuerURL, &cfg.ClientID, &ciphertext,
		&cfg.AllowedEmailDomains, &cfg.AutoProvision, &cfg.AllowAnyEmailDomain, &cfg.Revision, &cfg.UpdatedAt)
	if cfg.AllowedEmailDomains == nil {
		cfg.AllowedEmailDomains = []string{}
	}
	if err != nil || len(ciphertext) == 0 {
		return cfg, err
	}
	if s.oidcSecretBox == nil {
		return cfg, domain.ErrOIDCSecretKeyUnavailable
	}
	secret, err := s.oidcSecretBox.Open(ciphertext, oidcClientSecretContext)
	if err != nil {
		return cfg, domain.ErrOIDCSecretKeyUnavailable
	}
	cfg.ClientSecret = secret
	return cfg, nil
}

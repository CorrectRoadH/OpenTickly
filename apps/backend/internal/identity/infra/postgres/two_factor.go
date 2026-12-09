package postgres

import (
	"context"
	"errors"
	"time"

	"opentoggl/backend/apps/backend/internal/identity/application"
	"opentoggl/backend/apps/backend/internal/identity/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TwoFactorRepository struct {
	pool *pgxpool.Pool
}

func NewTwoFactorRepository(pool *pgxpool.Pool) *TwoFactorRepository {
	return &TwoFactorRepository{pool: pool}
}

func (repo *TwoFactorRepository) HasEnabledUsers(ctx context.Context) (bool, error) {
	var enabled bool
	err := repo.pool.QueryRow(ctx, `select exists(select 1 from identity_user_totp where enabled_at is not null)`).Scan(&enabled)
	return enabled, err
}

func (repo *TwoFactorRepository) Status(ctx context.Context, userID int64) (application.TwoFactorStatus, error) {
	var status application.TwoFactorStatus
	err := repo.pool.QueryRow(ctx, `
		select enabled_at, (select count(*) from identity_user_recovery_codes
			where user_id = $1 and used_at is null)
		from identity_user_totp where user_id = $1 and enabled_at is not null
	`, userID).Scan(&status.EnabledAt, &status.RecoveryCodesRemaining)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.TwoFactorStatus{}, nil
	}
	return status, err
}

func (repo *TwoFactorRepository) DeleteChallengesByUserID(ctx context.Context, userID int64) error {
	_, err := repo.pool.Exec(ctx, `delete from identity_two_factor_challenges where user_id = $1`, userID)
	return err
}

func (repo *TwoFactorRepository) WithUser(ctx context.Context, userID int64, run func(*domain.User, application.TwoFactorTx) error) error {
	return pgx.BeginFunc(ctx, repo.pool, func(tx pgx.Tx) error {
		return withTwoFactorUser(ctx, tx, userID, "", run)
	})
}

func (repo *TwoFactorRepository) WithChallenge(ctx context.Context, tokenHash string, run func(*domain.User, application.TwoFactorTx) error) error {
	return pgx.BeginFunc(ctx, repo.pool, func(tx pgx.Tx) error {
		var userID int64
		err := tx.QueryRow(ctx, `select user_id from identity_two_factor_challenges where token_hash = $1`, tokenHash).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return application.ErrTwoFactorExpired
		}
		if err != nil {
			return err
		}
		err = withTwoFactorUser(ctx, tx, userID, tokenHash, run)
		if errors.Is(err, domain.ErrUserNotFound) {
			return application.ErrTwoFactorExpired
		}
		return err
	})
}

// All enrollment, challenge and local session writes acquire the user row first.
func withTwoFactorUser(ctx context.Context, tx pgx.Tx, userID int64, tokenHash string, run func(*domain.User, application.TwoFactorTx) error) error {
	user, err := scanUser(tx.QueryRow(ctx, `select `+userColumns+` from identity_users where id = $1 for update`, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrUserNotFound
	}
	if err != nil {
		return err
	}
	return run(user, twoFactorTx{tx: tx, userID: userID, tokenHash: tokenHash})
}

type twoFactorTx struct {
	tx        pgx.Tx
	userID    int64
	tokenHash string
}

func (store twoFactorTx) Enrollment(ctx context.Context) (application.TwoFactorEnrollment, error) {
	var enrollment application.TwoFactorEnrollment
	err := store.tx.QueryRow(ctx, `
		select secret_ciphertext, enabled_at, last_used_step from identity_user_totp where user_id = $1
	`, store.userID).Scan(&enrollment.SecretCiphertext, &enrollment.EnabledAt, &enrollment.LastUsedStep)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.TwoFactorEnrollment{}, nil
	}
	return enrollment, err
}

func (store twoFactorTx) RequireSession(ctx context.Context, sessionID string) error {
	return lockSSOSession(ctx, store.tx, store.userID, sessionID)
}

func (store twoFactorTx) SavePending(ctx context.Context, ciphertext []byte) error {
	_, err := store.tx.Exec(ctx, `
		insert into identity_user_totp (user_id, secret_ciphertext) values ($1, $2)
		on conflict (user_id) do update set secret_ciphertext = excluded.secret_ciphertext, updated_at = now()
	`, store.userID, ciphertext)
	return err
}

func (store twoFactorTx) Enable(ctx context.Context, now time.Time, step int64, sessionID string) error {
	if _, err := store.tx.Exec(ctx, `
		update identity_user_totp set enabled_at = $2, last_used_step = $3, updated_at = $2 where user_id = $1
	`, store.userID, now, step); err != nil {
		return err
	}
	_, err := store.tx.Exec(ctx, `delete from identity_sessions where user_id = $1 and id <> $2`, store.userID, sessionID)
	return err
}

func (store twoFactorTx) Disable(ctx context.Context) error {
	if _, err := store.tx.Exec(ctx, `delete from identity_user_totp where user_id = $1`, store.userID); err != nil {
		return err
	}
	if err := store.deleteRecoveryCodes(ctx); err != nil {
		return err
	}
	_, err := store.tx.Exec(ctx, `delete from identity_two_factor_challenges where user_id = $1`, store.userID)
	return err
}

func (store twoFactorTx) deleteRecoveryCodes(ctx context.Context) error {
	_, err := store.tx.Exec(ctx, `delete from identity_user_recovery_codes where user_id = $1`, store.userID)
	return err
}

func (store twoFactorTx) ReplaceRecoveryCodes(ctx context.Context, hashes []string) error {
	if err := store.deleteRecoveryCodes(ctx); err != nil {
		return err
	}
	_, err := store.tx.Exec(ctx, `
		insert into identity_user_recovery_codes (user_id, code_hash) select $1, unnest($2::text[])
	`, store.userID, hashes)
	return err
}

func (store twoFactorTx) ConsumeRecoveryCode(ctx context.Context, hash string, now time.Time) (bool, error) {
	tag, err := store.tx.Exec(ctx, `
		update identity_user_recovery_codes set used_at = $3 where user_id = $1 and code_hash = $2 and used_at is null
	`, store.userID, hash, now)
	return tag.RowsAffected() == 1, err
}

const maxActiveChallengesPerUser = 5

func (store twoFactorTx) CreateChallenge(ctx context.Context, hash string, now, expiresAt time.Time) error {
	if _, err := store.tx.Exec(ctx, `
		delete from identity_two_factor_challenges where user_id = $1 and expires_at <= $2
	`, store.userID, now); err != nil {
		return err
	}
	if _, err := store.tx.Exec(ctx, `
		delete from identity_two_factor_challenges
		where token_hash in (
			select token_hash from identity_two_factor_challenges
			where user_id = $1
			order by created_at desc, token_hash desc
			offset $2
		)
	`, store.userID, maxActiveChallengesPerUser-1); err != nil {
		return err
	}
	_, err := store.tx.Exec(ctx, `
		insert into identity_two_factor_challenges (token_hash, user_id, expires_at, created_at) values ($1, $2, $3, $4)
	`, hash, store.userID, expiresAt, now)
	return err
}

func (store twoFactorTx) CheckChallenge(ctx context.Context, now time.Time) error {
	var eligible bool
	err := store.tx.QueryRow(ctx, `
		select expires_at > $2 and failed_attempts < 5 from identity_two_factor_challenges where token_hash = $1
	`, store.tokenHash, now).Scan(&eligible)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !eligible {
		return application.ErrTwoFactorExpired
	}
	return err
}

func (store twoFactorTx) RecordChallengeFailure(ctx context.Context) error {
	var attempts int
	err := store.tx.QueryRow(ctx, `
		update identity_two_factor_challenges set failed_attempts = failed_attempts + 1
		where token_hash = $1 returning failed_attempts
	`, store.tokenHash).Scan(&attempts)
	if err != nil || attempts < 5 {
		return err
	}
	return store.CompleteChallenge(ctx, nil)
}

func (store twoFactorTx) CompleteChallenge(ctx context.Context, step *int64) error {
	if step != nil {
		if _, err := store.tx.Exec(ctx, `
			update identity_user_totp set last_used_step = $2, updated_at = now() where user_id = $1
		`, store.userID, *step); err != nil {
			return err
		}
	}
	_, err := store.tx.Exec(ctx, `delete from identity_two_factor_challenges where token_hash = $1`, store.tokenHash)
	return err
}

func (store twoFactorTx) PutSession(ctx context.Context, id string) error {
	return (&SessionRepository{pool: store.tx}).Put(ctx, application.Session{ID: id, UserID: store.userID})
}

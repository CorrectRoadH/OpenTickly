package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"opentoggl/backend/apps/backend/internal/identity/application"
	"opentoggl/backend/apps/backend/internal/identity/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const maxActivePasskeyChallengesPerUser = 5

type PasskeyRepository struct {
	pool *pgxpool.Pool
}

func NewPasskeyRepository(pool *pgxpool.Pool) *PasskeyRepository {
	return &PasskeyRepository{pool: pool}
}

func (repo *PasskeyRepository) ListByUserID(ctx context.Context, userID int64) ([]application.PasskeyRecord, error) {
	return listPasskeys(ctx, repo.pool, userID)
}

func (repo *PasskeyRepository) CreateChallenge(ctx context.Context, challenge application.PasskeyChallenge) error {
	return pgx.BeginFunc(ctx, repo.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from identity_passkey_challenges where expires_at <= $1`, challenge.CreatedAt); err != nil {
			return err
		}
		if challenge.UserID != nil {
			if _, err := tx.Exec(ctx, `
				delete from identity_passkey_challenges
				where token_hash in (
					select token_hash from identity_passkey_challenges
					where user_id = $1 and purpose = 'register'
					order by created_at desc, token_hash desc
					offset $2
				)
			`, *challenge.UserID, maxActivePasskeyChallengesPerUser-1); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `
			insert into identity_passkey_challenges (token_hash, purpose, user_id, session_data, expires_at, created_at)
			values ($1, $2, $3, $4, $5, $6)
		`, challenge.TokenHash, challenge.Purpose, challenge.UserID, challenge.SessionData, challenge.ExpiresAt, challenge.CreatedAt)
		return err
	})
}

func (repo *PasskeyRepository) DeleteChallengesByUserID(ctx context.Context, userID int64) error {
	_, err := repo.pool.Exec(ctx, `delete from identity_passkey_challenges where user_id = $1`, userID)
	return err
}

func (repo *PasskeyRepository) WithRegisterChallenge(
	ctx context.Context,
	userID int64,
	tokenHash string,
	now time.Time,
	run func(*domain.User, []application.PasskeyRecord, []byte, application.PasskeyRegisterTx) error,
) error {
	return pgx.BeginFunc(ctx, repo.pool, func(tx pgx.Tx) error {
		user, err := scanUser(tx.QueryRow(ctx, `select `+userColumns+` from identity_users where id = $1 for update`, userID))
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrUserNotFound
		}
		if err != nil {
			return err
		}
		var sessionData []byte
		var expiresAt time.Time
		err = tx.QueryRow(ctx, `
			delete from identity_passkey_challenges
			where token_hash = $1 and purpose = 'register' and user_id = $2
			returning session_data, expires_at
		`, tokenHash, userID).Scan(&sessionData, &expiresAt)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !expiresAt.After(now)) {
			return application.ErrPasskeyChallengeExpired
		}
		if err != nil {
			return err
		}
		existing, err := listPasskeys(ctx, tx, userID)
		if err != nil {
			return err
		}
		return run(user, existing, sessionData, passkeyRegisterTx{tx: tx})
	})
}

func (repo *PasskeyRepository) WithLoginChallenge(
	ctx context.Context,
	tokenHash string,
	now time.Time,
	run func([]byte, application.PasskeyLoginTx) error,
) error {
	return pgx.BeginFunc(ctx, repo.pool, func(tx pgx.Tx) error {
		var sessionData []byte
		var expiresAt time.Time
		err := tx.QueryRow(ctx, `
			delete from identity_passkey_challenges
			where token_hash = $1 and purpose = 'login'
			returning session_data, expires_at
		`, tokenHash).Scan(&sessionData, &expiresAt)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !expiresAt.After(now)) {
			return application.ErrPasskeyChallengeExpired
		}
		if err != nil {
			return err
		}
		return run(sessionData, passkeyLoginTx{tx: tx})
	})
}

func (repo *PasskeyRepository) Rename(ctx context.Context, userID, passkeyID int64, name string) (application.PasskeyRecord, error) {
	row := repo.pool.QueryRow(ctx, `
		update identity_user_passkeys
		set name = $3
		where id = $1 and user_id = $2
		returning `+passkeyColumns,
		passkeyID, userID, name,
	)
	rec, err := scanPasskey(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.PasskeyRecord{}, application.ErrPasskeyNotFound
	}
	return rec, err
}

func (repo *PasskeyRepository) Delete(ctx context.Context, userID, passkeyID int64) error {
	tag, err := repo.pool.Exec(ctx, `delete from identity_user_passkeys where id = $1 and user_id = $2`, passkeyID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return application.ErrPasskeyNotFound
	}
	return nil
}

type passkeyRegisterTx struct {
	tx pgx.Tx
}

func (store passkeyRegisterTx) Insert(ctx context.Context, record application.PasskeyRecord) (application.PasskeyRecord, error) {
	transportsJSON, err := json.Marshal(record.Transports)
	if err != nil {
		return application.PasskeyRecord{}, err
	}
	if record.Transports == nil {
		transportsJSON = []byte("[]")
	}
	row := store.tx.QueryRow(ctx, `
		insert into identity_user_passkeys (
			user_id, credential_id, name, public_key, attestation_type, aaguid,
			sign_count, clone_warning, transports, backup_eligible, backup_state
		)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		returning `+passkeyColumns,
		record.UserID,
		record.CredentialID,
		record.Name,
		record.PublicKey,
		record.AttestationType,
		record.AAGUID,
		int64(record.SignCount),
		record.CloneWarning,
		transportsJSON,
		record.BackupEligible,
		record.BackupState,
	)
	saved, err := scanPasskey(row)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return application.PasskeyRecord{}, application.ErrPasskeyAlreadyRegistered
		}
		return application.PasskeyRecord{}, err
	}
	return saved, nil
}

type passkeyLoginTx struct {
	tx pgx.Tx
}

func (store passkeyLoginTx) FindUserByCredential(
	ctx context.Context,
	credentialID []byte,
	userHandle []byte,
) (*domain.User, []application.PasskeyRecord, error) {
	var userID int64
	err := store.tx.QueryRow(ctx, `select user_id from identity_user_passkeys where credential_id = $1`, credentialID).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, application.ErrInvalidPasskey
	}
	if err != nil {
		return nil, nil, err
	}
	if len(userHandle) > 0 {
		handleUserID, ok := domain.ParseWebAuthnUserHandle(userHandle)
		if !ok || handleUserID != userID {
			return nil, nil, application.ErrInvalidPasskey
		}
	}
	user, err := scanUser(store.tx.QueryRow(ctx, `select `+userColumns+` from identity_users where id = $1 for update`, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, application.ErrInvalidPasskey
	}
	if err != nil {
		return nil, nil, err
	}
	records, err := listPasskeys(ctx, store.tx, userID)
	if err != nil {
		return nil, nil, err
	}
	return user, records, nil
}

func (store passkeyLoginTx) UpdateCredentialUsage(
	ctx context.Context,
	credentialID []byte,
	signCount uint32,
	backupEligible, backupState, cloneWarning bool,
	usedAt time.Time,
) error {
	_, err := store.tx.Exec(ctx, `
		update identity_user_passkeys
		set sign_count = $2,
			backup_eligible = $3,
			backup_state = $4,
			clone_warning = $5,
			last_used_at = case when $5 then last_used_at else $6 end
		where credential_id = $1
	`, credentialID, int64(signCount), backupEligible, backupState, cloneWarning, usedAt)
	return err
}

func (store passkeyLoginTx) PutSession(ctx context.Context, userID int64, sessionID string) error {
	return (&SessionRepository{pool: store.tx}).Put(ctx, application.Session{ID: sessionID, UserID: userID})
}

const passkeyColumns = `
	id, user_id, credential_id, name, public_key, attestation_type, aaguid,
	sign_count, clone_warning, transports, backup_eligible, backup_state,
	created_at, last_used_at
`

type passkeyQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func listPasskeys(ctx context.Context, querier passkeyQuerier, userID int64) ([]application.PasskeyRecord, error) {
	rows, err := querier.Query(ctx, `select `+passkeyColumns+` from identity_user_passkeys where user_id = $1 order by created_at desc, id desc`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	records := make([]application.PasskeyRecord, 0)
	for rows.Next() {
		rec, err := scanPasskey(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	return records, rows.Err()
}

func scanPasskey(row pgx.Row) (application.PasskeyRecord, error) {
	var rec application.PasskeyRecord
	var signCount int64
	var transportsJSON []byte
	err := row.Scan(
		&rec.ID,
		&rec.UserID,
		&rec.CredentialID,
		&rec.Name,
		&rec.PublicKey,
		&rec.AttestationType,
		&rec.AAGUID,
		&signCount,
		&rec.CloneWarning,
		&transportsJSON,
		&rec.BackupEligible,
		&rec.BackupState,
		&rec.CreatedAt,
		&rec.LastUsedAt,
	)
	if err != nil {
		return application.PasskeyRecord{}, err
	}
	rec.SignCount = uint32(signCount)
	if len(transportsJSON) > 0 {
		_ = json.Unmarshal(transportsJSON, &rec.Transports)
	}
	if rec.Transports == nil {
		rec.Transports = []string{}
	}
	return rec, nil
}

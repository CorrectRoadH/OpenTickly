package application

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"opentoggl/backend/apps/backend/internal/identity/domain"

	"github.com/samber/lo"
)

var (
	ErrTwoFactorUnavailable     = errors.New("two-factor authentication is unavailable")
	ErrTwoFactorAlreadyEnabled  = errors.New("two-factor authentication is already enabled")
	ErrTwoFactorNotEnabled      = errors.New("two-factor authentication is not enabled")
	ErrTwoFactorSetupRequired   = errors.New("two-factor setup is required")
	ErrInvalidTwoFactorCode     = errors.New("invalid two-factor code")
	ErrTwoFactorExpired         = errors.New("two-factor challenge expired")
	ErrTwoFactorLoginRequired   = errors.New("sign in with your password and second factor")
	ErrTwoFactorUseAPIToken     = errors.New("use an API token for an account with two-factor authentication enabled")
	ErrInvalidTwoFactorPassword = errors.New("invalid password")
)

type TwoFactorChallenge struct {
	Token     string
	ExpiresAt time.Time
}

func (*TwoFactorChallenge) Error() string { return "two-factor authentication is required" }

func (*TwoFactorChallenge) Unwrap() error { return ErrTwoFactorLoginRequired }

type TwoFactorEnrollment struct {
	SecretCiphertext []byte
	EnabledAt        *time.Time
	LastUsedStep     *int64
}

type TwoFactorStatus struct {
	Available              bool
	EnabledAt              *time.Time
	RecoveryCodesRemaining int
}

type TwoFactorSetup struct {
	Secret string
	URI    string
}

type TwoFactorMethod string

const (
	TwoFactorTOTP         TwoFactorMethod = "totp"
	TwoFactorRecoveryCode TwoFactorMethod = "recovery_code"
	challengeTTL                          = 5 * time.Minute
)

type TwoFactorRepository interface {
	Status(context.Context, int64) (TwoFactorStatus, error)
	WithUser(context.Context, int64, func(*domain.User, TwoFactorTx) error) error
	WithChallenge(context.Context, string, func(*domain.User, TwoFactorTx) error) error
	DeleteChallengesByUserID(context.Context, int64) error
}

type TwoFactorTx interface {
	Enrollment(context.Context) (TwoFactorEnrollment, error)
	RequireSession(context.Context, string) error
	SavePending(context.Context, []byte) error
	Enable(context.Context, time.Time, int64, string) error
	Disable(context.Context) error
	ReplaceRecoveryCodes(context.Context, []string) error
	ConsumeRecoveryCode(context.Context, string, time.Time) (bool, error)
	CreateChallenge(context.Context, string, time.Time, time.Time) error
	RecordChallengeFailure(context.Context) error
	CompleteChallenge(context.Context, *int64) error
	CheckChallenge(context.Context, time.Time) error
	PutSession(context.Context, string) error
}

func (service *Service) TwoFactorStatus(ctx context.Context, userID int64) (TwoFactorStatus, error) {
	if service.twoFactor == nil {
		return TwoFactorStatus{}, nil
	}
	status, err := service.twoFactor.Status(ctx, userID)
	status.Available = service.totpBox != nil
	return status, err
}

func (service *Service) SetupTwoFactor(ctx context.Context, userID int64, sessionID, password string) (TwoFactorSetup, error) {
	if service.totpBox == nil {
		return TwoFactorSetup{}, ErrTwoFactorUnavailable
	}
	var setup TwoFactorSetup
	err := service.manageTwoFactor(ctx, userID, sessionID, func(user *domain.User, tx TwoFactorTx) error {
		if !user.MatchesPassword(password) {
			return ErrInvalidTwoFactorPassword
		}
		enrollment, err := tx.Enrollment(ctx)
		if err != nil {
			return err
		}
		if enrollment.EnabledAt != nil {
			return ErrTwoFactorAlreadyEnabled
		}
		key, err := domain.NewTOTPKey(user.Email())
		if err != nil {
			return err
		}
		setup = TwoFactorSetup{Secret: key.Secret(), URI: key.URL()}
		ciphertext, err := service.totpBox.Seal(userID, setup.Secret)
		if err != nil {
			return err
		}
		return tx.SavePending(ctx, ciphertext)
	})
	return setup, err
}

func (service *Service) EnableTwoFactor(ctx context.Context, userID int64, sessionID, code string) ([]string, error) {
	if service.totpBox == nil {
		return nil, ErrTwoFactorUnavailable
	}
	var codes []string
	err := service.manageTwoFactor(ctx, userID, sessionID, func(_ *domain.User, tx TwoFactorTx) error {
		enrollment, err := tx.Enrollment(ctx)
		if err != nil {
			return err
		}
		if enrollment.EnabledAt != nil {
			return ErrTwoFactorAlreadyEnabled
		}
		if enrollment.SecretCiphertext == nil {
			return ErrTwoFactorSetupRequired
		}
		now := service.now()
		step, err := service.verifyTOTP(userID, enrollment, code, now)
		if err != nil {
			return err
		}
		if err := tx.Enable(ctx, now, step, sessionID); err != nil {
			return err
		}
		codes = domain.NewRecoveryCodes()
		return tx.ReplaceRecoveryCodes(ctx, lo.Map(codes, func(code string, _ int) string { return domain.RecoveryCodeHash(code) }))
	})
	if err != nil {
		return nil, err
	}
	if err := service.revokeOAuthGrants(ctx, userID); err != nil {
		return nil, err
	}
	return codes, nil
}

func (service *Service) DisableTwoFactor(ctx context.Context, userID int64, sessionID, password string) error {
	err := service.manageTwoFactor(ctx, userID, sessionID, func(user *domain.User, tx TwoFactorTx) error {
		if !user.MatchesPassword(password) {
			return ErrInvalidTwoFactorPassword
		}
		return tx.Disable(ctx)
	})
	if err != nil {
		return err
	}
	return service.revokeOAuthGrants(ctx, userID)
}

func (service *Service) RegenerateTwoFactorRecoveryCodes(ctx context.Context, userID int64, sessionID, password string) ([]string, error) {
	var codes []string
	err := service.manageTwoFactor(ctx, userID, sessionID, func(user *domain.User, tx TwoFactorTx) error {
		if !user.MatchesPassword(password) {
			return ErrInvalidTwoFactorPassword
		}
		enrollment, err := tx.Enrollment(ctx)
		if err != nil {
			return err
		}
		if enrollment.EnabledAt == nil {
			return ErrTwoFactorNotEnabled
		}
		codes = domain.NewRecoveryCodes()
		return tx.ReplaceRecoveryCodes(ctx, lo.Map(codes, func(code string, _ int) string { return domain.RecoveryCodeHash(code) }))
	})
	if err != nil {
		return nil, err
	}
	return codes, nil
}

func (service *Service) manageTwoFactor(ctx context.Context, userID int64, sessionID string, manage func(*domain.User, TwoFactorTx) error) error {
	if service.twoFactor == nil {
		return ErrTwoFactorUnavailable
	}
	return service.twoFactor.WithUser(ctx, userID, func(user *domain.User, tx TwoFactorTx) error {
		if !user.CanAuthenticate() {
			return ErrSessionNotFound
		}
		if err := tx.RequireSession(ctx, sessionID); err != nil {
			return err
		}
		return manage(user, tx)
	})
}

func (service *Service) verifyTOTP(userID int64, enrollment TwoFactorEnrollment, code string, now time.Time) (int64, error) {
	if service.totpBox == nil {
		return 0, ErrTwoFactorUnavailable
	}
	secret, err := service.totpBox.Open(userID, enrollment.SecretCiphertext)
	if err != nil {
		return 0, fmt.Errorf("decrypt TOTP secret for user %d: %w", userID, err)
	}
	step, ok := domain.MatchTOTPStep(secret, code, now, enrollment.LastUsedStep)
	if !ok {
		return 0, ErrInvalidTwoFactorCode
	}
	return step, nil
}

func (service *Service) createTwoFactorChallenge(ctx context.Context, tx TwoFactorTx) (*TwoFactorChallenge, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	now := service.now()
	token := base64.RawURLEncoding.EncodeToString(random[:])
	expiresAt := now.Add(challengeTTL)
	if err := tx.CreateChallenge(ctx, sha256Hex(token), now, expiresAt); err != nil {
		return nil, err
	}
	return &TwoFactorChallenge{Token: token, ExpiresAt: expiresAt}, nil
}

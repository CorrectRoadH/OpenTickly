package application

import (
	"context"
	"errors"

	"opentoggl/backend/apps/backend/internal/identity/domain"

	"github.com/samber/lo"
)

// finishLocalAuthentication serializes password account login with enrollment.
func (service *Service) finishLocalAuthentication(ctx context.Context, user *domain.User, credentials *domain.BasicCredentials) (AuthenticatedSession, error) {
	if service.twoFactor == nil {
		return service.issueSession(ctx, user)
	}
	var auth AuthenticatedSession
	var challenge *TwoFactorChallenge
	err := service.twoFactor.WithUser(ctx, user.ID(), func(locked *domain.User, tx TwoFactorTx) error {
		if credentials != nil {
			if err := locked.AuthenticateBasic(*credentials); err != nil {
				return err
			}
		} else if !locked.CanAuthenticate() {
			return locked.AuthenticateBasic(domain.BasicCredentials{})
		}
		enrollment, err := tx.Enrollment(ctx)
		if err != nil {
			return err
		}
		if enrollment.EnabledAt != nil {
			if credentials == nil {
				return ErrTwoFactorLoginRequired
			}
			challenge, err = service.createTwoFactorChallenge(ctx, tx)
			return err
		}
		auth, err = service.putTwoFactorSession(ctx, tx, locked, false)
		return err
	})
	if err != nil {
		return AuthenticatedSession{}, err
	}
	if challenge != nil {
		return AuthenticatedSession{}, challenge
	}
	return auth, nil
}

func (service *Service) CompleteTwoFactorLogin(ctx context.Context, token string, method TwoFactorMethod, code string) (AuthenticatedSession, error) {
	if service.twoFactor == nil {
		return AuthenticatedSession{}, ErrTwoFactorExpired
	}
	var auth AuthenticatedSession
	var failed bool
	err := service.twoFactor.WithChallenge(ctx, sha256Hex(token), func(user *domain.User, tx TwoFactorTx) error {
		now := service.now()
		if err := tx.CheckChallenge(ctx, now); err != nil {
			return err
		}
		enrollment, err := tx.Enrollment(ctx)
		if err != nil {
			return err
		}
		if !user.CanAuthenticate() || enrollment.EnabledAt == nil {
			return ErrTwoFactorExpired
		}
		var step *int64
		switch method {
		case TwoFactorTOTP:
			matched, verifyErr := service.verifyTOTP(user.ID(), enrollment, code, now)
			if verifyErr == nil {
				step = lo.ToPtr(matched)
			}
			err = verifyErr
		case TwoFactorRecoveryCode:
			var used bool
			used, err = tx.ConsumeRecoveryCode(ctx, domain.RecoveryCodeHash(code), now)
			if err == nil && !used {
				err = ErrInvalidTwoFactorCode
			}
		default:
			err = ErrInvalidTwoFactorCode
		}
		if errors.Is(err, ErrInvalidTwoFactorCode) {
			failed = true
			return tx.RecordChallengeFailure(ctx)
		}
		if err != nil {
			return err
		}
		if err := tx.CompleteChallenge(ctx, step); err != nil {
			return err
		}
		auth, err = service.putTwoFactorSession(ctx, tx, user, true)
		return err
	})
	if err != nil {
		return AuthenticatedSession{}, err
	}
	if failed {
		return AuthenticatedSession{}, ErrInvalidTwoFactorCode
	}
	return auth, nil
}

func (service *Service) putTwoFactorSession(ctx context.Context, tx TwoFactorTx, user *domain.User, enabled bool) (AuthenticatedSession, error) {
	sessionID, err := service.ids.NextSessionID()
	if err != nil {
		return AuthenticatedSession{}, err
	}
	if err := tx.PutSession(ctx, sessionID); err != nil {
		return AuthenticatedSession{}, err
	}
	snapshot := snapshotFromUser(user)
	snapshot.TwoFactorEnabled = enabled
	return AuthenticatedSession{SessionID: sessionID, User: snapshot}, nil
}

func (service *Service) snapshotWithTwoFactor(ctx context.Context, user *domain.User) (UserSnapshot, error) {
	status, err := service.TwoFactorStatus(ctx, user.ID())
	if err != nil {
		return UserSnapshot{}, err
	}
	snapshot := snapshotFromUser(user)
	snapshot.TwoFactorEnabled = status.EnabledAt != nil
	return snapshot, nil
}

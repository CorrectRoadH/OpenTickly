package application

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"opentoggl/backend/apps/backend/internal/identity/domain"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/samber/lo"
)

const (
	passkeyChallengeTTL = 5 * time.Minute
	maxPasskeysPerUser  = 20
	webAuthnRPName      = "OpenTickly"
)

var (
	ErrPasskeysUnavailable      = errors.New("passkeys are unavailable until the instance site URL is configured")
	ErrPasskeyNotFound          = errors.New("passkey not found")
	ErrPasskeyLimitReached      = errors.New("maximum number of passkeys reached")
	ErrPasskeyChallengeExpired  = errors.New("passkey verification expired")
	ErrInvalidPasskey           = errors.New("passkey verification failed")
	ErrPasskeyCloned            = errors.New("passkey sign counter anomaly detected")
	ErrPasskeyAlreadyRegistered = errors.New("passkey is already registered")
)

type SiteURLReader interface {
	ReadSiteURL(ctx context.Context) string
}

type PasskeyRecord struct {
	ID              int64
	UserID          int64
	CredentialID    []byte
	Name            string
	PublicKey       []byte
	AttestationType string
	AAGUID          []byte
	SignCount       uint32
	CloneWarning    bool
	Transports      []string
	BackupEligible  bool
	BackupState     bool
	CreatedAt       time.Time
	LastUsedAt      *time.Time
}

type PasskeySummary struct {
	ID             int64
	Name           string
	CreatedAt      time.Time
	LastUsedAt     *time.Time
	BackupEligible bool
	BackupState    bool
	Transports     []string
}

type PasskeyChallenge struct {
	TokenHash   string
	Purpose     string
	UserID      *int64
	SessionData []byte
	ExpiresAt   time.Time
	CreatedAt   time.Time
}

type PasskeyBeginResult struct {
	ChallengeToken string
	OptionsRaw     json.RawMessage
}

type PasskeyRegisterTx interface {
	Insert(ctx context.Context, record PasskeyRecord) (PasskeyRecord, error)
}

type PasskeyLoginTx interface {
	FindUserByCredential(ctx context.Context, credentialID []byte, userHandle []byte) (*domain.User, []PasskeyRecord, error)
	UpdateCredentialUsage(ctx context.Context, credentialID []byte, signCount uint32, backupEligible, backupState, cloneWarning bool, usedAt time.Time) error
	PutSession(ctx context.Context, userID int64, sessionID string) error
}

type PasskeyRepository interface {
	ListByUserID(ctx context.Context, userID int64) ([]PasskeyRecord, error)
	CreateChallenge(ctx context.Context, challenge PasskeyChallenge) error
	DeleteChallengesByUserID(ctx context.Context, userID int64) error
	WithRegisterChallenge(ctx context.Context, userID int64, tokenHash string, now time.Time, run func(*domain.User, []PasskeyRecord, []byte, PasskeyRegisterTx) error) error
	WithLoginChallenge(ctx context.Context, tokenHash string, now time.Time, run func([]byte, PasskeyLoginTx) error) error
	Rename(ctx context.Context, userID, passkeyID int64, name string) (PasskeyRecord, error)
	Delete(ctx context.Context, userID, passkeyID int64) error
}

func (service *Service) PasskeysAvailable(ctx context.Context) bool {
	_, err := service.webAuthnForSite(ctx)
	return err == nil
}

func (service *Service) ListPasskeys(ctx context.Context, userID int64) (bool, []PasskeySummary, error) {
	available := service.PasskeysAvailable(ctx)
	if service.passkeys == nil {
		return false, []PasskeySummary{}, nil
	}
	records, err := service.passkeys.ListByUserID(ctx, userID)
	if err != nil {
		return false, nil, err
	}
	summaries := make([]PasskeySummary, 0, len(records))
	for _, rec := range records {
		summaries = append(summaries, passkeySummaryFromRecord(rec))
	}
	return available, summaries, nil
}

func (service *Service) BeginPasskeyRegistration(ctx context.Context, userID int64) (PasskeyBeginResult, error) {
	wa, err := service.webAuthnForSite(ctx)
	if err != nil {
		return PasskeyBeginResult{}, err
	}
	user, err := service.users.ByID(ctx, userID)
	if err != nil {
		return PasskeyBeginResult{}, err
	}
	if !user.CanAuthenticate() {
		return PasskeyBeginResult{}, ErrSessionNotFound
	}
	existing, err := service.passkeys.ListByUserID(ctx, userID)
	if err != nil {
		return PasskeyBeginResult{}, err
	}
	if len(existing) >= maxPasskeysPerUser {
		return PasskeyBeginResult{}, ErrPasskeyLimitReached
	}

	waUser := newWebAuthnUser(user, existing)
	exclusions := make([]protocol.CredentialDescriptor, 0, len(existing))
	for _, rec := range existing {
		cred := recordToWebAuthnCredential(rec)
		exclusions = append(exclusions, cred.Descriptor())
	}
	creation, sessionData, err := wa.BeginRegistration(
		waUser,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: lo.ToPtr(true),
			UserVerification:   protocol.VerificationRequired,
		}),
		webauthn.WithExclusions(exclusions),
	)
	if err != nil {
		return PasskeyBeginResult{}, fmt.Errorf("begin passkey registration: %w", err)
	}
	return service.storePasskeyChallenge(ctx, "register", &userID, creation, sessionData)
}

func (service *Service) FinishPasskeyRegistration(
	ctx context.Context,
	userID int64,
	challengeToken string,
	rawName string,
	rawCredential []byte,
) (PasskeySummary, error) {
	wa, err := service.webAuthnForSite(ctx)
	if err != nil {
		return PasskeySummary{}, err
	}
	name, err := domain.NormalizePasskeyName(rawName, true)
	if err != nil {
		return PasskeySummary{}, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(rawCredential)
	if err != nil {
		return PasskeySummary{}, ErrInvalidPasskey
	}
	var saved PasskeyRecord
	now := service.now()
	err = service.passkeys.WithRegisterChallenge(ctx, userID, sha256Hex(challengeToken), now, func(user *domain.User, existing []PasskeyRecord, sessionJSON []byte, tx PasskeyRegisterTx) error {
		if !user.CanAuthenticate() {
			return ErrSessionNotFound
		}
		if len(existing) >= maxPasskeysPerUser {
			return ErrPasskeyLimitReached
		}
		var sessionData webauthn.SessionData
		if err := json.Unmarshal(sessionJSON, &sessionData); err != nil {
			return ErrPasskeyChallengeExpired
		}
		cred, err := wa.CreateCredential(newWebAuthnUser(user, existing), sessionData, parsed)
		if err != nil {
			return ErrInvalidPasskey
		}
		transports := make([]string, 0, len(cred.Transport))
		for _, t := range cred.Transport {
			transports = append(transports, string(t))
		}
		saved, err = tx.Insert(ctx, PasskeyRecord{
			UserID:          user.ID(),
			CredentialID:    cred.ID,
			Name:            name,
			PublicKey:       cred.PublicKey,
			AttestationType: cred.AttestationType,
			AAGUID:          cred.Authenticator.AAGUID,
			SignCount:       cred.Authenticator.SignCount,
			CloneWarning:    cred.Authenticator.CloneWarning,
			Transports:      transports,
			BackupEligible:  cred.Flags.BackupEligible,
			BackupState:     cred.Flags.BackupState,
		})
		return err
	})
	if err != nil {
		return PasskeySummary{}, err
	}
	return passkeySummaryFromRecord(saved), nil
}

func (service *Service) RenamePasskey(ctx context.Context, userID, passkeyID int64, rawName string) (PasskeySummary, error) {
	if service.passkeys == nil {
		return PasskeySummary{}, ErrPasskeysUnavailable
	}
	name, err := domain.NormalizePasskeyName(rawName, false)
	if err != nil {
		return PasskeySummary{}, err
	}
	record, err := service.passkeys.Rename(ctx, userID, passkeyID, name)
	if err != nil {
		return PasskeySummary{}, err
	}
	return passkeySummaryFromRecord(record), nil
}

func (service *Service) DeletePasskey(ctx context.Context, userID, passkeyID int64) error {
	if service.passkeys == nil {
		return ErrPasskeysUnavailable
	}
	return service.passkeys.Delete(ctx, userID, passkeyID)
}

func (service *Service) BeginPasskeyLogin(ctx context.Context) (PasskeyBeginResult, error) {
	wa, err := service.webAuthnForSite(ctx)
	if err != nil {
		return PasskeyBeginResult{}, err
	}
	assertion, sessionData, err := wa.BeginDiscoverableLogin(
		webauthn.WithUserVerification(protocol.VerificationRequired),
	)
	if err != nil {
		return PasskeyBeginResult{}, fmt.Errorf("begin passkey login: %w", err)
	}
	return service.storePasskeyChallenge(ctx, "login", nil, assertion, sessionData)
}

func (service *Service) FinishPasskeyLogin(
	ctx context.Context,
	challengeToken string,
	rawCredential []byte,
) (AuthenticatedSession, error) {
	wa, err := service.webAuthnForSite(ctx)
	if err != nil {
		return AuthenticatedSession{}, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(rawCredential)
	if err != nil {
		return AuthenticatedSession{}, ErrInvalidPasskey
	}
	var auth AuthenticatedSession
	var cloned bool
	now := service.now()
	err = service.passkeys.WithLoginChallenge(ctx, sha256Hex(challengeToken), now, func(sessionJSON []byte, tx PasskeyLoginTx) error {
		var sessionData webauthn.SessionData
		if err := json.Unmarshal(sessionJSON, &sessionData); err != nil {
			return ErrPasskeyChallengeExpired
		}
		var resolvedUser *domain.User
		handler := func(rawID, userHandle []byte) (webauthn.User, error) {
			u, recs, lookupErr := tx.FindUserByCredential(ctx, rawID, userHandle)
			if lookupErr != nil {
				return nil, lookupErr
			}
			resolvedUser = u
			return newWebAuthnUser(u, recs), nil
		}
		_, cred, err := wa.ValidatePasskeyLogin(handler, sessionData, parsed)
		if err != nil || resolvedUser == nil {
			return ErrInvalidPasskey
		}
		if !resolvedUser.CanAuthenticate() {
			return ErrInvalidPasskey
		}
		if cred.Authenticator.CloneWarning {
			if updateErr := tx.UpdateCredentialUsage(ctx, cred.ID, cred.Authenticator.SignCount, cred.Flags.BackupEligible, cred.Flags.BackupState, true, now); updateErr != nil {
				return updateErr
			}
			cloned = true
			return nil
		}
		if err := tx.UpdateCredentialUsage(ctx, cred.ID, cred.Authenticator.SignCount, cred.Flags.BackupEligible, cred.Flags.BackupState, false, now); err != nil {
			return err
		}
		sessionID, err := service.ids.NextSessionID()
		if err != nil {
			return err
		}
		if err := tx.PutSession(ctx, resolvedUser.ID(), sessionID); err != nil {
			return err
		}
		snapshot, err := service.snapshotWithTwoFactor(ctx, resolvedUser)
		if err != nil {
			return err
		}
		auth = AuthenticatedSession{SessionID: sessionID, User: snapshot}
		return nil
	})
	if err != nil {
		return AuthenticatedSession{}, err
	}
	if cloned {
		return AuthenticatedSession{}, ErrPasskeyCloned
	}
	return auth, nil
}

func (service *Service) webAuthnForSite(ctx context.Context) (*webauthn.WebAuthn, error) {
	if service.passkeys == nil || service.siteURL == nil {
		return nil, ErrPasskeysUnavailable
	}
	rpID, rpOrigin, ok := domain.ParseWebAuthnRP(service.siteURL.ReadSiteURL(ctx))
	if !ok {
		return nil, ErrPasskeysUnavailable
	}
	wa, err := webauthn.New(&webauthn.Config{
		RPDisplayName: webAuthnRPName,
		RPID:          rpID,
		RPOrigins:     []string{rpOrigin},
	})
	if err != nil {
		return nil, ErrPasskeysUnavailable
	}
	return wa, nil
}

func (service *Service) storePasskeyChallenge(
	ctx context.Context,
	purpose string,
	userID *int64,
	options any,
	sessionData *webauthn.SessionData,
) (PasskeyBeginResult, error) {
	optionsJSON, err := json.Marshal(options)
	if err != nil {
		return PasskeyBeginResult{}, fmt.Errorf("marshal passkey options: %w", err)
	}
	sessionJSON, err := json.Marshal(sessionData)
	if err != nil {
		return PasskeyBeginResult{}, fmt.Errorf("marshal passkey session: %w", err)
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return PasskeyBeginResult{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(random[:])
	now := service.now()
	if err := service.passkeys.CreateChallenge(ctx, PasskeyChallenge{
		TokenHash:   sha256Hex(token),
		Purpose:     purpose,
		UserID:      userID,
		SessionData: sessionJSON,
		ExpiresAt:   now.Add(passkeyChallengeTTL),
		CreatedAt:   now,
	}); err != nil {
		return PasskeyBeginResult{}, err
	}
	return PasskeyBeginResult{ChallengeToken: token, OptionsRaw: optionsJSON}, nil
}

type webAuthnUser struct {
	user        *domain.User
	credentials []webauthn.Credential
}

func newWebAuthnUser(user *domain.User, records []PasskeyRecord) webAuthnUser {
	creds := make([]webauthn.Credential, 0, len(records))
	for _, rec := range records {
		creds = append(creds, recordToWebAuthnCredential(rec))
	}
	return webAuthnUser{user: user, credentials: creds}
}

func (u webAuthnUser) WebAuthnID() []byte                         { return domain.WebAuthnUserHandle(u.user.ID()) }
func (u webAuthnUser) WebAuthnName() string                       { return u.user.Email() }
func (u webAuthnUser) WebAuthnDisplayName() string                { return lo.CoalesceOrEmpty(u.user.FullName(), u.user.Email()) }
func (u webAuthnUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

func recordToWebAuthnCredential(rec PasskeyRecord) webauthn.Credential {
	transports := make([]protocol.AuthenticatorTransport, 0, len(rec.Transports))
	for _, t := range rec.Transports {
		transports = append(transports, protocol.AuthenticatorTransport(t))
	}
	return webauthn.Credential{
		ID:              rec.CredentialID,
		PublicKey:       rec.PublicKey,
		AttestationType: rec.AttestationType,
		Transport:       transports,
		Flags: webauthn.CredentialFlags{
			UserPresent:    true,
			UserVerified:   true,
			BackupEligible: rec.BackupEligible,
			BackupState:    rec.BackupState,
		},
		Authenticator: webauthn.Authenticator{
			AAGUID:       rec.AAGUID,
			SignCount:    rec.SignCount,
			CloneWarning: rec.CloneWarning,
		},
	}
}

func passkeySummaryFromRecord(rec PasskeyRecord) PasskeySummary {
	transports := rec.Transports
	if transports == nil {
		transports = []string{}
	}
	return PasskeySummary{
		ID:             rec.ID,
		Name:           rec.Name,
		CreatedAt:      rec.CreatedAt,
		LastUsedAt:     rec.LastUsedAt,
		BackupEligible: rec.BackupEligible,
		BackupState:    rec.BackupState,
		Transports:     transports,
	}
}

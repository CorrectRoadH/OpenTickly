package domain

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

const totpPeriod = 30

type TOTPSecretBox struct {
	aead cipher.AEAD
}

func NewTOTPSecretBox(encoded string) (*TOTPSecretBox, error) {
	if encoded == "" {
		return nil, nil
	}
	key, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(key) != 32 || base64.StdEncoding.EncodeToString(key) != encoded {
		return nil, errors.New("OPENTOGGL_TOTP_ENCRYPTION_KEY must be standard base64 encoding of 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &TOTPSecretBox{aead: aead}, nil
}

func (box *TOTPSecretBox) Seal(userID int64, secret string) ([]byte, error) {
	nonce := make([]byte, box.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return box.aead.Seal(nonce, nonce, []byte(secret), []byte(strconv.FormatInt(userID, 10))), nil
}

func (box *TOTPSecretBox) Open(userID int64, ciphertext []byte) (string, error) {
	n := box.aead.NonceSize()
	if len(ciphertext) < n {
		return "", errors.New("invalid encrypted TOTP secret")
	}
	plaintext, err := box.aead.Open(nil, ciphertext[:n], ciphertext[n:], []byte(strconv.FormatInt(userID, 10)))
	return string(plaintext), err
}

func NewTOTPKey(email string) (*otp.Key, error) {
	return totp.Generate(totp.GenerateOpts{
		Issuer: "OpenTickly", AccountName: email, Period: totpPeriod,
		SecretSize: 20, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
	})
}

func MatchTOTPStep(secret, code string, now time.Time, lastUsed *int64) (int64, bool) {
	current := now.Unix() / totpPeriod
	options := totp.ValidateOpts{Period: totpPeriod, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1}
	for _, step := range [...]int64{current - 1, current, current + 1} {
		if lastUsed != nil && step <= *lastUsed {
			continue
		}
		if valid, _ := totp.ValidateCustom(code, secret, time.Unix(step*totpPeriod, 0), options); valid {
			return step, true
		}
	}
	return 0, false
}

const recoveryAlphabet = "0123456789abcdefghjkmnpqrstvwxyz"

func NewRecoveryCodes() []string {
	codes := make([]string, 0, 10)
	seen := make(map[string]struct{}, 10)
	for len(codes) < cap(codes) {
		var random [10]byte
		// crypto/rand.Read fills the buffer or terminates the process.
		_, _ = rand.Read(random[:])
		for index, value := range random {
			random[index] = recoveryAlphabet[value&31]
		}
		code := string(random[:5]) + "-" + string(random[5:])
		if _, exists := seen[code]; !exists {
			codes = append(codes, code)
			seen[code] = struct{}{}
		}
	}
	return codes
}

func RecoveryCodeHash(code string) string {
	normalized := strings.Map(func(r rune) rune {
		if r == '-' || unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, code)
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

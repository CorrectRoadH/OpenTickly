// Package secretbox encrypts small secrets at rest with AES-256-GCM. The key
// comes from an operator-supplied environment variable; the context string is
// authenticated with the ciphertext so a value cannot be moved to another row.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
)

var ErrInvalidCiphertext = errors.New("secretbox: invalid ciphertext")

type Box struct {
	aead cipher.AEAD
}

// New builds a box from the standard base64 encoding of a 32-byte key. An empty
// key returns a nil box: the feature that needs it is not configured.
func New(envName, encoded string) (*Box, error) {
	if encoded == "" {
		return nil, nil
	}
	key, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(key) != 32 || base64.StdEncoding.EncodeToString(key) != encoded {
		return nil, fmt.Errorf("%s must be standard base64 encoding of 32 bytes", envName)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

func (box *Box) Seal(plaintext, context string) ([]byte, error) {
	nonce := make([]byte, box.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return box.aead.Seal(nonce, nonce, []byte(plaintext), []byte(context)), nil
}

func (box *Box) Open(ciphertext []byte, context string) (string, error) {
	n := box.aead.NonceSize()
	if len(ciphertext) < n {
		return "", ErrInvalidCiphertext
	}
	plaintext, err := box.aead.Open(nil, ciphertext[:n], ciphertext[n:], []byte(context))
	if err != nil {
		return "", ErrInvalidCiphertext
	}
	return string(plaintext), nil
}

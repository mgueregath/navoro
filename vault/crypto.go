// Package vault provides the same Argon2id + AES-256-GCM local vault scheme
// condui/ssh-gui uses for its connection vault (ported from
// ssh-gui/backend/account/crypto.go), so navoro's standalone connection
// store can be encrypted the same way without depending on ssh-gui.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/argon2"
)

const (
	argon2Memory      = 64 * 1024
	argon2Iterations  = 3
	argon2Parallelism = 4
	argon2KeyLen      = 32
	saltLen           = 16

	vaultTestPlaintext = "navoro-vault-ok"
)

// GenerateSalt returns 16 cryptographically random bytes.
func GenerateSalt() ([]byte, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return salt, nil
}

// DeriveKey derives a 32-byte AES key from password + salt using Argon2id.
func DeriveKey(password string, salt []byte) []byte {
	return argon2.IDKey(
		[]byte(password), salt,
		argon2Iterations, argon2Memory, argon2Parallelism, argon2KeyLen,
	)
}

// EncryptField encrypts plaintext with AES-256-GCM and returns a base64
// string in the format nonce:ciphertext (both base64, separated by ":").
func EncryptField(key []byte, plaintext string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nil, nonce, []byte(plaintext), nil)
	encoded := base64.StdEncoding.EncodeToString(nonce) + ":" + base64.StdEncoding.EncodeToString(ciphertext)
	return encoded, nil
}

// DecryptField decrypts a value produced by EncryptField.
func DecryptField(key []byte, encoded string) (string, error) {
	for i, c := range encoded {
		if c == ':' {
			nonceB64 := encoded[:i]
			ctB64 := encoded[i+1:]
			nonce, err := base64.StdEncoding.DecodeString(nonceB64)
			if err != nil {
				return "", fmt.Errorf("invalid nonce encoding: %w", err)
			}
			ciphertext, err := base64.StdEncoding.DecodeString(ctB64)
			if err != nil {
				return "", fmt.Errorf("invalid ciphertext encoding: %w", err)
			}
			block, err := aes.NewCipher(key)
			if err != nil {
				return "", err
			}
			gcm, err := cipher.NewGCM(block)
			if err != nil {
				return "", err
			}
			plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
			if err != nil {
				return "", errors.New("decryption failed: wrong password or corrupted data")
			}
			return string(plaintext), nil
		}
	}
	return "", errors.New("invalid encrypted field format")
}

// MakeVaultTest encrypts the test string to verify password correctness.
func MakeVaultTest(key []byte) (string, error) {
	return EncryptField(key, vaultTestPlaintext)
}

// VerifyVaultTest decrypts the test cipher and checks it matches the expected value.
func VerifyVaultTest(key []byte, testCipher string) bool {
	plaintext, err := DecryptField(key, testCipher)
	if err != nil {
		return false
	}
	return plaintext == vaultTestPlaintext
}

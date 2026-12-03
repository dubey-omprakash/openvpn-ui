// Package secret encrypts small secrets (the SMTP password) before they are written to the
// SQLite database, so that a copy of the database file alone does not reveal them.
//
// The key comes from the environment variable OPENVPN_UI_SECRET_KEY. Without the variable the
// functions leave values unchanged, so existing installations keep working; the UI then logs a
// warning. Values are stored as "enc:v1:" + base64(nonce || AES-256-GCM ciphertext).
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"os"
	"strings"
)

// EnvKey is the name of the environment variable that holds the encryption key.
const EnvKey = "OPENVPN_UI_SECRET_KEY"

const prefix = "enc:v1:"

// ErrNoKey is returned when a stored value is encrypted but no key is configured.
var ErrNoKey = errors.New("the value is encrypted but " + EnvKey + " is not set")

// ErrWrongKey is returned when decryption fails (wrong key or damaged value).
var ErrWrongKey = errors.New("cannot decrypt the value: wrong " + EnvKey + " or damaged data")

func key() []byte {
	v := os.Getenv(EnvKey)
	if v == "" {
		return nil
	}
	sum := sha256.Sum256([]byte(v))
	return sum[:]
}

// Enabled reports whether an encryption key is configured.
func Enabled() bool { return key() != nil }

// IsEncrypted reports whether s is a value written by Encrypt.
func IsEncrypted(s string) bool { return strings.HasPrefix(s, prefix) }

// Encrypt returns the encrypted form of plain. An empty value, an already encrypted value, or
// a missing key leaves the input unchanged.
func Encrypt(plain string) (string, error) {
	k := key()
	if plain == "" || IsEncrypted(plain) || k == nil {
		return plain, nil
	}
	gcm, err := newGCM(k)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return prefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt returns the plain text of a stored value. A value that is not encrypted (an older
// installation) is returned unchanged.
func Decrypt(stored string) (string, error) {
	if !IsEncrypted(stored) {
		return stored, nil
	}
	k := key()
	if k == nil {
		return "", ErrNoKey
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, prefix))
	if err != nil {
		return "", ErrWrongKey
	}
	gcm, err := newGCM(k)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", ErrWrongKey
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", ErrWrongKey
	}
	return string(plain), nil
}

func newGCM(k []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

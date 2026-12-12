// Package laravelcompat reads and writes data in the formats the Laravel version of the app
// stored in the shared SQLite database, so both versions can run against the same file.
package laravelcompat

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrDecrypt is returned for any payload that cannot be authenticated or decrypted. The cause is
// deliberately not exposed, as with Laravel's DecryptException.
var ErrDecrypt = errors.New("the payload is invalid")

// Encrypter reproduces Illuminate\Encryption\Encrypter with the AES-256-CBC cipher and
// encryptString/decryptString semantics (no PHP serialization).
type Encrypter struct {
	key      []byte
	previous [][]byte
}

// ParseKey decodes an APP_KEY value ("base64:..." or a raw 32-byte string).
func ParseKey(value string) ([]byte, error) {
	var key []byte
	if encoded, ok := strings.CutPrefix(value, "base64:"); ok {
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, fmt.Errorf("decode APP_KEY: %w", err)
		}
		key = decoded
	} else {
		key = []byte(value)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("APP_KEY must be 32 bytes for AES-256-CBC, got %d", len(key))
	}
	return key, nil
}

// NewEncrypter builds an encrypter from the current key and optional previous keys, which are
// only used to decrypt (Laravel's APP_PREVIOUS_KEYS).
func NewEncrypter(key []byte, previous ...[]byte) (*Encrypter, error) {
	if len(key) != 32 {
		return nil, errors.New("encryption key must be 32 bytes")
	}
	for _, k := range previous {
		if len(k) != 32 {
			return nil, errors.New("previous encryption keys must be 32 bytes")
		}
	}
	return &Encrypter{key: key, previous: previous}, nil
}

type payload struct {
	IV    string `json:"iv"`
	Value string `json:"value"`
	MAC   string `json:"mac"`
	Tag   string `json:"tag"`
}

// EncryptString encrypts plaintext into a payload Laravel's Crypt::decryptString accepts.
func (e *Encrypter) EncryptString(plaintext string) (string, error) {
	iv := make([]byte, aes.BlockSize)
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	block, err := aes.NewCipher(e.key)
	if err != nil {
		return "", err
	}
	padded := pkcs7Pad([]byte(plaintext), aes.BlockSize)
	ciphertext := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, padded)

	p := payload{
		IV:    base64.StdEncoding.EncodeToString(iv),
		Value: base64.StdEncoding.EncodeToString(ciphertext),
	}
	p.MAC = mac(e.key, p.IV, p.Value)

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(p); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(bytes.TrimRight(buf.Bytes(), "\n")), nil
}

// DecryptString decrypts a payload produced by Laravel's Crypt::encryptString (or by EncryptString).
func (e *Encrypter) DecryptString(encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", ErrDecrypt
	}
	var p payload
	if err := json.Unmarshal(raw, &p); err != nil || p.IV == "" || p.Value == "" || p.MAC == "" {
		return "", ErrDecrypt
	}
	iv, err := base64.StdEncoding.DecodeString(p.IV)
	if err != nil || len(iv) != aes.BlockSize {
		return "", ErrDecrypt
	}
	ciphertext, err := base64.StdEncoding.DecodeString(p.Value)
	if err != nil || len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return "", ErrDecrypt
	}

	for _, key := range append([][]byte{e.key}, e.previous...) {
		if !hmac.Equal([]byte(mac(key, p.IV, p.Value)), []byte(p.MAC)) {
			continue
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return "", ErrDecrypt
		}
		plain := make([]byte, len(ciphertext))
		cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain, ciphertext)
		unpadded, ok := pkcs7Unpad(plain, aes.BlockSize)
		if !ok {
			return "", ErrDecrypt
		}
		return string(unpadded), nil
	}
	return "", ErrDecrypt
}

func mac(key []byte, iv, value string) string {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(iv + value))
	return hex.EncodeToString(h.Sum(nil))
}

func pkcs7Pad(data []byte, size int) []byte {
	n := size - len(data)%size
	return append(data, bytes.Repeat([]byte{byte(n)}, n)...)
}

func pkcs7Unpad(data []byte, size int) ([]byte, bool) {
	if len(data) == 0 || len(data)%size != 0 {
		return nil, false
	}
	n := int(data[len(data)-1])
	if n == 0 || n > size || n > len(data) {
		return nil, false
	}
	for _, b := range data[len(data)-n:] {
		if int(b) != n {
			return nil, false
		}
	}
	return data[:len(data)-n], true
}

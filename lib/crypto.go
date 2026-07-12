// Package lib implements keyed steganography: encrypting a secret with a
// passphrase-derived key and hiding it inside the pixels of a carrier image.
package lib

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/hkdf"
)

// SaltSize is the size, in bytes, of the random salt used for key derivation.
const SaltSize = 16

// Argon2id parameters: RFC 9106's second recommended option (time=3,
// memory=64 MiB, threads=4), used when 2 GiB of memory isn't assumed
// available.
const (
	argon2Time    = 3
	argon2Memory  = 64 * 1024
	argon2Threads = 4
	argon2KeyLen  = 32
)

// paddingBlock is the size plaintext is padded to before encryption, so the
// ciphertext length doesn't directly reveal the secret's exact length.
const paddingBlock = 64

var (
	hkdfInfoEncKey  = []byte("hidden-v1-enc")
	hkdfInfoPermKey = []byte("hidden-v1-perm")
)

// ErrWrongSeed is returned when decryption fails, which happens both on a
// wrong passphrase and on a corrupted/tampered image.
var ErrWrongSeed = errors.New("wrong seed or corrupted image")

// GenerateSalt returns a fresh random salt for key derivation.
func GenerateSalt() ([]byte, error) {
	salt := make([]byte, SaltSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("generate salt: %w", err)
	}
	return salt, nil
}

// DeriveKeys expands a passphrase and salt into two independent 32-byte
// keys via Argon2id followed by HKDF: encKey for the AEAD that protects the
// secret, and permKey for the pixel-order permutation that hides where the
// secret lives in the carrier image. Keeping them independent means
// recovering one gives no advantage in recovering the other.
func DeriveKeys(passphrase string, salt []byte) (encKey, permKey []byte, err error) {
	if len(salt) != SaltSize {
		return nil, nil, fmt.Errorf("salt must be %d bytes", SaltSize)
	}
	masterKey := argon2.IDKey([]byte(passphrase), salt, argon2Time, argon2Memory, argon2Threads, argon2KeyLen)

	encKey = make([]byte, 32)
	if _, err = io.ReadFull(hkdf.New(sha256.New, masterKey, nil, hkdfInfoEncKey), encKey); err != nil {
		return nil, nil, fmt.Errorf("derive encryption key: %w", err)
	}
	permKey = make([]byte, 32)
	if _, err = io.ReadFull(hkdf.New(sha256.New, masterKey, nil, hkdfInfoPermKey), permKey); err != nil {
		return nil, nil, fmt.Errorf("derive permutation key: %w", err)
	}
	return encKey, permKey, nil
}

// Encrypt seals plaintext under encKey using XChaCha20-Poly1305. The
// 192-bit random nonce makes nonce collisions practically impossible even
// across many encryptions with the same key, unlike AES-GCM's 96-bit nonce.
func Encrypt(encKey, plaintext []byte) (nonce, ciphertext []byte, err error) {
	aead, err := chacha20poly1305.NewX(encKey)
	if err != nil {
		return nil, nil, fmt.Errorf("init aead: %w", err)
	}

	nonce = make([]byte, aead.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, nil, fmt.Errorf("generate nonce: %w", err)
	}

	ciphertext = aead.Seal(nil, nonce, pad(plaintext), nil)
	return nonce, ciphertext, nil
}

// Decrypt opens a ciphertext previously produced by Encrypt.
func Decrypt(encKey, nonce, ciphertext []byte) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(encKey)
	if err != nil {
		return nil, fmt.Errorf("init aead: %w", err)
	}
	if len(nonce) != aead.NonceSize() {
		return nil, ErrWrongSeed
	}

	padded, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, ErrWrongSeed
	}

	plaintext, err := unpad(padded)
	if err != nil {
		return nil, ErrWrongSeed
	}
	return plaintext, nil
}

// pad right-pads data with its padding length (1..paddingBlock, PKCS#7
// style) up to the next paddingBlock boundary.
func pad(data []byte) []byte {
	padLen := paddingBlock - (len(data) % paddingBlock)
	padded := make([]byte, len(data)+padLen)
	copy(padded, data)
	for i := len(data); i < len(padded); i++ {
		padded[i] = byte(padLen)
	}
	return padded
}

func unpad(data []byte) ([]byte, error) {
	if len(data) == 0 || len(data)%paddingBlock != 0 {
		return nil, errors.New("invalid padding")
	}
	padLen := int(data[len(data)-1])
	if padLen == 0 || padLen > paddingBlock || padLen > len(data) {
		return nil, errors.New("invalid padding")
	}
	for _, b := range data[len(data)-padLen:] {
		if int(b) != padLen {
			return nil, errors.New("invalid padding")
		}
	}
	return data[:len(data)-padLen], nil
}

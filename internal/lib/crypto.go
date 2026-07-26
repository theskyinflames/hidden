// Package lib implements keyed steganography: encrypting a secret with a
// passphrase-derived key and hiding it inside the pixels of a carrier image.
package lib

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"runtime"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/hkdf"
)

// SaltSize is the size, in bytes, of the random salt used for key derivation.
const SaltSize = 16

// Default Argon2id parameters. Derivation here is one-shot and interactive,
// so there's a generous latency budget: 256 MiB is well above RFC 9106's
// memory-constrained profile (64 MiB), raising brute-force resistance for a
// high-value secret while still finishing in roughly a second on modern
// hardware. These are only defaults — hide can override them (see the
// -argon-* flags), and the exact params are persisted in the image header
// (see Header) so changing them here never makes an existing image
// undecodable.
const (
	argon2Time    = 3
	argon2Memory  = 256 * 1024 // KiB (256 MiB)
	argon2Threads = 4
	argon2KeyLen  = 32
)

// Minimum key-derivation parameters. Below these Argon2id is either
// unacceptably weak or outright invalid (it requires memory >= 8*threads
// KiB), so DeriveKeys rejects them.
const (
	minArgon2Time   = 1
	minArgon2KeyLen = 16
)

// KDFID identifies which key-derivation function produced an image's keys, so
// the scheme can evolve without silently breaking old images.
type KDFID uint8

// KDFArgon2id is the only KDF this version supports.
const KDFArgon2id KDFID = 1

// KDFParams captures the key-derivation parameters needed to reproduce the
// keys for an image. They are stored in the image header (see Header), so a
// future change to DefaultKDFParams doesn't make previously created images
// undecodable — reveal derives keys with the params the image was made with.
type KDFParams struct {
	Time    uint32 // Argon2 passes
	Memory  uint32 // Argon2 memory in KiB
	Threads uint8  // Argon2 lanes
	KeyLen  uint32 // derived key length in bytes
}

// DefaultKDFParams returns the current default Argon2id parameters.
func DefaultKDFParams() KDFParams {
	return KDFParams{
		Time:    argon2Time,
		Memory:  argon2Memory,
		Threads: argon2Threads,
		KeyLen:  argon2KeyLen,
	}
}

// Validate reports whether the params are usable by Argon2id. It enforces the
// library's own requirement that memory be at least 8*threads KiB, plus floors
// on time and key length, so callers get a clear error instead of a panic or a
// silently weakened key.
func (p KDFParams) Validate() error {
	switch {
	case p.Time < minArgon2Time:
		return fmt.Errorf("argon2 time must be >= %d, got %d", minArgon2Time, p.Time)
	case p.Threads < 1:
		return fmt.Errorf("argon2 threads must be >= 1, got %d", p.Threads)
	case p.Memory < 8*uint32(p.Threads):
		return fmt.Errorf("argon2 memory must be >= 8*threads (%d KiB), got %d KiB", 8*uint32(p.Threads), p.Memory)
	case p.KeyLen < minArgon2KeyLen:
		return fmt.Errorf("argon2 key length must be >= %d, got %d", minArgon2KeyLen, p.KeyLen)
	default:
		return nil
	}
}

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

// Wipe zeroes b in place. Callers should Wipe sensitive material — the
// passphrase, derived keys, and the plaintext secret — as soon as they are
// done with it, to shrink the window in which it can leak to swap, a core
// dump, or a /proc read.
//
// This is best-effort, and Go bounds how good it can be: the garbage collector
// may already have copied the bytes elsewhere on the heap (Go values can
// move), immutable strings can't be wiped at all (so keep secrets in []byte
// and never convert them to string), and the language has no volatile write,
// so in principle a future compiler could elide the zeroing of a slice that is
// never read again. The runtime.KeepAlive below and Go's current lack of such
// dead-store elimination make that unlikely today, but it is not guaranteed.
func Wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
	runtime.KeepAlive(b)
}

// GenerateSalt returns a fresh random salt for key derivation.
func GenerateSalt() ([]byte, error) {
	salt := make([]byte, SaltSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("generate salt: %w", err)
	}
	return salt, nil
}

// DeriveKeys expands a passphrase and salt into two independent 32-byte
// keys via Argon2id (with the given params) followed by HKDF: encKey for the
// AEAD that protects the secret, and permKey for the pixel-order permutation
// that hides where the secret lives in the carrier image. Keeping them
// independent means recovering one gives no advantage in recovering the other.
//
// The same params must be used to derive keys for reveal as were used for
// hide; they are persisted in the image header for exactly this reason.
//
// passphrase is []byte (not string) so the caller can Wipe it; DeriveKeys does
// not wipe the caller's passphrase or salt, but does wipe its own internal
// master key. The returned encKey and permKey are the caller's to Wipe.
func DeriveKeys(passphrase, salt []byte, p KDFParams) (encKey, permKey []byte, err error) {
	if len(salt) != SaltSize {
		return nil, nil, fmt.Errorf("salt must be %d bytes", SaltSize)
	}
	if err := p.Validate(); err != nil {
		return nil, nil, fmt.Errorf("kdf params: %w", err)
	}
	masterKey := argon2.IDKey(passphrase, salt, p.Time, p.Memory, p.Threads, p.KeyLen)
	defer Wipe(masterKey)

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
//
// associatedData is authenticated but not encrypted: pass the image's header
// and salt (see AssociatedData) so tampering with the stored format version or
// KDF params surfaces as an authentication failure on Decrypt. Decrypt must be
// given byte-identical associatedData.
func Encrypt(encKey, plaintext, associatedData []byte) (nonce, ciphertext []byte, err error) {
	aead, err := chacha20poly1305.NewX(encKey)
	if err != nil {
		return nil, nil, fmt.Errorf("init aead: %w", err)
	}

	nonce = make([]byte, aead.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, nil, fmt.Errorf("generate nonce: %w", err)
	}

	// pad copies the plaintext into a padded buffer; wipe that copy once it's
	// sealed so the secret doesn't linger in a second heap allocation.
	padded := pad(plaintext)
	defer Wipe(padded)
	ciphertext = aead.Seal(nil, nonce, padded, associatedData)
	return nonce, ciphertext, nil
}

// Decrypt opens a ciphertext previously produced by Encrypt. associatedData
// must be byte-identical to what Encrypt was given, or authentication fails
// with ErrWrongSeed — the same error as a wrong key or corrupted ciphertext,
// so a tampered header, wrong seed, and bit-rot are indistinguishable to an
// attacker.
func Decrypt(encKey, nonce, ciphertext, associatedData []byte) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(encKey)
	if err != nil {
		return nil, fmt.Errorf("init aead: %w", err)
	}
	if len(nonce) != aead.NonceSize() {
		return nil, ErrWrongSeed
	}

	padded, err := aead.Open(nil, nonce, ciphertext, associatedData)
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

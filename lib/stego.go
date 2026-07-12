package lib

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"

	"golang.org/x/crypto/chacha20"
	"golang.org/x/crypto/chacha20poly1305"
)

const (
	// channelsPerPixel is the number of color channels used to carry data.
	// Alpha is left untouched so transparency is never affected.
	channelsPerPixel = 3

	lengthFieldSize = 4 // bytes; uint32 BE ciphertext length
	nonceFieldSize  = chacha20poly1305.NonceSizeX
)

// ErrCapacity is returned when the carrier image is too small to hold the
// secret.
var ErrCapacity = errors.New("carrier image is too small for this secret")

// Capacity returns the maximum ciphertext size, in bytes, that Embed can
// hide inside img given its dimensions.
func Capacity(img *image.NRGBA) int {
	b := img.Bounds()
	totalSlots := b.Dx() * b.Dy() * channelsPerPixel
	reservedBits := SaltSize*8 + (lengthFieldSize+nonceFieldSize)*8
	availBits := totalSlots - reservedBits
	if availBits <= 0 {
		return 0
	}
	return availBits / 8
}

// Embed writes salt at a fixed, seed-independent location and the
// (length‖nonce‖ciphertext) payload at a permKey-derived pseudo-random
// location. Without permKey, an observer can tell an image came from this
// tool (the salt is always in the same spot) but not where the secret
// itself is scattered.
func Embed(img *image.NRGBA, salt, permKey, nonce, ciphertext []byte) error {
	if len(salt) != SaltSize {
		return fmt.Errorf("salt must be %d bytes", SaltSize)
	}
	if len(nonce) != nonceFieldSize {
		return fmt.Errorf("nonce must be %d bytes", nonceFieldSize)
	}
	if len(ciphertext) > Capacity(img) {
		return ErrCapacity
	}

	embedSequential(img.Pix, salt)

	totalSlots := img.Bounds().Dx() * img.Bounds().Dy() * channelsPerPixel
	stream, err := newSlotStream(permKey, totalSlots, SaltSize*8)
	if err != nil {
		return err
	}

	lengthBytes := make([]byte, lengthFieldSize)
	binary.BigEndian.PutUint32(lengthBytes, uint32(len(ciphertext)))

	for _, chunk := range [][]byte{lengthBytes, nonce, ciphertext} {
		if err := embedPermuted(img.Pix, stream, chunk); err != nil {
			return err
		}
	}
	return nil
}

// ExtractSalt reads the salt from its fixed location. It requires no key,
// since the salt itself is not secret.
func ExtractSalt(img *image.NRGBA) []byte {
	return extractSequential(img.Pix, SaltSize)
}

// ExtractPayload reads the nonce and ciphertext hidden at the permKey-derived
// location. permKey must come from DeriveKeys using the salt ExtractSalt
// returned.
func ExtractPayload(img *image.NRGBA, permKey []byte) (nonce, ciphertext []byte, err error) {
	b := img.Bounds()
	totalSlots := b.Dx() * b.Dy() * channelsPerPixel
	stream, err := newSlotStream(permKey, totalSlots, SaltSize*8)
	if err != nil {
		return nil, nil, err
	}

	lengthBytes, err := extractPermuted(img.Pix, stream, lengthFieldSize)
	if err != nil {
		return nil, nil, ErrWrongSeed
	}
	length := binary.BigEndian.Uint32(lengthBytes)
	if length == 0 || int(length) > Capacity(img) {
		return nil, nil, ErrWrongSeed
	}

	nonce, err = extractPermuted(img.Pix, stream, nonceFieldSize)
	if err != nil {
		return nil, nil, ErrWrongSeed
	}
	ciphertext, err = extractPermuted(img.Pix, stream, int(length))
	if err != nil {
		return nil, nil, ErrWrongSeed
	}
	return nonce, ciphertext, nil
}

// slotOffset maps a bit-slot index to its byte offset in an NRGBA Pix
// buffer (4 bytes/pixel: R, G, B, A), skipping the alpha channel.
func slotOffset(slot int) int {
	return slot/channelsPerPixel*4 + slot%channelsPerPixel
}

func embedSequential(pix, data []byte) {
	slot := 0
	for _, bt := range data {
		for i := 7; i >= 0; i-- {
			bit := (bt >> uint(i)) & 1
			off := slotOffset(slot)
			pix[off] = pix[off]&^1 | bit
			slot++
		}
	}
}

func extractSequential(pix []byte, n int) []byte {
	out := make([]byte, n)
	slot := 0
	for i := range out {
		var bt byte
		for range 8 {
			off := slotOffset(slot)
			bt = bt<<1 | pix[off]&1
			slot++
		}
		out[i] = bt
	}
	return out
}

func embedPermuted(pix []byte, stream *slotStream, data []byte) error {
	for _, bt := range data {
		for i := 7; i >= 0; i-- {
			bit := (bt >> uint(i)) & 1
			slot, err := stream.next()
			if err != nil {
				return err
			}
			off := slotOffset(slot)
			pix[off] = pix[off]&^1 | bit
		}
	}
	return nil
}

func extractPermuted(pix []byte, stream *slotStream, n int) ([]byte, error) {
	out := make([]byte, n)
	for i := range out {
		var bt byte
		for range 8 {
			slot, err := stream.next()
			if err != nil {
				return nil, err
			}
			off := slotOffset(slot)
			bt = bt<<1 | pix[off]&1
		}
		out[i] = bt
	}
	return out, nil
}

// slotStream yields a deterministic, permKey-seeded, non-repeating sequence
// of bit-slot indices in [reserved, totalSlots) via an incremental
// Fisher-Yates shuffle: each call to next draws one more element of a
// uniformly random permutation without materializing slots that are never
// requested.
type slotStream struct {
	slots []int
	last  int // slots[0..last] is the still-unshuffled suffix
	rnd   *keystreamRand
}

func newSlotStream(permKey []byte, totalSlots, reserved int) (*slotStream, error) {
	rnd, err := newKeystreamRand(permKey)
	if err != nil {
		return nil, err
	}
	n := totalSlots - reserved
	slots := make([]int, n)
	for i := range slots {
		slots[i] = reserved + i
	}
	return &slotStream{slots: slots, last: n - 1, rnd: rnd}, nil
}

func (s *slotStream) next() (int, error) {
	if s.last < 0 {
		return 0, ErrCapacity
	}
	j := s.rnd.intn(uint32(s.last + 1))
	s.slots[s.last], s.slots[j] = s.slots[j], s.slots[s.last]
	v := s.slots[s.last]
	s.last--
	return v, nil
}

// keystreamRand is a deterministic CSPRNG built from a ChaCha20 keystream.
// It is seeded from permKey (itself derived via Argon2id+HKDF from the
// user's passphrase and a fresh random salt), so it is safe to use a fixed
// all-zero nonce here: the keystream is never reused across two secrets,
// since permKey changes whenever the salt does.
type keystreamRand struct {
	cipher *chacha20.Cipher
}

func newKeystreamRand(permKey []byte) (*keystreamRand, error) {
	cipher, err := chacha20.NewUnauthenticatedCipher(permKey, make([]byte, chacha20.NonceSize))
	if err != nil {
		return nil, fmt.Errorf("init permutation stream: %w", err)
	}
	return &keystreamRand{cipher: cipher}, nil
}

func (k *keystreamRand) uint32() uint32 {
	var buf [4]byte
	k.cipher.XORKeyStream(buf[:], buf[:])
	return binary.BigEndian.Uint32(buf[:])
}

// intn returns a uniform random value in [0, n) using rejection sampling to
// avoid modulo bias. limit is the largest multiple of n not exceeding 2^32;
// when n divides 2^32 evenly, limit is 2^32 itself and every draw is
// accepted.
func (k *keystreamRand) intn(n uint32) uint32 {
	limit := uint64(1)<<32 - uint64(1)<<32%uint64(n)
	for {
		v := uint64(k.uint32())
		if v < limit {
			return uint32(v % uint64(n))
		}
	}
}

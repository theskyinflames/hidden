package lib

import (
	crand "crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"
	"math/rand/v2"

	"golang.org/x/crypto/chacha20"
	"golang.org/x/crypto/chacha20poly1305"
)

const (
	// channelsPerPixel is the number of color channels used to carry data.
	// Alpha is left untouched so transparency is never affected.
	channelsPerPixel = 3

	lengthFieldSize = 4 // bytes; uint32 BE ciphertext length
	nonceFieldSize  = chacha20poly1305.NonceSizeX

	// fixedRegionBytes is the seed-independent region at the start of the
	// image holding the cleartext header then the salt, read without any key.
	// The permKey-permuted payload begins after it.
	fixedRegionBytes = HeaderSize + SaltSize
	fixedRegionBits  = fixedRegionBytes * 8
)

// ErrCapacity is returned when the carrier image is too small to hold the
// secret.
var ErrCapacity = errors.New("carrier image is too small for this secret")

// totalSlots returns the number of 1-bit carrier slots in an image of the
// given bounds, computed in int64 so the Dx*Dy*channels product can't
// overflow on 32-bit builds or with adversarially large declared dimensions.
func totalSlots(b image.Rectangle) int64 {
	return int64(b.Dx()) * int64(b.Dy()) * channelsPerPixel
}

// Capacity returns the maximum ciphertext size, in bytes, that Embed can
// hide inside img given its dimensions.
func Capacity(img *image.NRGBA) int {
	reservedBits := int64(fixedRegionBits + (lengthFieldSize+nonceFieldSize)*8)
	availBits := totalSlots(img.Bounds()) - reservedBits
	if availBits <= 0 {
		return 0
	}
	return int(availBits / 8)
}

// MaxSecretBytes returns the largest plaintext secret, in bytes, that Embed can
// hide inside img. It inverts the transform Encrypt applies: the plaintext is
// PKCS#7-padded up to the next paddingBlock boundary (always growing, by a full
// block when already aligned) and then sealed, adding a chacha20poly1305.Overhead
// tag. So a secret of length L needs ((L/paddingBlock)+1)*paddingBlock + Overhead
// ciphertext bytes; the largest L whose ciphertext still fits Capacity is one
// byte short of the last whole block that fits.
func MaxSecretBytes(img *image.NRGBA) int {
	usable := Capacity(img) - chacha20poly1305.Overhead
	if usable < paddingBlock {
		return 0
	}
	return usable/paddingBlock*paddingBlock - 1
}

// Embed writes the versioned header and salt at a fixed, seed-independent
// location and the (length‖nonce‖ciphertext) payload at a permKey-derived
// pseudo-random location. Without permKey, an observer can tell an image came
// from this tool (the header and salt are always in the same spot) but not
// where the secret itself is scattered. permKey must have been derived with
// hdr.Params so reveal reproduces the same permutation.
func Embed(img *image.NRGBA, hdr Header, salt, permKey, nonce, ciphertext []byte) error {
	if len(salt) != SaltSize {
		return fmt.Errorf("salt must be %d bytes", SaltSize)
	}
	if len(nonce) != nonceFieldSize {
		return fmt.Errorf("nonce must be %d bytes", nonceFieldSize)
	}
	if len(ciphertext) > Capacity(img) {
		return ErrCapacity
	}

	headerBytes, err := hdr.MarshalBinary()
	if err != nil {
		return err
	}

	signer, err := newLSBSigner()
	if err != nil {
		return err
	}

	fixed := make([]byte, 0, fixedRegionBytes)
	fixed = append(fixed, headerBytes...)
	fixed = append(fixed, salt...)
	embedSequential(img.Pix, fixed, signer)

	stream, err := newSlotStream(permKey, totalSlots(img.Bounds()), fixedRegionBits)
	if err != nil {
		return err
	}

	lengthBytes := make([]byte, lengthFieldSize)
	binary.BigEndian.PutUint32(lengthBytes, uint32(len(ciphertext)))

	for _, chunk := range [][]byte{lengthBytes, nonce, ciphertext} {
		if err := embedPermuted(img.Pix, stream, chunk, signer); err != nil {
			return err
		}
	}
	return nil
}

// ExtractHeaderAndSalt reads the versioned header and salt from their fixed
// location. It requires no key: neither is secret. It returns ErrUnknownFormat
// if the image is too small to hold the fixed region or lacks the header
// magic, and ErrUnsupportedVersion for a header this build can't decode. The
// returned params must be passed to DeriveKeys so reveal matches hide.
func ExtractHeaderAndSalt(img *image.NRGBA) (Header, []byte, error) {
	if totalSlots(img.Bounds()) < fixedRegionBits {
		return Header{}, nil, ErrUnknownFormat
	}
	fixed := extractSequential(img.Pix, fixedRegionBytes)
	hdr, err := ParseHeader(fixed[:HeaderSize])
	if err != nil {
		return Header{}, nil, err
	}
	return hdr, fixed[HeaderSize:], nil
}

// ExtractPayload reads the nonce and ciphertext hidden at the permKey-derived
// location. permKey must come from DeriveKeys using the salt and params
// ExtractHeaderAndSalt returned.
func ExtractPayload(img *image.NRGBA, permKey []byte) (nonce, ciphertext []byte, err error) {
	stream, err := newSlotStream(permKey, totalSlots(img.Bounds()), fixedRegionBits)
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

// newLSBSigner returns a PRNG that decides the ±1 direction for LSB matching.
// It is deliberately independent of the permutation keystream: extraction only
// reads the low bit and never needs to reproduce the direction, so a fresh
// per-hide seed is both sufficient and avoids desynchronising the slot
// sequence. It carries no payload, so a non-cryptographic PRNG seeded from
// crypto/rand is enough.
func newLSBSigner() (*rand.Rand, error) {
	var seed [32]byte
	if _, err := crand.Read(seed[:]); err != nil {
		return nil, fmt.Errorf("seed lsb signer: %w", err)
	}
	return rand.New(rand.NewChaCha8(seed)), nil
}

// matchLSB forces the low bit of pix[off] to bit using LSB *matching* rather
// than LSB *replacement*: if the low bit already equals bit, nothing changes;
// otherwise the channel value is nudged by ±1 (direction chosen by signer,
// forced inward at the 0/255 boundaries). Since v and v±1 differ in parity,
// this always lands the low bit on bit while, unlike replacement, not pinning
// even/odd values into fixed pairs — which is what defeats chi-square / RS /
// sample-pair (PoV) steganalysis. The visible change stays within ±1.
func matchLSB(pix []byte, off int, bit byte, signer *rand.Rand) {
	if pix[off]&1 == bit {
		return
	}
	switch v := pix[off]; {
	case v == 0:
		pix[off] = 1
	case v == 255:
		pix[off] = 254
	case signer.Uint64()&1 == 0:
		pix[off] = v + 1
	default:
		pix[off] = v - 1
	}
}

func embedSequential(pix, data []byte, signer *rand.Rand) {
	slot := 0
	for _, bt := range data {
		for i := 7; i >= 0; i-- {
			bit := (bt >> uint(i)) & 1
			matchLSB(pix, slotOffset(slot), bit, signer)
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

func embedPermuted(pix []byte, stream *slotStream, data []byte, signer *rand.Rand) error {
	for _, bt := range data {
		for i := 7; i >= 0; i-- {
			bit := (bt >> uint(i)) & 1
			slot, err := stream.next()
			if err != nil {
				return err
			}
			matchLSB(pix, slotOffset(slot), bit, signer)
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
// of bit-slot indices in [reserved, reserved+n) via keyed rejection sampling:
// each call to next draws an index from the ChaCha20 keystream and re-draws on
// a collision with an already-used slot. Memory scales with the number of
// slots actually consumed (the payload), not with the carrier's resolution —
// so a large carrier no longer forces a full-permutation allocation.
type slotStream struct {
	rnd      *keystreamRand
	reserved int
	n        int              // count of selectable slots: totalSlots - reserved
	used     map[int]struct{} // slots already yielded
}

func newSlotStream(permKey []byte, totalSlots int64, reserved int) (*slotStream, error) {
	n := totalSlots - int64(reserved)
	if n <= 0 {
		return nil, ErrCapacity
	}
	// n indexes the keystream draw range, which is bounded by uint32.
	// Dimensions are capped well below this by the carrier size limit, but
	// guard here too since Embed/ExtractPayload are exported entry points.
	if n > math.MaxUint32 {
		return nil, ErrCapacity
	}
	rnd, err := newKeystreamRand(permKey)
	if err != nil {
		return nil, err
	}
	return &slotStream{rnd: rnd, reserved: reserved, n: int(n), used: make(map[int]struct{})}, nil
}

func (s *slotStream) next() (int, error) {
	if len(s.used) >= s.n {
		return 0, ErrCapacity
	}
	for {
		slot := s.reserved + int(s.rnd.intn(uint32(s.n)))
		if _, taken := s.used[slot]; taken {
			continue
		}
		s.used[slot] = struct{}{}
		return slot, nil
	}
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

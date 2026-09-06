// Package specdecoder is a reveal-only decoder implemented from SPEC.md alone.
//
// It deliberately shares no code with internal/lib. That independence is the
// whole point: it checks that the specification is sufficient and correct for
// somebody with only the document, rather than checking that the implementation
// agrees with itself. If a change to the format lands in internal/lib without a
// matching change to SPEC.md, this package stops decoding the conformance
// vectors and the build fails.
//
// It is not part of the shipped tool, and is not optimized. Section references
// in the comments point at SPEC.md.
//
// It doubles as the reference decoder for SPEC.md: minimal dependencies,
// reveal-only, and readable end to end, so anyone re-implementing the format
// has a worked example to check themselves against.
package specdecoder

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/hkdf"
)

// Format constants, from SPEC.md Appendix A.
const (
	fixedRegionBytes = 32  // header ‖ salt
	fixedRegionBits  = 256 // = fixedRegionBytes * 8, the reserved slot count
	headerSize       = 16
	saltSize         = 16
	lengthFieldSize  = 4
	nonceSize        = 24
	tagSize          = 16
	paddingBlock     = 64
	reservedBits     = fixedRegionBits + (lengthFieldSize+nonceSize)*8 // 480
	channelsPerPixel = 3
)

var magic = []byte("HDN1")

// ErrReject is the single failure every payload-stage problem reports, per
// SPEC.md §10.1: a wrong passphrase, a tampered header, a corrupted payload and
// invalid padding must be indistinguishable to the caller. The wrapped detail
// exists for debugging this decoder, never for a caller to branch on.
var ErrReject = errors.New("rejected")

// ErrNotHidden reports that the image carries no recognizable header. SPEC.md
// §10.1 permits this to be distinguished, since the header is public.
var ErrNotHidden = errors.New("not a hidden image, or unsupported version")

// Decode recovers the secret hidden in a PNG, following SPEC.md §10.
func Decode(pngBytes, passphrase []byte) ([]byte, error) {
	pix, totalSlots, err := toNRGBA(pngBytes) // §2
	if err != nil {
		return nil, err
	}
	if totalSlots < fixedRegionBits { // §10 step 2
		return nil, fmt.Errorf("%w: image holds fewer than %d slots", ErrNotHidden, fixedRegionBits)
	}

	// §4 — the fixed region, read sequentially from slots 0…255 with no key.
	fixed := make([]byte, fixedRegionBytes)
	for i := range fixed {
		var v byte
		for j := range 8 {
			v = v<<1 | readSlot(pix, i*8+j)
		}
		fixed[i] = v
	}

	hdr, salt, err := parseHeader(fixed) // §4.1, §4.2
	if err != nil {
		return nil, err
	}

	// §5 — Argon2id, then HKDF-SHA256 into two independent 32-byte keys.
	master := argon2.IDKey(passphrase, salt, hdr.time, hdr.memory, hdr.lanes, hdr.keyLen)
	encKey, err := hkdfKey(master, "hidden-v1-enc")
	if err != nil {
		return nil, err
	}
	permKey, err := hkdfKey(master, "hidden-v1-perm")
	if err != nil {
		return nil, err
	}

	// §7.1 — the keyed, non-repeating slot sequence over [256, totalSlots).
	stream, err := newSlotStream(permKey, totalSlots, fixedRegionBits)
	if err != nil {
		return nil, err
	}
	read := func(n int) ([]byte, error) {
		out := make([]byte, n)
		for i := range out {
			var v byte
			for range 8 {
				slot, err := stream.next()
				if err != nil {
					return nil, err
				}
				v = v<<1 | readSlot(pix, slot)
			}
			out[i] = v
		}
		return out, nil
	}

	capacity := (totalSlots - reservedBits) / 8 // §9

	// §7.2 / §10 steps 8–10 — length, nonce, ciphertext, one continuous stream.
	lengthBytes, err := read(lengthFieldSize)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrReject, err)
	}
	length := binary.BigEndian.Uint32(lengthBytes)
	if length == 0 || int(length) > capacity {
		return nil, fmt.Errorf("%w: implausible payload length %d (capacity %d)", ErrReject, length, capacity)
	}
	nonce, err := read(nonceSize)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrReject, err)
	}
	ciphertext, err := read(int(length))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrReject, err)
	}

	// §6.2 — the associated data is exactly the 32 bytes of the fixed region.
	aead, err := chacha20poly1305.NewX(encKey)
	if err != nil {
		return nil, err
	}
	padded, err := aead.Open(nil, nonce, ciphertext, fixed)
	if err != nil {
		return nil, fmt.Errorf("%w: authentication failed", ErrReject)
	}

	return unpad(padded) // §6.1
}

// toNRGBA decodes the PNG to a tightly packed 8-bit NRGBA buffer at origin
// (0,0), and returns it with the image's slot count (§2, §3).
func toNRGBA(pngBytes []byte) ([]byte, int, error) {
	src, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, 0, fmt.Errorf("decode png: %w", err)
	}
	b := src.Bounds()
	img := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			img.Set(x, y, color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)))
		}
	}
	return img.Pix, b.Dx() * b.Dy() * channelsPerPixel, nil
}

// readSlot returns the bit carried by slot k: the low bit of channel k mod 3 of
// pixel k / 3, alpha skipped (§3).
func readSlot(pix []byte, k int) byte {
	return pix[k/channelsPerPixel*4+k%channelsPerPixel] & 1
}

type header struct {
	time, memory, keyLen uint32
	lanes                uint8
}

// parseHeader validates the fixed region and splits it into header and salt
// (§4.1, §4.2).
func parseHeader(fixed []byte) (header, []byte, error) {
	if !bytes.Equal(fixed[0:4], magic) {
		return header{}, nil, fmt.Errorf("%w: bad magic %x", ErrNotHidden, fixed[0:4])
	}
	if fixed[4] != 1 {
		return header{}, nil, fmt.Errorf("%w: format version %d", ErrNotHidden, fixed[4])
	}
	if fixed[5] != 1 {
		return header{}, nil, fmt.Errorf("%w: kdf id %d", ErrNotHidden, fixed[5])
	}
	h := header{
		time:   binary.BigEndian.Uint32(fixed[6:10]),
		memory: binary.BigEndian.Uint32(fixed[10:14]),
		lanes:  fixed[14],
		keyLen: uint32(fixed[15]),
	}
	if h.time < 1 || h.lanes < 1 || h.memory < 8*uint32(h.lanes) || h.keyLen < 16 {
		return header{}, nil, fmt.Errorf("%w: kdf parameters out of range", ErrNotHidden)
	}
	return h, fixed[headerSize : headerSize+saltSize], nil
}

// hkdfKey performs §5 step 2: HKDF-SHA256 with an absent extract salt.
func hkdfKey(master []byte, info string) ([]byte, error) {
	out := make([]byte, 32)
	if _, err := hkdf.New(sha256.New, master, nil, []byte(info)).Read(out); err != nil {
		return nil, fmt.Errorf("hkdf %s: %w", info, err)
	}
	return out, nil
}

// unpad strips and validates the padding described in §6.1.
func unpad(padded []byte) ([]byte, error) {
	if len(padded) == 0 || len(padded)%paddingBlock != 0 {
		return nil, fmt.Errorf("%w: padded length %d", ErrReject, len(padded))
	}
	padLen := int(padded[len(padded)-1])
	if padLen < 1 || padLen > paddingBlock || padLen > len(padded) {
		return nil, fmt.Errorf("%w: pad length %d", ErrReject, padLen)
	}
	for _, c := range padded[len(padded)-padLen:] {
		if int(c) != padLen {
			return nil, fmt.Errorf("%w: inconsistent padding", ErrReject)
		}
	}
	return padded[:len(padded)-padLen], nil
}

// slotStream yields the keyed, non-repeating slot sequence of §7.1.
type slotStream struct {
	c        *chacha20.Cipher
	reserved int
	n        int
	used     map[int]struct{}
}

func newSlotStream(permKey []byte, totalSlots, reserved int) (*slotStream, error) {
	n := totalSlots - reserved
	if n <= 0 {
		return nil, fmt.Errorf("%w: no selectable slots", ErrReject)
	}
	c, err := chacha20.NewUnauthenticatedCipher(permKey, make([]byte, chacha20.NonceSize))
	if err != nil {
		return nil, fmt.Errorf("init permutation stream: %w", err)
	}
	return &slotStream{c: c, reserved: reserved, n: n, used: make(map[int]struct{})}, nil
}

// uint32 returns the next four keystream bytes, big-endian. Keystream bytes are
// consumed strictly in order and never skipped, including for rejected draws.
func (s *slotStream) uint32() uint32 {
	var b [4]byte
	s.c.XORKeyStream(b[:], b[:])
	return binary.BigEndian.Uint32(b[:])
}

// uniform reduces into [0, n) by rejection sampling, avoiding modulo bias.
func (s *slotStream) uniform(n uint32) uint32 {
	limit := uint64(1)<<32 - uint64(1)<<32%uint64(n)
	for {
		if v := uint64(s.uint32()); v < limit {
			return uint32(v % uint64(n))
		}
	}
}

func (s *slotStream) next() (int, error) {
	if len(s.used) >= s.n {
		return 0, fmt.Errorf("%w: slot sequence exhausted", ErrReject)
	}
	for {
		slot := s.reserved + int(s.uniform(uint32(s.n)))
		if _, taken := s.used[slot]; !taken {
			s.used[slot] = struct{}{}
			return slot, nil
		}
	}
}

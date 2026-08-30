// Command spectest verifies SPEC.md: it produces a stego image with the real
// implementation, then decodes it with an independent decoder written strictly
// from the specification text. TEMPORARY — not part of the shipped tool.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/hkdf"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
	fmt.Println("PASS: spec-only decoder handled every committed vector")
}

func run() error {
	raw, err := os.ReadFile("spec-vectors/vectors.json")
	if err != nil {
		return err
	}
	var vs struct {
		Vectors []struct {
			ID, File, Expect, PassHex, SecretHex string `json:"-"`
		}
	}
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return err
	}
	items := generic["vectors"].([]any)
	_ = vs
	for _, it := range items {
		m := it.(map[string]any)
		id := m["id"].(string)
		file := m["file"].(string)
		pass, _ := hex.DecodeString(m["passphraseHex"].(string))
		data, err := os.ReadFile("spec-vectors/" + file)
		if err != nil {
			return err
		}
		got, derr := specDecode(data, pass)
		if m["expect"].(string) == "failure" {
			if derr == nil {
				return fmt.Errorf("%s: expected rejection, got success", id)
			}
			fmt.Printf("  %-22s rejected as required (%v)\n", id, derr)
			continue
		}
		if derr != nil {
			return fmt.Errorf("%s: %w", id, derr)
		}
		want, _ := hex.DecodeString(m["secretHex"].(string))
		if !bytes.Equal(got, want) {
			return fmt.Errorf("%s: mismatch", id)
		}
		fmt.Printf("  %-22s recovered %d bytes\n", id, len(got))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Independent decoder — implemented from SPEC.md alone.
// ---------------------------------------------------------------------------

func specDecode(pngBytes, passphrase []byte) ([]byte, error) {
	// §2 container: decode to 8-bit NRGBA at origin (0,0).
	src, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	img := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			img.Set(x, y, color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)))
		}
	}
	pix := img.Pix
	totalSlots := b.Dx() * b.Dy() * 3 // §3
	if totalSlots < 256 {             // §10 step 2
		return nil, fmt.Errorf("too small")
	}

	// §4: 32 bytes read sequentially from slots 0..255.
	fixed := make([]byte, 32)
	for i := range fixed {
		var v byte
		for j := 0; j < 8; j++ {
			slot := i*8 + j
			v = v<<1 | pix[slot/3*4+slot%3]&1 // §3 slot addressing
		}
		fixed[i] = v
	}

	// §4.1 header.
	if !bytes.Equal(fixed[0:4], []byte("HDN1")) {
		return nil, fmt.Errorf("bad magic %x", fixed[0:4])
	}
	if fixed[4] != 1 {
		return nil, fmt.Errorf("bad version %d", fixed[4])
	}
	if fixed[5] != 1 {
		return nil, fmt.Errorf("bad kdf %d", fixed[5])
	}
	aTime := binary.BigEndian.Uint32(fixed[6:10])
	aMem := binary.BigEndian.Uint32(fixed[10:14])
	aLanes := fixed[14]
	aKeyLen := uint32(fixed[15])
	if aTime < 1 || aLanes < 1 || aMem < 8*uint32(aLanes) || aKeyLen < 16 {
		return nil, fmt.Errorf("params out of bounds")
	}
	salt := fixed[16:32] // §4.2

	// §5 key derivation.
	master := argon2.IDKey(passphrase, salt, aTime, aMem, aLanes, aKeyLen)
	encKey := hkdfKey(master, "hidden-v1-enc")
	permKey := hkdfKey(master, "hidden-v1-perm")

	// §7.1 slot sequence.
	stream, err := newStream(permKey, totalSlots, 256)
	if err != nil {
		return nil, err
	}
	read := func(n int) ([]byte, error) {
		out := make([]byte, n)
		for i := range out {
			var v byte
			for j := 0; j < 8; j++ {
				slot, err := stream.next()
				if err != nil {
					return nil, err
				}
				v = v<<1 | pix[slot/3*4+slot%3]&1
			}
			out[i] = v
		}
		return out, nil
	}

	// §9 capacity.
	capacity := (totalSlots - 480) / 8

	// §10 steps 8-10, §7.2 order.
	lenBytes, err := read(4)
	if err != nil {
		return nil, err
	}
	length := binary.BigEndian.Uint32(lenBytes)
	if length == 0 || int(length) > capacity {
		return nil, fmt.Errorf("bad length %d (cap %d)", length, capacity)
	}
	nonce, err := read(24)
	if err != nil {
		return nil, err
	}
	ciphertext, err := read(int(length))
	if err != nil {
		return nil, err
	}

	// §6.2 AEAD, aad = header ‖ salt = the 32 fixed bytes.
	aead, err := chacha20poly1305.NewX(encKey)
	if err != nil {
		return nil, err
	}
	padded, err := aead.Open(nil, nonce, ciphertext, fixed)
	if err != nil {
		return nil, fmt.Errorf("aead open: %w", err)
	}

	// §6.1 unpad.
	if len(padded) == 0 || len(padded)%64 != 0 {
		return nil, fmt.Errorf("bad padded length")
	}
	padLen := int(padded[len(padded)-1])
	if padLen < 1 || padLen > 64 || padLen > len(padded) {
		return nil, fmt.Errorf("bad padLen %d", padLen)
	}
	for _, c := range padded[len(padded)-padLen:] {
		if int(c) != padLen {
			return nil, fmt.Errorf("bad padding bytes")
		}
	}
	return padded[:len(padded)-padLen], nil
}

// §5 step 2: HKDF-SHA256, absent extract salt, 32-byte output.
func hkdfKey(master []byte, info string) []byte {
	out := make([]byte, 32)
	r := hkdf.New(sha256.New, master, nil, []byte(info))
	if _, err := r.Read(out); err != nil {
		panic(err)
	}
	return out
}

// §7.1 keyed non-repeating slot sequence.
type stream struct {
	c        *chacha20.Cipher
	reserved int
	n        int
	used     map[int]struct{}
}

func newStream(permKey []byte, totalSlots, reserved int) (*stream, error) {
	n := totalSlots - reserved
	if n <= 0 {
		return nil, fmt.Errorf("no capacity")
	}
	c, err := chacha20.NewUnauthenticatedCipher(permKey, make([]byte, 12))
	if err != nil {
		return nil, err
	}
	return &stream{c: c, reserved: reserved, n: n, used: map[int]struct{}{}}, nil
}

func (s *stream) uint32() uint32 {
	var b [4]byte
	s.c.XORKeyStream(b[:], b[:])
	return binary.BigEndian.Uint32(b[:])
}

func (s *stream) uniform(n uint32) uint32 {
	limit := uint64(1)<<32 - uint64(1)<<32%uint64(n)
	for {
		v := uint64(s.uint32())
		if v < limit {
			return uint32(v % uint64(n))
		}
	}
}

func (s *stream) next() (int, error) {
	if len(s.used) >= s.n {
		return 0, fmt.Errorf("exhausted")
	}
	for {
		slot := s.reserved + int(s.uniform(uint32(s.n)))
		if _, taken := s.used[slot]; !taken {
			s.used[slot] = struct{}{}
			return slot, nil
		}
	}
}

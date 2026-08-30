// Command genvectors regenerates the SPEC.md conformance vectors in
// spec-vectors/. Run it only when the format version changes; the committed
// vectors are fixed artifacts and must not churn otherwise.
//
//	go run ./spike/genvectors
//
// Encoding is randomized (salt, nonce, LSB-matching directions), so re-running
// produces different PNGs that are equally valid. Regenerating gratuitously
// makes the diff noisy for no gain.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"

	"github.com/theskyinflames/hidden/internal/app"
	"github.com/theskyinflames/hidden/internal/lib"
)

const outDir = "spec-vectors"

type vector struct {
	ID          string  `json:"id"`
	File        string  `json:"file"`
	SHA256      string  `json:"sha256"`
	Description string  `json:"description"`
	Expect      string  `json:"expect"` // "success" | "failure"
	Failure     string  `json:"failureReason,omitempty"`
	PassUTF8    string  `json:"passphraseUtf8"`
	PassHex     string  `json:"passphraseHex"`
	SecretUTF8  string  `json:"secretUtf8,omitempty"`
	SecretHex   string  `json:"secretHex,omitempty"`
	SecretLen   int     `json:"secretLength,omitempty"`
	Header      *hdrDoc `json:"header,omitempty"`
}

type hdrDoc struct {
	Version   uint8  `json:"version"`
	KDF       uint8  `json:"kdf"`
	Time      uint32 `json:"time"`
	MemoryKiB uint32 `json:"memoryKiB"`
	Lanes     uint8  `json:"lanes"`
	KeyLen    uint32 `json:"keyLen"`
}

type spec struct {
	Description   string   `json:"description"`
	FormatVersion uint8    `json:"formatVersion"`
	Magic         string   `json:"magic"`
	Vectors       []vector `json:"vectors"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}

func run() error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	type plan struct {
		id, desc, pass string
		secret         []byte
		params         lib.KDFParams
		w, h           int
		seed           uint64
	}

	plans := []plan{
		{
			id: "01-basic", seed: 1,
			desc:   "ASCII secret with the CLI default Argon2id parameters.",
			pass:   "correct horse battery staple",
			secret: []byte("api-key: sk-live-4f8b2c1e9a7d"),
			params: lib.KDFParams{Time: 3, Memory: 256 * 1024, Threads: 4, KeyLen: 32},
			w:      160, h: 120,
		},
		{
			id: "02-browser-params", seed: 2,
			desc:   "Browser default parameters (more passes, less memory). Proves a decoder must use the parameters read from the header, not its own defaults.",
			pass:   "correct horse battery staple",
			secret: []byte("api-key: sk-live-4f8b2c1e9a7d"),
			params: lib.KDFParams{Time: 6, Memory: 128 * 1024, Threads: 4, KeyLen: 32},
			w:      160, h: 120,
		},
		{
			id: "03-minimal-params", seed: 3,
			desc:   "Lowest parameters the format permits (time 1, 1 lane, 16-byte Argon2 tag). Exercises the validation bounds, and proves encKey/permKey stay 32 bytes even when keyLen is 16.",
			pass:   "short",
			secret: []byte("x"),
			params: lib.KDFParams{Time: 1, Memory: 1024, Threads: 1, KeyLen: 16},
			w:      64, h: 64,
		},
		{
			id: "04-padding-boundary", seed: 4,
			desc:   "Secret of exactly 64 bytes, so padding adds a full extra block. A decoder that treats an aligned plaintext as needing no padding fails here.",
			pass:   "boundary",
			secret: []byte(strings.Repeat("A", 64)),
			params: lib.KDFParams{Time: 2, Memory: 8192, Threads: 2, KeyLen: 32},
			w:      128, h: 128,
		},
		{
			id: "05-unicode", seed: 5,
			desc:   "Non-ASCII passphrase and secret, both UTF-8 with no normalization applied.",
			pass:   "contrasenya amb accents: àèíòú ✅",
			secret: []byte("frase secreta — clau: ✨ñ✨"),
			params: lib.KDFParams{Time: 1, Memory: 2048, Threads: 1, KeyLen: 32},
			w:      96, h: 96,
		},
		{
			id: "06-large-secret", seed: 6,
			desc:   "A 1500-byte secret in a larger carrier, exercising a long permuted slot sequence.",
			pass:   "a longer passphrase for the larger vector",
			secret: []byte(strings.Repeat("0123456789abcdef", 93) + "0123456789ab"),
			params: lib.KDFParams{Time: 1, Memory: 4096, Threads: 2, KeyLen: 32},
			w:      400, h: 300,
		},
	}

	out := spec{
		Description: "Conformance vectors for SPEC.md. Each success vector is decoded with its " +
			"passphrase and must yield secretHex exactly. Each failure vector must be rejected. " +
			"Because encoding is randomized, these verify the decode path; encoders are verified " +
			"by round-tripping against a known-good decoder.",
		FormatVersion: uint8(lib.FormatVersion),
		Magic:         "HDN1",
	}

	for _, p := range plans {
		img := noise(p.w, p.h, p.seed)
		res, err := app.HideHandler{}.Handle(context.Background(), app.HideCommand{
			Carrier: img,
			Secret:  append([]byte(nil), p.secret...),
			Seed:    []byte(p.pass),
			Params:  p.params,
		})
		if err != nil {
			return fmt.Errorf("%s: hide: %w", p.id, err)
		}
		data, err := encodePNG(res.Stego)
		if err != nil {
			return fmt.Errorf("%s: %w", p.id, err)
		}
		name := p.id + ".png"
		if err := os.WriteFile(filepath.Join(outDir, name), data, 0o644); err != nil {
			return err
		}
		out.Vectors = append(out.Vectors, vector{
			ID: p.id, File: name, SHA256: sum(data), Description: p.desc,
			Expect:     "success",
			PassUTF8:   p.pass,
			PassHex:    hex.EncodeToString([]byte(p.pass)),
			SecretUTF8: string(p.secret),
			SecretHex:  hex.EncodeToString(p.secret),
			SecretLen:  len(p.secret),
			Header: &hdrDoc{
				Version: uint8(lib.FormatVersion), KDF: uint8(lib.KDFArgon2id),
				Time: p.params.Time, MemoryKiB: p.params.Memory,
				Lanes: p.params.Threads, KeyLen: p.params.KeyLen,
			},
		})
	}

	// 07 — wrong passphrase against an otherwise valid image. No new file.
	basic := out.Vectors[0]
	const wrongPass = "correct horse battery stapl"
	out.Vectors = append(out.Vectors, vector{
		ID: "07-wrong-passphrase", File: basic.File, SHA256: basic.SHA256,
		Description: "The 01-basic image with a passphrase one character short. Must be rejected, and must be indistinguishable from any other payload-stage failure (SPEC.md §10.1).",
		Expect:      "failure", Failure: "wrong passphrase",
		PassUTF8: wrongPass, PassHex: hex.EncodeToString([]byte(wrongPass)),
		Header: basic.Header,
	})

	// 08 — same image with one header bit flipped: Argon2 time 3 -> 2.
	tampered, err := os.ReadFile(filepath.Join(outDir, basic.File))
	if err != nil {
		return err
	}
	timg, err := decodePNG(tampered)
	if err != nil {
		return err
	}
	// Header bytes 6..9 hold time as a BE uint32, so byte 9 is its low byte;
	// bits run MSB-first, making index 9*8+7 the value-1 bit: 3 -> 2.
	flipHeaderBit(timg, 9*8+7)
	tdata, err := encodePNG(timg)
	if err != nil {
		return err
	}
	const tname = "08-tampered-header.png"
	if err := os.WriteFile(filepath.Join(outDir, tname), tdata, 0o644); err != nil {
		return err
	}
	out.Vectors = append(out.Vectors, vector{
		ID: "08-tampered-header", File: tname, SHA256: sum(tdata),
		Description: "The 01-basic image with one bit of the stored Argon2 time flipped (3 -> 2). The header still parses and the parameters are still in range, but the derived keys differ and the header is authenticated as associated data, so the decode must fail.",
		Expect:      "failure", Failure: "tampered header",
		PassUTF8: basic.PassUTF8, PassHex: basic.PassHex,
		Header: &hdrDoc{
			Version: uint8(lib.FormatVersion), KDF: uint8(lib.KDFArgon2id),
			Time: 2, MemoryKiB: 256 * 1024, Lanes: 4, KeyLen: 32,
		},
	})

	buf, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "vectors.json"), append(buf, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %d vectors to %s/\n", len(out.Vectors), outDir)
	return nil
}

// flipHeaderBit inverts the low bit of the carrier channel holding bit index
// bitIdx of the fixed region (SPEC.md §3, §4), which flips that header bit.
func flipHeaderBit(img *image.NRGBA, bitIdx int) {
	off := bitIdx/3*4 + bitIdx%3
	if img.Pix[off]&1 == 1 {
		img.Pix[off]--
	} else {
		img.Pix[off]++
	}
}

func encodePNG(img *image.NRGBA) ([]byte, error) {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	return b.Bytes(), nil
}

func decodePNG(data []byte) (*image.NRGBA, error) {
	return lib.DecodeImage(data)
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// noise builds a deterministic pseudo-random carrier, so regenerating a vector
// changes only what the randomized encoding forces.
func noise(w, h int, seed uint64) *image.NRGBA {
	r := rand.New(rand.NewPCG(seed, 0x5eed))
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i] = byte(r.UintN(256))
		img.Pix[i+1] = byte(r.UintN(256))
		img.Pix[i+2] = byte(r.UintN(256))
		img.Pix[i+3] = 255
	}
	return img
}

package app

import (
	"context"
	"image"

	"github.com/theskyinflames/hidden/internal/lib"
)

// RevealQuery carries the stego image and the seed needed to recover the
// secret. Seed belongs to the caller, which wipes it; RevealHandler wipes only
// the keys it derives.
type RevealQuery struct {
	Stego *image.NRGBA
	Seed  []byte
}

// QueryName identifies the query.
func (RevealQuery) QueryName() string { return "reveal" }

// RevealResult holds the recovered plaintext secret. The caller owns it and
// must lib.Wipe it once it has been written out.
type RevealResult struct {
	Plaintext []byte
}

// RevealHandler recovers the secret hidden in a stego image. It is stateless;
// the zero value is ready to use. Reveal is modelled as a Query: it reads the
// image and returns the secret without mutating anything.
type RevealHandler struct{}

var _ QueryHandler[RevealQuery, RevealResult] = RevealHandler{}

// Handle reads the header and salt, re-derives the keys with the image's stored
// KDF params, extracts the payload, and opens it. A wrong seed, tampered image,
// or unrecognised format surfaces as lib.ErrWrongSeed / lib.ErrUnknownFormat /
// lib.ErrUnsupportedVersion. The derived keys are wiped before returning.
func (RevealHandler) Handle(_ context.Context, query RevealQuery) (RevealResult, error) {
	header, salt, err := lib.ExtractHeaderAndSalt(query.Stego)
	if err != nil {
		return RevealResult{}, err
	}

	encKey, permKey, err := lib.DeriveKeys(query.Seed, salt, header.Params)
	if err != nil {
		return RevealResult{}, err
	}
	defer lib.Wipe(encKey)
	defer lib.Wipe(permKey)

	nonce, ciphertext, err := lib.ExtractPayload(query.Stego, permKey)
	if err != nil {
		return RevealResult{}, err
	}
	aad, err := lib.AssociatedData(header, salt)
	if err != nil {
		return RevealResult{}, err
	}
	plaintext, err := lib.Decrypt(encKey, nonce, ciphertext, aad)
	if err != nil {
		return RevealResult{}, err
	}

	return RevealResult{Plaintext: plaintext}, nil
}

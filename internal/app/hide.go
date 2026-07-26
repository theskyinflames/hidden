package app

import (
	"context"
	"fmt"
	"image"
	"time"

	"github.com/theskyinflames/hidden/internal/lib"
)

// HideCommand carries everything needed to embed a secret into a carrier image.
//
// Carrier is mutated in place (its low bits become the payload) and handed back
// as the stego image. Secret and Seed belong to the caller, which is
// responsible for wiping them; the handler wipes only the key material it
// derives internally.
type HideCommand struct {
	Carrier *image.NRGBA
	Secret  []byte
	Seed    []byte
	Params  lib.KDFParams
}

// CommandName identifies the command.
func (HideCommand) CommandName() string { return "hide" }

// HideResult is the outcome of a successful hide: the stego image, ready to be
// saved by the adapter, and how long Argon2 key derivation took — surfaced so
// users can tune the -argon-* cost to their hardware.
type HideResult struct {
	Stego          *image.NRGBA
	DeriveDuration time.Duration
}

// HideHandler embeds an encrypted secret into a carrier image. It is stateless;
// the zero value is ready to use.
type HideHandler struct{}

var _ CommandHandler[HideCommand, HideResult] = HideHandler{}

// Handle derives keys from the seed and a fresh salt, seals the secret, and
// embeds the versioned header, salt, and ciphertext into the carrier. The
// derived keys are wiped before returning. A carrier too small for the secret
// surfaces as lib.ErrCapacity (wrapped), which the adapter renders specially.
func (HideHandler) Handle(_ context.Context, cmd HideCommand) (HideResult, error) {
	salt, err := lib.GenerateSalt()
	if err != nil {
		return HideResult{}, err
	}

	header := lib.DefaultHeader()
	header.Params = cmd.Params

	start := time.Now()
	encKey, permKey, err := lib.DeriveKeys(cmd.Seed, salt, header.Params)
	if err != nil {
		return HideResult{}, err
	}
	defer lib.Wipe(encKey)
	defer lib.Wipe(permKey)
	derive := time.Since(start)

	aad, err := lib.AssociatedData(header, salt)
	if err != nil {
		return HideResult{}, err
	}
	nonce, ciphertext, err := lib.Encrypt(encKey, cmd.Secret, aad)
	if err != nil {
		return HideResult{}, err
	}
	if err := lib.Embed(cmd.Carrier, header, salt, permKey, nonce, ciphertext); err != nil {
		return HideResult{}, fmt.Errorf("embed: %w", err)
	}

	return HideResult{Stego: cmd.Carrier, DeriveDuration: derive}, nil
}

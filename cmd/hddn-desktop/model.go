package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/theskyinflames/hidden/internal/app"
	"github.com/theskyinflames/hidden/internal/lib"
)

// This file holds the GUI-independent half of the adapter: the form state the
// view binds to, its validation, and the hide/reveal operations that drive the
// app handlers. It imports nothing from Shirei so it is unit-tested without a
// window or a renderer.
//
// Shirei's text fields bind *string, so the seed and the secret live in Go
// strings while they are being typed and cannot be wiped in place. The adapter
// narrows that window as far as it can: the strings are copied into []byte only
// for the duration of an operation (and those copies are wiped), and the form
// drops its references to the seed after every attempt and to the secret after
// a successful hide. The CLI, which reads the seed with echo disabled straight
// into a []byte, remains the stricter option.

// mode selects which of the two operations the window shows.
type mode int

const (
	modeHide mode = iota + 1
	modeReveal
)

// maxArgonMemoryMiB caps the memory field so the MiB→KiB conversion can't
// overflow uint32. Mirrors the CLI's -argon-memory bound.
const maxArgonMemoryMiB = 4096

// hideForm is what the user has typed into the Hide view.
type hideForm struct {
	Carrier   string
	Output    string
	Secret    string
	Seed      string
	Confirm   string
	Overwrite bool

	// Advanced settings, kept as text because they are bound to text fields;
	// request parses and bounds-checks them.
	MaxDimension string
	ArgonMemMiB  string
	ArgonTime    string
	ArgonThreads string
}

// newHideForm returns a Hide form pre-filled with the CLI's Argon2id defaults,
// so an image hidden here costs an attacker the same as one hidden by the CLI.
func newHideForm() hideForm {
	def := lib.DefaultKDFParams()
	return hideForm{
		ArgonMemMiB:  strconv.Itoa(int(def.Memory / 1024)),
		ArgonTime:    strconv.Itoa(int(def.Time)),
		ArgonThreads: strconv.Itoa(int(def.Threads)),
	}
}

// outputPath is where hide writes: the Output field if set, otherwise a
// sibling of the carrier (see defaultOutputPath).
func (f hideForm) outputPath() string {
	if out := strings.TrimSpace(f.Output); out != "" {
		return out
	}
	return defaultOutputPath(strings.TrimSpace(f.Carrier))
}

// defaultOutputPath suggests "<dir>/<name>.hddn.png" next to the carrier, so
// leaving Output empty never overwrites the carrier itself.
func defaultOutputPath(carrier string) string {
	if carrier == "" {
		return ""
	}
	stem := strings.TrimSuffix(carrier, filepath.Ext(carrier))
	return stem + ".hddn.png"
}

// clearSeeds drops the form's references to the seed and its confirmation.
func (f *hideForm) clearSeeds() {
	f.Seed = ""
	f.Confirm = ""
}

// hideRequest is a validated hideForm. Secret and Seed are fresh copies owned
// by the request; wipe releases them.
type hideRequest struct {
	carrier   string
	output    string
	secret    []byte
	seed      []byte
	maxDim    int
	params    lib.KDFParams
	overwrite bool
}

func (r hideRequest) wipe() {
	lib.Wipe(r.secret)
	lib.Wipe(r.seed)
}

// request validates the form and copies the sensitive fields into a
// hideRequest. Validation runs before any copy is made, so an error leaves
// nothing to wipe.
func (f hideForm) request() (hideRequest, error) {
	carrier := strings.TrimSpace(f.Carrier)
	if carrier == "" {
		return hideRequest{}, errors.New("choose a carrier image")
	}
	output := f.outputPath()
	if err := checkOutputPath(carrier, output, f.Overwrite); err != nil {
		return hideRequest{}, err
	}
	if f.Secret == "" {
		return hideRequest{}, errors.New("the secret is empty")
	}
	if f.Seed == "" {
		return hideRequest{}, errors.New("enter a seed")
	}
	if subtle.ConstantTimeCompare([]byte(f.Seed), []byte(f.Confirm)) != 1 {
		return hideRequest{}, errors.New("the seeds do not match")
	}
	maxDim, err := parseBounded("max dimension", f.MaxDimension, 0, 0, 1<<16)
	if err != nil {
		return hideRequest{}, err
	}
	params, err := f.kdfParams()
	if err != nil {
		return hideRequest{}, err
	}

	return hideRequest{
		carrier:   carrier,
		output:    output,
		secret:    []byte(f.Secret),
		seed:      []byte(f.Seed),
		maxDim:    maxDim,
		params:    params,
		overwrite: f.Overwrite,
	}, nil
}

// kdfParams parses the Argon2id fields into validated lib.KDFParams, with the
// same bounds as the CLI and the browser adapter.
func (f hideForm) kdfParams() (lib.KDFParams, error) {
	def := lib.DefaultKDFParams()
	memMiB, err := parseBounded("Argon2 memory (MiB)", f.ArgonMemMiB, int(def.Memory/1024), 1, maxArgonMemoryMiB)
	if err != nil {
		return lib.KDFParams{}, err
	}
	passes, err := parseBounded("Argon2 passes", f.ArgonTime, int(def.Time), 1, 1<<10)
	if err != nil {
		return lib.KDFParams{}, err
	}
	threads, err := parseBounded("Argon2 threads", f.ArgonThreads, int(def.Threads), 1, 255)
	if err != nil {
		return lib.KDFParams{}, err
	}
	params := lib.KDFParams{
		Time:    uint32(passes),
		Memory:  uint32(memMiB) * 1024,
		Threads: uint8(threads),
		KeyLen:  def.KeyLen,
	}
	if err := params.Validate(); err != nil {
		return lib.KDFParams{}, err
	}
	return params, nil
}

// parseBounded parses an integer field, returning def when it is blank.
func parseBounded(name, s string, def, lo, hi int) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return def, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%s must be a whole number between %d and %d", name, lo, hi)
	}
	return n, nil
}

// hideOutcome reports a successful hide.
type hideOutcome struct {
	output string
	derive time.Duration
}

// hide loads the carrier, downscales it if asked, runs the hide handler, and
// writes the stego PNG atomically. The caller owns req and wipes it.
func hide(ctx context.Context, req hideRequest) (hideOutcome, error) {
	img, err := lib.LoadImage(req.carrier)
	if err != nil {
		return hideOutcome{}, err
	}
	// Downscale before hiding: shrinking after Embed would destroy the
	// hidden low bits.
	img = lib.Downscale(img, req.maxDim)

	res, err := app.HideHandler{}.Handle(ctx, app.HideCommand{
		Carrier: img,
		Secret:  req.secret,
		Seed:    req.seed,
		Params:  req.params,
	})
	if errors.Is(err, lib.ErrCapacity) {
		return hideOutcome{}, fmt.Errorf("the carrier image is too small for this secret: it holds at most %d bytes at this resolution; use a larger image or a smaller max dimension", lib.MaxSecretBytes(img))
	}
	if err != nil {
		return hideOutcome{}, err
	}

	// Re-check right before writing: the file may have appeared while Argon2
	// was running.
	if err := checkOutputPath(req.carrier, req.output, req.overwrite); err != nil {
		return hideOutcome{}, err
	}
	if err := lib.SaveImage(res.Stego, req.output); err != nil {
		return hideOutcome{}, err
	}
	return hideOutcome{output: req.output, derive: res.DeriveDuration}, nil
}

// revealForm is what the user has typed into the Reveal view.
type revealForm struct {
	Stego string
	Seed  string
}

// revealRequest is a validated revealForm; Seed is a copy owned by the request.
type revealRequest struct {
	stego string
	seed  []byte
}

func (f revealForm) request() (revealRequest, error) {
	stego := strings.TrimSpace(f.Stego)
	if stego == "" {
		return revealRequest{}, errors.New("choose an image to reveal")
	}
	if f.Seed == "" {
		return revealRequest{}, errors.New("enter the seed")
	}
	return revealRequest{stego: stego, seed: []byte(f.Seed)}, nil
}

// reveal loads the stego image and recovers its secret. The caller owns both
// req.seed and the returned plaintext, and wipes them.
func reveal(ctx context.Context, req revealRequest) ([]byte, error) {
	img, err := lib.LoadImage(req.stego)
	if err != nil {
		return nil, err
	}
	res, err := app.RevealHandler{}.Handle(ctx, app.RevealQuery{Stego: img, Seed: req.seed})
	if err != nil {
		return nil, err
	}
	return res.Plaintext, nil
}

// checkOutputPath refuses to write over the carrier, and refuses to clobber any
// existing file unless overwrite is set. The write itself is atomic, so this
// guards intent, not integrity.
func checkOutputPath(inPath, outPath string, overwrite bool) error {
	if outPath == "" {
		return errors.New("choose where to save the output image")
	}
	if sameFile(inPath, outPath) {
		return errors.New("the output must differ from the carrier image")
	}
	if overwrite {
		return nil
	}
	switch _, err := os.Stat(outPath); {
	case err == nil:
		return fmt.Errorf("%s already exists; tick \"Overwrite\" to replace it", outPath)
	case errors.Is(err, os.ErrNotExist):
		return nil
	default:
		return fmt.Errorf("stat output: %w", err)
	}
}

// sameFile reports whether two paths name the same location, comparing
// absolute cleaned paths. It doesn't resolve symlinks: it catches the common
// in==out mistake rather than acting as a security boundary.
func sameFile(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return absA == absB
}

// Command hidden hides an encrypted secret inside a PNG image, and reveals
// it again, using a passphrase-derived key for both the encryption and the
// pixel positions the secret is scattered across.
package main

import (
	"crypto/subtle"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/term"

	"github.com/theskyinflames/hidden/lib"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) < 1 {
		printUsage()
		return 2
	}

	switch args[0] {
	case "hide":
		return runHide(args[1:])
	case "reveal":
		return runReveal(args[1:])
	case "-h", "--help", "help":
		printUsage()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", args[0])
		printUsage()
		return 2
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, `hidden hides an encrypted secret inside a PNG image.

Usage:
  hidden hide    -in <image> -out <image.png> -text-file <path>
                 [-argon-memory MiB] [-argon-time N] [-argon-threads N] [-force]
  hidden reveal  -in <image.png> [-out <path>] [-force]

The secret comes from -text-file. The inline -text flag exists for quick
testing only and requires -unsafe-text, since it leaks the secret into shell
history and the process list.

Output is written atomically and never overwrites an existing file (or the
input) unless you pass -force.

The seed (passphrase) is always entered interactively and never accepted as
a flag or environment variable, so it never ends up in shell history.

The Argon2id parameters used by hide are stored in the image, so reveal needs
no flags — it always derives keys with the params the image was made with.
Raise -argon-memory/-argon-time for a stronger key (hide prints how long
derivation took, so you can tune it to your hardware).`)
}

func runHide(args []string) int {
	fs := flag.NewFlagSet("hide", flag.ContinueOnError)
	in := fs.String("in", "", "carrier image path (PNG or JPEG); output is always PNG")
	out := fs.String("out", "", "output PNG path")
	text := fs.String("text", "", "secret text inline; leaks into shell history/process list, so it requires -unsafe-text. Prefer -text-file")
	textFile := fs.String("text-file", "", "path to a file containing the secret text")
	unsafeText := fs.Bool("unsafe-text", false, "acknowledge that -text exposes the secret in shell history and the process list")
	force := fs.Bool("force", false, "overwrite -out if it already exists")

	def := lib.DefaultKDFParams()
	argonMemMiB := fs.Uint("argon-memory", uint(def.Memory)/1024, "Argon2id memory in MiB")
	argonTime := fs.Uint("argon-time", uint(def.Time), "Argon2id passes (higher = slower, stronger)")
	argonThreads := fs.Uint("argon-threads", uint(def.Threads), "Argon2id parallelism (lanes)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *in == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "ERROR: -in and -out are required")
		fs.Usage()
		return 2
	}
	if err := checkOutputPath(*in, *out, *force); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}

	params, err := argonParamsFromFlags(*argonMemMiB, *argonTime, *argonThreads)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 2
	}

	if err := checkTextSource(*text, *unsafeText); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 2
	}

	secret, err := readSecretText(*text, *textFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}
	defer lib.Wipe(secret)
	if len(secret) == 0 {
		fmt.Fprintln(os.Stderr, "ERROR: secret text is empty")
		return 1
	}

	seed, err := promptSeed(true)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}
	defer lib.Wipe(seed)

	img, err := lib.LoadImage(*in)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}

	salt, err := lib.GenerateSalt()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}
	header := lib.DefaultHeader()
	header.Params = params
	start := time.Now()
	encKey, permKey, err := lib.DeriveKeys(seed, salt, header.Params)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}
	defer lib.Wipe(encKey)
	defer lib.Wipe(permKey)
	fmt.Fprintf(os.Stderr, "key derivation took %s (argon2id memory=%d MiB time=%d threads=%d)\n",
		time.Since(start).Round(time.Millisecond), params.Memory/1024, params.Time, params.Threads)
	aad, err := lib.AssociatedData(header, salt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}
	nonce, ciphertext, err := lib.Encrypt(encKey, secret, aad)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}

	if err := lib.Embed(img, header, salt, permKey, nonce, ciphertext); err != nil {
		if errors.Is(err, lib.ErrCapacity) {
			fmt.Fprintf(os.Stderr, "ERROR: carrier image is too small for this secret (max %d bytes at this resolution); use a larger image\n", lib.Capacity(img))
			return 1
		}
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}

	if err := lib.SaveImage(img, *out); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}

	fmt.Printf("secret hidden in %s\n", *out)
	return 0
}

func runReveal(args []string) int {
	fs := flag.NewFlagSet("reveal", flag.ContinueOnError)
	in := fs.String("in", "", "stego PNG image path")
	out := fs.String("out", "", "write revealed text to this file instead of stdout")
	force := fs.Bool("force", false, "overwrite -out if it already exists")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *in == "" {
		fmt.Fprintln(os.Stderr, "ERROR: -in is required")
		fs.Usage()
		return 2
	}
	if *out != "" {
		if err := checkOutputPath(*in, *out, *force); err != nil {
			fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
			return 1
		}
	}

	seed, err := promptSeed(false)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}
	defer lib.Wipe(seed)

	img, err := lib.LoadImage(*in)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}

	header, salt, err := lib.ExtractHeaderAndSalt(img)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}
	encKey, permKey, err := lib.DeriveKeys(seed, salt, header.Params)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}
	defer lib.Wipe(encKey)
	defer lib.Wipe(permKey)

	nonce, ciphertext, err := lib.ExtractPayload(img, permKey)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}

	aad, err := lib.AssociatedData(header, salt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}
	plaintext, err := lib.Decrypt(encKey, nonce, ciphertext, aad)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}
	defer lib.Wipe(plaintext)

	if *out != "" {
		if err := lib.WriteFileAtomic(*out, plaintext, 0o600); err != nil {
			fmt.Fprintf(os.Stderr, "ERROR: write output: %s\n", err)
			return 1
		}
		fmt.Printf("secret written to %s\n", *out)
		return 0
	}

	if _, err := os.Stdout.Write(plaintext); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: write output: %s\n", err)
		return 1
	}
	fmt.Println()
	return 0
}

// maxArgonMemoryMiB caps -argon-memory so the MiB→KiB conversion can't
// overflow uint32 and a typo can't demand an absurd allocation. 4 GiB is far
// beyond any sensible interactive setting.
const maxArgonMemoryMiB = 4096

// argonParamsFromFlags turns the user-facing -argon-* flags (memory in MiB,
// threads as a small count) into validated lib.KDFParams (memory in KiB). It
// bounds-checks before conversion so bad input yields a clear error rather
// than an overflow or a downstream panic.
func argonParamsFromFlags(memMiB, timePasses, threads uint) (lib.KDFParams, error) {
	if memMiB < 1 || memMiB > maxArgonMemoryMiB {
		return lib.KDFParams{}, fmt.Errorf("-argon-memory must be between 1 and %d MiB, got %d", maxArgonMemoryMiB, memMiB)
	}
	if threads < 1 || threads > 255 {
		return lib.KDFParams{}, fmt.Errorf("-argon-threads must be between 1 and 255, got %d", threads)
	}
	params := lib.KDFParams{
		Time:    uint32(timePasses),
		Memory:  uint32(memMiB) * 1024,
		Threads: uint8(threads),
		KeyLen:  lib.DefaultKDFParams().KeyLen,
	}
	if err := params.Validate(); err != nil {
		return lib.KDFParams{}, err
	}
	return params, nil
}

// checkOutputPath guards the destructive footguns around -out: it refuses to
// write output on top of the input file (which would destroy the only carrier
// or the stego image), and refuses to clobber any existing file unless force
// is set. The actual write is atomic (temp + rename), so this is only about
// intent, not integrity.
func checkOutputPath(inPath, outPath string, force bool) error {
	if sameFile(inPath, outPath) {
		return fmt.Errorf("-out (%s) must differ from -in", outPath)
	}
	if force {
		return nil
	}
	switch _, err := os.Stat(outPath); {
	case err == nil:
		return fmt.Errorf("%s already exists; pass -force to overwrite", outPath)
	case errors.Is(err, os.ErrNotExist):
		return nil
	default:
		return fmt.Errorf("stat output: %w", err)
	}
}

// sameFile reports whether two paths refer to the same location, comparing
// absolute cleaned paths. It doesn't resolve symlinks, so it's a best-effort
// guard against the common in==out mistake rather than a security boundary.
func sameFile(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return absA == absB
}

// checkTextSource refuses the inline -text flag unless the user has explicitly
// acknowledged its risk with -unsafe-text. -text is convenient for testing but
// leaves the plaintext secret in shell history and the process list — exactly
// what a wallet tool must not do by default — so -text-file is the supported
// path.
func checkTextSource(text string, unsafeText bool) error {
	if text != "" && !unsafeText {
		return errors.New("-text exposes the secret in shell history and the process list; " +
			"use -text-file instead, or pass -unsafe-text to override")
	}
	return nil
}

func readSecretText(text, textFile string) ([]byte, error) {
	switch {
	case text != "" && textFile != "":
		return nil, errors.New("specify only one of -text or -text-file")
	case text != "":
		return []byte(text), nil
	case textFile != "":
		data, err := os.ReadFile(textFile)
		if err != nil {
			return nil, fmt.Errorf("read text file: %w", err)
		}
		return stripOneTrailingNewline(data), nil
	default:
		return nil, errors.New("specify the secret with -text or -text-file")
	}
}

// stripOneTrailingNewline removes exactly one trailing line ending — "\r\n",
// "\n", or a lone "\r" — and nothing else. A text editor almost always appends
// a single newline to a seed file, so removing it avoids a corrupt secret;
// preserving everything else (further newlines, trailing spaces) means an
// intentionally whitespace-bearing seed survives verbatim. The previous
// TrimRight("\n") both left a CRLF's "\r" inside the secret and swallowed
// multiple trailing newlines.
func stripOneTrailingNewline(data []byte) []byte {
	if n := len(data); n > 0 && data[n-1] == '\n' {
		data = data[:n-1]
	}
	if n := len(data); n > 0 && data[n-1] == '\r' {
		data = data[:n-1]
	}
	return data
}

// promptSeed reads the seed from the controlling terminal with echo
// disabled. It is always interactive: accepting it as a flag or env var
// would leak it into shell history and the process list.
//
// The seed is returned as []byte (never converted to an immutable string) so
// the caller can lib.Wipe it after use. The confirmation copy is wiped here,
// and the seed is wiped before any error return so it never lingers.
func promptSeed(confirm bool) ([]byte, error) {
	fmt.Fprint(os.Stderr, "Enter seed: ")
	seed, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return nil, fmt.Errorf("read seed: %w", err)
	}
	if len(seed) == 0 {
		return nil, errors.New("seed must not be empty")
	}

	if confirm {
		fmt.Fprint(os.Stderr, "Confirm seed: ")
		confirmation, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			lib.Wipe(seed)
			return nil, fmt.Errorf("read seed confirmation: %w", err)
		}
		defer lib.Wipe(confirmation)
		if subtle.ConstantTimeCompare(seed, confirmation) != 1 {
			lib.Wipe(seed)
			return nil, errors.New("seeds do not match")
		}
	}

	return seed, nil
}

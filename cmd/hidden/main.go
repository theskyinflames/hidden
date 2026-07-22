// Command hidden hides an encrypted secret inside a PNG image, and reveals
// it again, using a passphrase-derived key for both the encryption and the
// pixel positions the secret is scattered across.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"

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
  hidden hide    -in <image> -out <image.png> (-text <secret> | -text-file <path>)
  hidden reveal  -in <image.png> [-out <path>]

The seed (passphrase) is always entered interactively and never accepted as
a flag or environment variable, so it never ends up in shell history.`)
}

func runHide(args []string) int {
	fs := flag.NewFlagSet("hide", flag.ContinueOnError)
	in := fs.String("in", "", "carrier image path (PNG or JPEG); output is always PNG")
	out := fs.String("out", "", "output PNG path")
	text := fs.String("text", "", "secret text (visible in shell history/process list; prefer -text-file)")
	textFile := fs.String("text-file", "", "path to a file containing the secret text")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *in == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "ERROR: -in and -out are required")
		fs.Usage()
		return 2
	}

	secret, err := readSecretText(*text, *textFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}
	if len(secret) == 0 {
		fmt.Fprintln(os.Stderr, "ERROR: secret text is empty")
		return 1
	}

	seed, err := promptSeed(true)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}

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
	encKey, permKey, err := lib.DeriveKeys(seed, salt, header.Params)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}
	nonce, ciphertext, err := lib.Encrypt(encKey, secret)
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
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *in == "" {
		fmt.Fprintln(os.Stderr, "ERROR: -in is required")
		fs.Usage()
		return 2
	}

	seed, err := promptSeed(false)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}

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

	nonce, ciphertext, err := lib.ExtractPayload(img, permKey)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}

	plaintext, err := lib.Decrypt(encKey, nonce, ciphertext)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %s\n", err)
		return 1
	}

	if *out != "" {
		if err := os.WriteFile(*out, plaintext, 0o600); err != nil {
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
		return bytes.TrimRight(data, "\n"), nil
	default:
		return nil, errors.New("specify the secret with -text or -text-file")
	}
}

// promptSeed reads the seed from the controlling terminal with echo
// disabled. It is always interactive: accepting it as a flag or env var
// would leak it into shell history and the process list.
func promptSeed(confirm bool) (string, error) {
	fmt.Fprint(os.Stderr, "Enter seed: ")
	seed, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("read seed: %w", err)
	}
	if len(seed) == 0 {
		return "", errors.New("seed must not be empty")
	}

	if confirm {
		fmt.Fprint(os.Stderr, "Confirm seed: ")
		confirmation, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", fmt.Errorf("read seed confirmation: %w", err)
		}
		if !bytes.Equal(seed, confirmation) {
			return "", errors.New("seeds do not match")
		}
	}

	return string(seed), nil
}

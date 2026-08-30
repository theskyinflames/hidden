package specdecoder

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Vector is one entry of spec-vectors/vectors.json.
type Vector struct {
	ID          string `json:"id"`
	File        string `json:"file"`
	SHA256      string `json:"sha256"`
	Description string `json:"description"`
	Expect      string `json:"expect"` // "success" | "failure"
	PassHex     string `json:"passphraseHex"`
	SecretHex   string `json:"secretHex"`
}

type manifest struct {
	FormatVersion uint8    `json:"formatVersion"`
	Vectors       []Vector `json:"vectors"`
}

// Result is the outcome of checking one vector.
type Result struct {
	Vector    Vector
	OK        bool
	Recovered int   // bytes recovered, for a success vector
	Err       error // why it failed, or the rejection a failure vector produced
}

// LoadVectors reads the manifest in dir.
func LoadVectors(dir string) ([]Vector, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "vectors.json"))
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("parse vectors.json: %w", err)
	}
	if len(m.Vectors) == 0 {
		return nil, fmt.Errorf("no vectors in %s", dir)
	}
	return m.Vectors, nil
}

// CheckVector decodes one vector with this spec-only decoder and reports
// whether it behaved as the manifest requires: a success vector must yield
// exactly SecretHex, a failure vector must be rejected.
func CheckVector(dir string, v Vector) Result {
	res := Result{Vector: v}

	data, err := os.ReadFile(filepath.Join(dir, v.File))
	if err != nil {
		res.Err = err
		return res
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != v.SHA256 {
		res.Err = fmt.Errorf("file has been modified since it was generated")
		return res
	}
	pass, err := hex.DecodeString(v.PassHex)
	if err != nil {
		res.Err = fmt.Errorf("bad passphraseHex: %w", err)
		return res
	}

	got, decErr := Decode(data, pass)

	if v.Expect == "failure" {
		if decErr == nil {
			res.Err = fmt.Errorf("expected rejection, but decoding succeeded")
			return res
		}
		res.OK, res.Err = true, decErr
		return res
	}

	if decErr != nil {
		res.Err = decErr
		return res
	}
	want, err := hex.DecodeString(v.SecretHex)
	if err != nil {
		res.Err = fmt.Errorf("bad secretHex: %w", err)
		return res
	}
	if !bytes.Equal(got, want) {
		res.Err = fmt.Errorf("recovered %d bytes, want %d", len(got), len(want))
		return res
	}
	res.OK, res.Recovered = true, len(got)
	return res
}

// CheckAll runs every vector in dir.
func CheckAll(dir string) ([]Result, error) {
	vectors, err := LoadVectors(dir)
	if err != nil {
		return nil, err
	}
	results := make([]Result, 0, len(vectors))
	for _, v := range vectors {
		results = append(results, CheckVector(dir, v))
	}
	return results, nil
}

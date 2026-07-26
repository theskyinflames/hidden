package lib_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/theskyinflames/hidden/internal/lib"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	testCases := []struct {
		name      string
		plaintext []byte
	}{
		{name: "Empty", plaintext: []byte{}},
		{name: "Short", plaintext: []byte("hello")},
		{name: "ExactlyOneBlock", plaintext: make([]byte, 64)},
		{name: "SeedPhraseSized", plaintext: []byte("abandon ability able about above absent absorb abstract absurd abuse access accident")},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			salt, err := lib.GenerateSalt()
			require.NoError(t, err)
			encKey, _, err := lib.DeriveKeys([]byte("correct horse battery staple"), salt, fastKDFParams())
			require.NoError(t, err)

			nonce, ciphertext, err := lib.Encrypt(encKey, tc.plaintext, nil)
			require.NoError(t, err)

			got, err := lib.Decrypt(encKey, nonce, ciphertext, nil)
			require.NoError(t, err)
			require.Equal(t, tc.plaintext, got)
		})
	}
}

func TestDecryptWrongKeyFails(t *testing.T) {
	t.Parallel()

	salt, err := lib.GenerateSalt()
	require.NoError(t, err)
	encKey, _, err := lib.DeriveKeys([]byte("right seed"), salt, fastKDFParams())
	require.NoError(t, err)

	nonce, ciphertext, err := lib.Encrypt(encKey, []byte("top secret"), nil)
	require.NoError(t, err)

	wrongKey, _, err := lib.DeriveKeys([]byte("wrong seed"), salt, fastKDFParams())
	require.NoError(t, err)

	_, err = lib.Decrypt(wrongKey, nonce, ciphertext, nil)
	require.ErrorIs(t, err, lib.ErrWrongSeed)
}

func TestDecryptRejectsTamperedAssociatedData(t *testing.T) {
	t.Parallel()

	salt, err := lib.GenerateSalt()
	require.NoError(t, err)
	encKey, _, err := lib.DeriveKeys([]byte("seed"), salt, fastKDFParams())
	require.NoError(t, err)

	aad, err := lib.AssociatedData(lib.DefaultHeader(), salt)
	require.NoError(t, err)
	nonce, ciphertext, err := lib.Encrypt(encKey, []byte("bound to the header"), aad)
	require.NoError(t, err)

	// Same key, but AAD from a header with different (tampered) params.
	tampered := lib.DefaultHeader()
	tampered.Params.Time++
	tamperedAAD, err := lib.AssociatedData(tampered, salt)
	require.NoError(t, err)

	_, err = lib.Decrypt(encKey, nonce, ciphertext, tamperedAAD)
	require.ErrorIs(t, err, lib.ErrWrongSeed)

	// The original AAD still opens it, confirming the failure was the AAD.
	got, err := lib.Decrypt(encKey, nonce, ciphertext, aad)
	require.NoError(t, err)
	require.Equal(t, []byte("bound to the header"), got)
}

func TestDeriveKeysAreSaltDependent(t *testing.T) {
	t.Parallel()

	saltA, err := lib.GenerateSalt()
	require.NoError(t, err)
	saltB, err := lib.GenerateSalt()
	require.NoError(t, err)

	encKeyA, permKeyA, err := lib.DeriveKeys([]byte("same seed"), saltA, fastKDFParams())
	require.NoError(t, err)
	encKeyB, permKeyB, err := lib.DeriveKeys([]byte("same seed"), saltB, fastKDFParams())
	require.NoError(t, err)

	require.NotEqual(t, encKeyA, encKeyB)
	require.NotEqual(t, permKeyA, permKeyB)
	require.NotEqual(t, encKeyA, permKeyA, "encryption and permutation keys must be independent")
}

func TestDeriveKeysDeterministic(t *testing.T) {
	t.Parallel()

	salt, err := lib.GenerateSalt()
	require.NoError(t, err)

	encKey1, permKey1, err := lib.DeriveKeys([]byte("stable seed"), salt, fastKDFParams())
	require.NoError(t, err)
	encKey2, permKey2, err := lib.DeriveKeys([]byte("stable seed"), salt, fastKDFParams())
	require.NoError(t, err)

	require.Equal(t, encKey1, encKey2)
	require.Equal(t, permKey1, permKey2)
}

func TestDefaultKDFParamsAreValid(t *testing.T) {
	t.Parallel()

	p := lib.DefaultKDFParams()
	require.NoError(t, p.Validate())
	// H4: defaults raised to wallet-grade memory. This locks the floor so a
	// future edit can't quietly weaken it back below 256 MiB.
	require.GreaterOrEqual(t, p.Memory, uint32(256*1024), "default Argon2 memory should be >= 256 MiB")

	// One real derivation with the production defaults, proving they work end
	// to end rather than only passing Validate.
	salt, err := lib.GenerateSalt()
	require.NoError(t, err)
	encKey, permKey, err := lib.DeriveKeys([]byte("default-params seed"), salt, p)
	require.NoError(t, err)
	require.Len(t, encKey, 32)
	require.Len(t, permKey, 32)
	require.NotEqual(t, encKey, permKey)
}

func TestKDFParamsValidateRejectsBadParams(t *testing.T) {
	t.Parallel()

	base := lib.DefaultKDFParams()
	testCases := []struct {
		name   string
		params lib.KDFParams
	}{
		{"zero time", lib.KDFParams{Time: 0, Memory: base.Memory, Threads: base.Threads, KeyLen: base.KeyLen}},
		{"zero threads", lib.KDFParams{Time: base.Time, Memory: base.Memory, Threads: 0, KeyLen: base.KeyLen}},
		{"memory below 8*threads", lib.KDFParams{Time: base.Time, Memory: 8*4 - 1, Threads: 4, KeyLen: base.KeyLen}},
		{"short key", lib.KDFParams{Time: base.Time, Memory: base.Memory, Threads: base.Threads, KeyLen: 8}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Error(t, tc.params.Validate())
		})
	}
}

func TestDeriveKeysRejectsInvalidParams(t *testing.T) {
	t.Parallel()

	salt, err := lib.GenerateSalt()
	require.NoError(t, err)
	_, _, err = lib.DeriveKeys([]byte("seed"), salt, lib.KDFParams{Time: 0, Memory: 8 * 1024, Threads: 1, KeyLen: 32})
	require.Error(t, err)
}

func TestWipeZeroesSlice(t *testing.T) {
	t.Parallel()

	b := []byte("super secret seed phrase")
	lib.Wipe(b)
	require.Equal(t, make([]byte, len(b)), b)

	require.NotPanics(t, func() { lib.Wipe(nil) })
	require.NotPanics(t, func() { lib.Wipe([]byte{}) })
}

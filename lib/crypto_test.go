package lib_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/theskyinflames/hidden/lib"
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
			encKey, _, err := lib.DeriveKeys("correct horse battery staple", salt, lib.DefaultKDFParams())
			require.NoError(t, err)

			nonce, ciphertext, err := lib.Encrypt(encKey, tc.plaintext)
			require.NoError(t, err)

			got, err := lib.Decrypt(encKey, nonce, ciphertext)
			require.NoError(t, err)
			require.Equal(t, tc.plaintext, got)
		})
	}
}

func TestDecryptWrongKeyFails(t *testing.T) {
	t.Parallel()

	salt, err := lib.GenerateSalt()
	require.NoError(t, err)
	encKey, _, err := lib.DeriveKeys("right seed", salt, lib.DefaultKDFParams())
	require.NoError(t, err)

	nonce, ciphertext, err := lib.Encrypt(encKey, []byte("top secret"))
	require.NoError(t, err)

	wrongKey, _, err := lib.DeriveKeys("wrong seed", salt, lib.DefaultKDFParams())
	require.NoError(t, err)

	_, err = lib.Decrypt(wrongKey, nonce, ciphertext)
	require.ErrorIs(t, err, lib.ErrWrongSeed)
}

func TestDeriveKeysAreSaltDependent(t *testing.T) {
	t.Parallel()

	saltA, err := lib.GenerateSalt()
	require.NoError(t, err)
	saltB, err := lib.GenerateSalt()
	require.NoError(t, err)

	encKeyA, permKeyA, err := lib.DeriveKeys("same seed", saltA, lib.DefaultKDFParams())
	require.NoError(t, err)
	encKeyB, permKeyB, err := lib.DeriveKeys("same seed", saltB, lib.DefaultKDFParams())
	require.NoError(t, err)

	require.NotEqual(t, encKeyA, encKeyB)
	require.NotEqual(t, permKeyA, permKeyB)
	require.NotEqual(t, encKeyA, permKeyA, "encryption and permutation keys must be independent")
}

func TestDeriveKeysDeterministic(t *testing.T) {
	t.Parallel()

	salt, err := lib.GenerateSalt()
	require.NoError(t, err)

	encKey1, permKey1, err := lib.DeriveKeys("stable seed", salt, lib.DefaultKDFParams())
	require.NoError(t, err)
	encKey2, permKey2, err := lib.DeriveKeys("stable seed", salt, lib.DefaultKDFParams())
	require.NoError(t, err)

	require.Equal(t, encKey1, encKey2)
	require.Equal(t, permKey1, permKey2)
}

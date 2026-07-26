package lib

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestMatchLSBInvariants checks the two properties LSB matching must hold for
// every channel value and target bit: the low bit ends up equal to the target,
// and the value never moves by more than 1 (so the change stays visually
// invisible).
func TestMatchLSBInvariants(t *testing.T) {
	t.Parallel()

	signer, err := newLSBSigner()
	require.NoError(t, err)

	for v := 0; v <= 255; v++ {
		for _, bit := range []byte{0, 1} {
			pix := []byte{byte(v)}
			matchLSB(pix, 0, bit, signer)

			require.Equal(t, bit, pix[0]&1, "value %d bit %d: low bit must equal target", v, bit)
			diff := int(pix[0]) - v
			require.GreaterOrEqual(t, diff, -1, "value %d bit %d: change below -1", v, bit)
			require.LessOrEqual(t, diff, 1, "value %d bit %d: change above +1", v, bit)
		}
	}
}

// TestMatchLSBBoundariesForceInward confirms the clamped directions: 0 can only
// go up, 255 can only go down.
func TestMatchLSBBoundariesForceInward(t *testing.T) {
	t.Parallel()

	signer, err := newLSBSigner()
	require.NoError(t, err)

	low := []byte{0}
	matchLSB(low, 0, 1, signer) // low bit 0 -> want 1, must go up
	require.Equal(t, byte(1), low[0])

	high := []byte{255}
	matchLSB(high, 0, 0, signer) // low bit 1 -> want 0, must go down
	require.Equal(t, byte(254), high[0])
}

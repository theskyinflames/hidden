package specdecoder_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/theskyinflames/hidden/spike/specdecoder"
)

const vectorsDir = "../../spec-vectors"

// TestSpecDecoder checks SPEC.md itself: the decoder under test is written from
// the specification text and shares no code with internal/lib.
//
// Together with internal/app.TestSpecVectors it closes a loop. A format change
// in internal/lib breaks that test, because the committed vectors stop decoding.
// Regenerating the vectors fixes it and breaks this one instead, because the new
// vectors no longer match the specification. The only route back to green is to
// update SPEC.md and this decoder — so the document cannot quietly fall behind
// the implementation.
func TestSpecDecoder(t *testing.T) {
	t.Parallel()

	vectors, err := specdecoder.LoadVectors(vectorsDir)
	require.NoError(t, err)
	require.NotEmpty(t, vectors)

	for _, v := range vectors {
		t.Run(v.ID, func(t *testing.T) {
			t.Parallel()

			res := specdecoder.CheckVector(vectorsDir, v)
			if v.Expect == "failure" {
				assert.True(t, res.OK, "vector must be rejected (%s): %v", v.Description, res.Err)
				return
			}
			require.True(t, res.OK, "vector must decode (%s): %v", v.Description, res.Err)
			assert.Positive(t, res.Recovered)
		})
	}
}

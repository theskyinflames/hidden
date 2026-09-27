package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestDockerfileAssetListMatchesAllowlist keeps the image and the server from
// drifting apart.
//
// The Dockerfile copies an allowlist of files into the runtime image, and
// newSite refuses to start unless every name in assetNames is present. If the
// two lists disagree the image either omits a file the server demands — so the
// container crash-loops on first boot — or ships one that is never served.
// Neither failure is visible until something is deployed, which is exactly the
// kind of drift worth catching in a unit test.
func TestDockerfileAssetListMatchesAllowlist(t *testing.T) {
	t.Parallel()

	dockerfile, err := os.ReadFile(filepath.Join("..", "..", "Dockerfile"))
	require.NoError(t, err)

	const marker = `ASSETS="`
	_, rest, found := strings.Cut(string(dockerfile), marker)
	require.True(t, found, "Dockerfile no longer declares %s...\"", marker)

	list, _, found := strings.Cut(rest, `"`)
	require.True(t, found, "unterminated %s in Dockerfile", marker)

	require.ElementsMatch(t, assetNames, strings.Fields(list),
		"the Dockerfile's ASSETS list and assetNames in site.go must name the same files")
}

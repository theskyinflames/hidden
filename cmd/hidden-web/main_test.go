package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResolvePort(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		flagPort   int
		env        string
		wantPort   int
		wantSource string
		wantErr    bool
	}{
		{name: "default when neither is set", wantPort: defaultPort, wantSource: "default"},
		{name: "env when no flag", env: "9000", wantPort: 9000, wantSource: "PORT environment variable"},
		{name: "flag beats env", flagPort: 3000, env: "9000", wantPort: 3000, wantSource: "-port flag"},
		{name: "flag when env is empty", flagPort: 3000, wantPort: 3000, wantSource: "-port flag"},
		{name: "env is trimmed", env: " 9000 ", wantPort: 9000, wantSource: "PORT environment variable"},
		{name: "blank env falls through to default", env: "   ", wantPort: defaultPort, wantSource: "default"},
		{name: "highest valid port", flagPort: 65535, wantPort: 65535, wantSource: "-port flag"},

		{name: "non-numeric env", env: "http", wantErr: true},
		{name: "env out of range", env: "70000", wantErr: true},
		{name: "negative env", env: "-1", wantErr: true},
		{name: "zero env is rejected, not treated as unset", env: "0", wantErr: true},
		{name: "flag out of range", flagPort: 65536, wantErr: true},
		{name: "negative flag", flagPort: -8080, wantErr: true},
		{name: "invalid flag is not rescued by a valid env", flagPort: 70000, env: "9000", wantErr: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			port, source, err := resolvePort(tc.flagPort, tc.env)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantPort, port)
			require.Equal(t, tc.wantSource, source)
		})
	}
}

func TestValidatePort(t *testing.T) {
	t.Parallel()

	require.Error(t, validatePort(0), "port 0 would bind an unpredictable ephemeral port")
	require.NoError(t, validatePort(1))
	require.NoError(t, validatePort(65535))
	require.Error(t, validatePort(65536))
}

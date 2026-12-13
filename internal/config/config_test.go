package config

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
)

func TestLoadPrecedence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("logging:\n  level: warn\n"), 0o600))

	tests := []struct {
		name        string
		args        []string
		environment string
		want        string
	}{
		{name: "defaults", want: "info"},
		{name: "file", args: []string{"--config", path}, want: "warn"},
		{
			name:        "environment",
			args:        []string{"--config", path},
			environment: "error",
			want:        "error",
		},
		{
			name:        "flag",
			args:        []string{"--config", path, "--log-level", "debug"},
			environment: "error",
			want:        "debug",
		},
		{
			name:        "explicit empty flag",
			args:        []string{"--log-level="},
			environment: "error",
			want:        "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Do not run in parallel: environment is process-global.
			t.Setenv(envPrefix+"LOGGING__LEVEL", tt.environment)
			if tt.environment == "" {
				require.NoError(t, os.Unsetenv(envPrefix+"LOGGING__LEVEL"))
			}
			var got Config
			cmd := &cli.Command{
				Flags: Flags(),
				Action: func(_ context.Context, cmd *cli.Command) error {
					var err error
					got, err = Load(cmd)
					return err
				},
			}
			require.NoError(t, cmd.Run(t.Context(), append([]string{"service"}, tt.args...)))
			assert.Equal(t, tt.want, got.Logging.Level)
		})
	}
}

func TestLoadFileErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	for _, contents := range []string{"logging: [", ""} {
		if contents != "" {
			require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))
		} else {
			require.NoError(t, os.Remove(path))
		}
		cmd := &cli.Command{
			Flags: Flags(),
			Action: func(_ context.Context, cmd *cli.Command) error {
				_, err := Load(cmd)
				return err
			},
		}
		err := cmd.Run(t.Context(), []string{"service", "--config", path})
		require.ErrorContains(t, err, "load configuration file")
	}
}

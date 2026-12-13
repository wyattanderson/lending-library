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
	contents := "logging:\n  level: warn\nhttp:\n  listen: localhost:9000\n"
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))

	tests := []struct {
		name        string
		args        []string
		environment string
		listenEnv   string
		want        string
		wantListen  string
	}{
		{name: "defaults", want: "info", wantListen: "127.0.0.1:8080"},
		{
			name:       "file",
			args:       []string{"--config", path},
			want:       "warn",
			wantListen: "localhost:9000",
		},
		{
			name:        "environment",
			args:        []string{"--config", path},
			environment: "error",
			listenEnv:   "localhost:9001",
			want:        "error",
			wantListen:  "localhost:9001",
		},
		{
			name:        "flag",
			args:        []string{"--config", path, "--log-level", "debug", "--listen", ":9002"},
			environment: "error",
			listenEnv:   "localhost:9001",
			want:        "debug",
			wantListen:  ":9002",
		},
		{
			name:        "explicit empty flag",
			args:        []string{"--log-level=", "--listen="},
			environment: "error",
			listenEnv:   "localhost:9001",
			want:        "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Do not run in parallel: environment is process-global.
			for key, value := range map[string]string{
				"LOGGING__LEVEL": tt.environment,
				"HTTP__LISTEN":   tt.listenEnv,
			} {
				t.Setenv(envPrefix+key, value)
				if value == "" {
					require.NoError(t, os.Unsetenv(envPrefix+key))
				}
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
			assert.Equal(t, tt.wantListen, got.HTTP.Listen)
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

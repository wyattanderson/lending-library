package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
)

var testApp = App{Name: "test-server"}

func TestLoadPrecedence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	contents := "logging:\n  level: warn\nhttp:\n  listen: localhost:9000\ndatabase:\n  path: file.db\nproduction: false\ntracing: true\n"
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))

	tests := []struct {
		name         string
		args         []string
		environment  string
		listenEnv    string
		databaseEnv  string
		prodEnv      string
		tracingEnv   string
		want         string
		wantListen   string
		wantDatabase string
		wantProd     bool
		wantTracing  bool
	}{
		{
			name:         "defaults",
			want:         "info",
			wantListen:   "127.0.0.1:8080",
			wantDatabase: "test-server.db",
			wantProd:     true,
		},
		{
			name:         "file",
			args:         []string{"--config", path},
			want:         "warn",
			wantListen:   "localhost:9000",
			wantDatabase: "file.db",
			wantTracing:  true,
		},
		{
			name:         "environment",
			args:         []string{"--config", path},
			environment:  "error",
			listenEnv:    "localhost:9001",
			databaseEnv:  "env.db",
			prodEnv:      "true",
			tracingEnv:   "false",
			want:         "error",
			wantListen:   "localhost:9001",
			wantDatabase: "env.db",
			wantProd:     true,
		},
		{
			name: "flag",
			args: []string{
				"--config",
				path,
				"--log-level",
				"debug",
				"--listen",
				":9002",
				"--production=false",
				"--trace",
			},
			environment:  "error",
			listenEnv:    "localhost:9001",
			prodEnv:      "true",
			tracingEnv:   "false",
			want:         "debug",
			wantTracing:  true,
			wantListen:   ":9002",
			wantDatabase: "file.db",
		},
		{
			name: "explicit defaults override environment and file",
			args: []string{
				"--config", path,
				"--database-path", "test-server.db",
				"--http.listen", "127.0.0.1:8080",
				"--logging.level", "info",
				"--production",
				"--tracing=false",
			},
			databaseEnv:  "env.db",
			want:         "info",
			wantListen:   "127.0.0.1:8080",
			wantDatabase: "test-server.db",
			wantProd:     true,
		},
		{
			name:         "explicit empty flag",
			args:         []string{"--log-level=", "--listen="},
			environment:  "error",
			listenEnv:    "localhost:9001",
			want:         "",
			wantDatabase: "test-server.db",
			wantProd:     true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Do not run in parallel: environment is process-global.
			for key, value := range map[string]string{
				"LOGGING__LEVEL": tt.environment,
				"HTTP__LISTEN":   tt.listenEnv,
				"DATABASE__PATH": tt.databaseEnv,
				"PRODUCTION":     tt.prodEnv,
				"TRACING":        tt.tracingEnv,
			} {
				t.Setenv("TEST_SERVER_"+key, value)
				if value == "" {
					require.NoError(t, os.Unsetenv("TEST_SERVER_"+key))
				}
			}
			var got Config
			cmd := &cli.Command{
				Flags: testApp.flags(),
				Action: func(_ context.Context, cmd *cli.Command) error {
					var err error
					got, err = testApp.load(cmd)
					return err
				},
			}
			require.NoError(t, cmd.Run(t.Context(), append([]string{"service"}, tt.args...)))
			assert.Equal(t, tt.want, got.Logging.Level)
			assert.Equal(t, tt.wantListen, got.HTTP.Listen)
			assert.Equal(t, tt.wantDatabase, got.Database.Path)
			assert.Equal(t, tt.wantProd, got.Production)
			assert.Equal(t, tt.wantTracing, got.Tracing)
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
			Flags: testApp.flags(),
			Action: func(_ context.Context, cmd *cli.Command) error {
				_, err := testApp.load(cmd)
				return err
			},
		}
		err := cmd.Run(t.Context(), []string{"service", "--config", path})
		require.ErrorContains(t, err, "load configuration file")
	}
}

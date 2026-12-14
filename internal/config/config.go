// Package config loads settings from defaults, YAML, environment, and flags.
package config

import (
	"fmt"
	"strings"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/cliflagv3"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
	"github.com/urfave/cli/v3"
)

const envPrefix = "LENDING_LIBRARY_"

// Config contains service settings.
type Config struct {
	Database   Database `koanf:"database"`
	HTTP       HTTP     `koanf:"http"`
	Logging    Logging  `koanf:"logging"`
	Production bool     `koanf:"production"`
	Tracing    bool     `koanf:"tracing"`
}

// Database identifies the SQLite file managed by Atlas.
type Database struct {
	Path string `koanf:"path"`
}

// HTTP configures the HTTP listener.
type HTTP struct {
	Listen string `koanf:"listen"`
}

// Logging configures structured application logs.
type Logging struct {
	Level string `koanf:"level"`
}

// Flags returns settings flags for the serve command.
func Flags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "config", Usage: "path to a YAML configuration file"},
		&cli.StringFlag{
			Name:    "database.path",
			Aliases: []string{"database-path"},
			Value:   "lending-library.db",
			Usage:   "path to the SQLite database",
		},
		&cli.StringFlag{
			Name:    "http.listen",
			Aliases: []string{"listen"},
			Value:   "127.0.0.1:8080",
			Usage:   "HTTP listen address (host:port)",
		},
		&cli.StringFlag{
			Name:    "logging.level",
			Aliases: []string{"log-level"},
			Value:   "info",
			Usage:   "log level: debug, info, warn, error",
		},
		&cli.BoolFlag{
			Name:  "production",
			Value: true,
			Usage: "require bundled GraphQL query IDs and disable GraphiQL",
		},
		&cli.BoolFlag{
			Name:    "tracing",
			Aliases: []string{"trace"},
			Usage:   "send traces to the local OTel Desktop Viewer",
		},
	}
}

// Load merges defaults < optional YAML < environment < explicitly set flags.
func Load(cmd *cli.Command) (Config, error) {
	k := koanf.New(".")
	if path := cmd.String("config"); path != "" {
		if err := k.Load(file.Provider(path), yaml.Parser()); err != nil {
			return Config{}, fmt.Errorf("load configuration file: %w", err)
		}
	}
	if err := k.Load(env.Provider(".", env.Opt{
		Prefix: envPrefix,
		TransformFunc: func(key, value string) (string, any) {
			key = strings.ToLower(strings.TrimPrefix(key, envPrefix))
			return strings.ReplaceAll(key, "__", "."), value
		},
	}), nil); err != nil {
		return Config{}, fmt.Errorf("load environment: %w", err)
	}
	// cliflagv3 treats "global" as unprefixed. Reuse the parsed flags without
	// the command path so their names match the YAML and environment keys.
	flags := &cli.Command{Name: "global", Flags: cmd.Flags}
	if err := k.Load(
		cliflagv3.ProviderWithConfig(flags, ".", &cliflagv3.Config{KeyMap: k}),
		nil,
	); err != nil {
		return Config{}, fmt.Errorf("load flags: %w", err)
	}
	var cfg Config
	if err := k.Unmarshal("", &cfg); err != nil {
		return Config{}, fmt.Errorf("decode configuration: %w", err)
	}
	return cfg, nil
}

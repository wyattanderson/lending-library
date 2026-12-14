// Package config loads settings from defaults, YAML, environment, and flags.
package config

import (
	"fmt"
	"strings"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/confmap"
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
		&cli.StringFlag{Name: "listen", Usage: "HTTP listen address (host:port)"},
		&cli.StringFlag{Name: "log-level", Usage: "log level: debug, info, warn, error"},
		&cli.BoolFlag{
			Name:  "production",
			Value: true,
			Usage: "require bundled GraphQL query IDs and disable GraphiQL",
		},
		&cli.BoolFlag{Name: "trace", Usage: "send traces to the local OTel Desktop Viewer"},
	}
}

// Load merges defaults < optional YAML < environment < explicitly set flags.
func Load(cmd *cli.Command) (Config, error) {
	k := koanf.New(".")
	if err := k.Load(
		confmap.Provider(map[string]any{
			"database.path": "lending-library.db",
			"http.listen":   "127.0.0.1:8080",
			"logging.level": "info",
			"production":    true,
			"tracing":       false,
		}, "."),
		nil,
	); err != nil {
		return Config{}, fmt.Errorf("load defaults: %w", err)
	}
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
	for flag, key := range map[string]string{
		"listen":     "http.listen",
		"log-level":  "logging.level",
		"production": "production",
		"trace":      "tracing",
	} {
		if cmd.IsSet(flag) {
			if err := k.Set(key, cmd.Value(flag)); err != nil {
				return Config{}, fmt.Errorf("load flag %s: %w", flag, err)
			}
		}
	}
	var cfg Config
	if err := k.Unmarshal("", &cfg); err != nil {
		return Config{}, fmt.Errorf("decode configuration: %w", err)
	}
	return cfg, nil
}

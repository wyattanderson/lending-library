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

const envPrefix = "GO_SERVICE_TEMPLATE_"

// Config contains service settings.
type Config struct {
	Logging Logging `koanf:"logging"`
}

// Logging configures structured application logs.
type Logging struct {
	Level string `koanf:"level"`
}

// Flags returns settings flags for the serve command.
func Flags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "config", Usage: "path to a YAML configuration file"},
		&cli.StringFlag{Name: "log-level", Usage: "log level: debug, info, warn, error"},
	}
}

// Load merges defaults < optional YAML < environment < explicitly set flags.
func Load(cmd *cli.Command) (Config, error) {
	k := koanf.New(".")
	if err := k.Load(
		confmap.Provider(map[string]any{"logging.level": "info"}, "."),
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
	if cmd.IsSet("log-level") {
		if err := k.Set("logging.level", cmd.String("log-level")); err != nil {
			return Config{}, fmt.Errorf("load flags: %w", err)
		}
	}
	var cfg Config
	if err := k.Unmarshal("", &cfg); err != nil {
		return Config{}, fmt.Errorf("decode configuration: %w", err)
	}
	return cfg, nil
}

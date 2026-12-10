package config

import (
	"crypto/tls"
	_ "embed"
	"os"
	"path/filepath"

	"github.com/knadh/koanf/parsers/toml"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/providers/structs"

	"github.com/nikimonax/go-smart-meets/internal/shared/koanf"
	"github.com/nikimonax/go-smart-meets/internal/shared/validate"
)

// TODO: take from metadata
const AppName = "smart-meets"

//go:embed default.config.toml
var defaultConfig []byte

type TLSConfig struct {
	Enabled  bool `koanf:"enabled"`
	Insecure bool `koanf:"insecure"`
	// TODO: possible server CA & client certs
}

func (cfg *TLSConfig) Build() *tls.Config {
	return &tls.Config{
		InsecureSkipVerify: cfg.Insecure,
		MinVersion:         tls.VersionTLS12,
	}

}

type ServerConfig struct {
	Address string `koanf:"address" validate:"required,hostname_port"`

	TLS TLSConfig `koanf:"tls"`
}

type Config struct {
	Server ServerConfig `koanf:"server"`
}

func (cfg *Config) Validate() error {
	return validate.Struct(cfg)
}

func NewDefaultConfig() *Config {
	return &Config{
		Server: ServerConfig{
			TLS: TLSConfig{
				Enabled:  true,
				Insecure: false,
			},
		},
	}
}

func DefaultConfigLocation() (string, error) {
	configDir, err := os.UserConfigDir()

	if err != nil {
		return "", err
	}

	return filepath.Join(configDir, AppName, "config.toml"), nil

}

func LoadConfig(filePath string) (*Config, error) {
	k := koanf.New(".")

	if err := k.Load(structs.Provider(NewDefaultConfig(), "koanf"), nil); err != nil {
		return nil, err
	}

	if err := k.Load(file.Provider(filePath), toml.Parser()); err != nil {
		return nil, err
	}

	var cfg Config

	if err := k.Unmarshal("", &cfg); err != nil {
		return nil, err
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func EnsureConfig(filePath string) (*Config, error) {
	cfg, err := LoadConfig(filePath)

	if err == nil {
		return cfg, nil
	}

	if !os.IsNotExist(err) {
		return nil, err
	}

	configDir := filepath.Dir(filePath)

	if err := os.MkdirAll(configDir, 0755); err != nil {
		return nil, err
	}

	if err := os.WriteFile(filePath, defaultConfig, 0644); err != nil {
		return nil, err
	}

	return LoadConfig(filePath)
}

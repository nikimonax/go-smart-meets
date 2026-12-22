package config

import (
	"crypto/tls"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/knadh/koanf/parsers/toml"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/providers/structs"
	"github.com/knadh/koanf/v2"

	"github.com/nikimonax/go-smart-meets/internal/shared/metainfo"
	"github.com/nikimonax/go-smart-meets/internal/shared/validate"
)

//go:embed default.config.toml
var defaultConfig []byte

const DefaultExpiryMargin = 30 * time.Second

type TLSConfig struct {
	Enabled  bool `koanf:"enabled"`
	Insecure bool `koanf:"insecure"`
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

type AuthConfig struct {
	ExpiryMargin time.Duration `koanf:"expiry_margin" validate:"required,gt=0"`
}

type Config struct {
	Server ServerConfig `koanf:"server"`
	Auth   AuthConfig   `koanf:"auth"`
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
		Auth: AuthConfig{
			ExpiryMargin: DefaultExpiryMargin,
		},
	}
}

func DefaultConfigLocation() (string, error) {
	configDir, err := os.UserConfigDir()

	if err != nil {
		return "", err
	}

	return filepath.Join(configDir, metainfo.AppName, "config.toml"), nil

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

	fmt.Fprintf(
		os.Stderr,
		"note: default config created at %s, review it before use.\n",
		filePath,
	)

	return LoadConfig(filePath)
}

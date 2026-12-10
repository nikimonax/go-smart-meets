package config

import (
	"fmt"
	"net/url"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/providers/structs"

	"github.com/nikimonax/go-smart-meets/internal/shared/koanf"
	"github.com/nikimonax/go-smart-meets/internal/shared/validate"
)

type ListenConfig struct {
	Host string `koanf:"host" validate:"required,hostname_rfc1123|ip"`
	Port int    `koanf:"port" validate:"required,port"`
}

func (cfg *ListenConfig) Address() string {
	return fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
}

type DatabaseConfig struct {
	Host    string `koanf:"host"    validate:"required,hostname_rfc1123|ip"`
	Port    int    `koanf:"port"    validate:"required,port"`
	User    string `koanf:"user"`
	Pass    string `koanf:"pass"`
	Name    string `koanf:"name"    validate:"required"`
	Migrate bool   `koanf:"migrate"`
}

func (cfg *DatabaseConfig) URL() *url.URL {
	var user *url.Userinfo

	if cfg.User != "" {
		if cfg.Pass != "" {
			user = url.UserPassword(cfg.User, cfg.Pass)
		} else {
			user = url.User(cfg.User)
		}
	}

	return &url.URL{
		Scheme: "postgres",
		Host:   fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		User:   user,
		Path:   cfg.Name,
	}

}

type Config struct {
	HTTP     ListenConfig   `koanf:"http"`
	GRPC     ListenConfig   `koanf:"grpc"`
	Database DatabaseConfig `koanf:"database"`
}

func (cfg *Config) Validate() error {
	return validate.Struct(cfg)
}

func NewDefaultConfig() *Config {
	return &Config{
		HTTP: ListenConfig{
			Host: "localhost",
			Port: 8080,
		},
		GRPC: ListenConfig{
			Host: "localhost",
			Port: 8081,
		},
	}
}

func LoadConfig(filePath string) (*Config, error) {
	k := koanf.New(".")

	if err := k.Load(structs.Provider(NewDefaultConfig(), "koanf"), nil); err != nil {
		return nil, err
	}

	if err := k.Load(file.Provider(filePath), yaml.Parser()); err != nil {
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

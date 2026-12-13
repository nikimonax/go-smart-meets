package config

import (
	"context"
	"fmt"
	"net/url"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/providers/structs"

	"github.com/nikimonax/go-smart-meets/internal/shared/koanf"
	"github.com/nikimonax/go-smart-meets/internal/shared/validate"
)

const (
	// TODO: take from metadata
	AppID = "go-smart-meets"

	DefaultS3Region = "us-east-1"
	DefaultS3Bucket = "go-smart-meets"
)

type ListenConfig struct {
	Host string `koanf:"host" validate:"required,hostname_rfc1123|ip"`
	Port int    `koanf:"port" validate:"required,port"`
}

func (cfg *ListenConfig) Address() string {
	return fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
}

type HTTPClientConfig struct {
	BaseURL string `koanf:"base_url" validate:"required,http_url"`
}

func (cfg *HTTPClientConfig) URL() *url.URL {
	u, err := url.Parse(cfg.BaseURL)

	if err != nil {
		// BaseURL must be already validated using go-playground/validate
		panic(err)
	}

	return u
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

type S3Config struct {
	HTTPClientConfig `koanf:",squash"`

	AccessKey    string `koanf:"access_key"`
	SecretKey    string `koanf:"secret_key"`
	Region       string `koanf:"region"         validate:"required"`
	Bucket       string `koanf:"bucket"         validate:"required"`
	UsePathStyle bool   `koanf:"use_path_style"`
}

func (cfg *S3Config) ToAWS() (aws.Config, error) {
	var loadOpts = [](func(*config.LoadOptions) error){
		config.WithAppID(AppID),
		config.WithBaseEndpoint(cfg.BaseURL),
	}

	if cfg.Region != "" {
		loadOpts = append(loadOpts, config.WithRegion(cfg.Region))
	}

	if cfg.AccessKey != "" && cfg.SecretKey != "" {
		creds := credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, "")
		loadOpts = append(loadOpts, config.WithCredentialsProvider(creds))
	}

	return config.LoadDefaultConfig(context.Background(), loadOpts...)
}

type WhisperConfig struct {
	HTTPClientConfig `koanf:",squash"`
}

type LLMConfig struct {
	HTTPClientConfig `koanf:",squash"`

	Model string `koanf:"model"`
}

type Config struct {
	HTTP     ListenConfig   `koanf:"http"`
	GRPC     ListenConfig   `koanf:"grpc"`
	Database DatabaseConfig `koanf:"database"`
	S3       S3Config       `koanf:"s3"`
	Whisper  WhisperConfig  `koanf:"whisper"`
	LLM      LLMConfig      `koanf:"llm"`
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
		S3: S3Config{
			Region: DefaultS3Region,
			Bucket: DefaultS3Bucket,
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

package config

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/providers/structs"
	"github.com/knadh/koanf/v2"

	"github.com/nikimonax/go-smart-meets/internal/shared/metainfo"
	"github.com/nikimonax/go-smart-meets/internal/shared/validate"
)

const (
	DefaultLoggingEnv   = "dev"
	DefaultLoggingLevel = "info"

	DefaultS3Region = "us-east-1"
	DefaultS3Bucket = metainfo.AppName

	DefaultCacheDB = 0

	DefaultAccessTokenTTL  = 15 * time.Minute
	DefaultRefreshTokenTTL = 30 * 24 * time.Hour

	DefaultOrphanCleanupInterval  = time.Hour
	DefaultOrphanCleanupOlderThan = time.Hour * 24

	DefaultMeetingProcessTimeout = time.Hour

	DefaultJobMaxAttempts = 25

	DefaultUploadMaxSize = 200 << 20 // 200 MiB

	DefaultSpeechBaseURL = "http://localhost:9003"
)

// ListenConfig is the host/port pair a server listens on.
type ListenConfig struct {
	Host string `koanf:"host" validate:"required,hostname_rfc1123|ip"`
	Port int    `koanf:"port" validate:"required,port"`
}

func (cfg *ListenConfig) Address() string {
	return fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
}

// HTTPClientConfig is the base URL of an external HTTP API.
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

type LoggingConfig struct {
	// Env selects the logging format: "dev" is human-readable, "prod" is JSON.
	Env   string `koanf:"env"   validate:"required,oneof=dev prod"`
	Level string `koanf:"level" validate:"required,oneof=debug info warn error"`
}

func (cfg *LoggingConfig) IsProduction() bool {
	return cfg.Env == "prod"
}

func (cfg *LoggingConfig) SlogLevel() slog.Level {
	var level slog.Level

	if err := level.UnmarshalText([]byte(strings.ToLower(cfg.Level))); err != nil {
		panic(fmt.Sprintf("invalid logging level %q: %v", cfg.Level, err))
	}

	return level
}

// DatabaseConfig is the PostgreSQL connection settings.
type DatabaseConfig struct {
	Host string `koanf:"host" validate:"required,hostname_rfc1123|ip"`
	Port int    `koanf:"port" validate:"required,port"`
	User string `koanf:"user"`
	Pass string `koanf:"pass"`
	Name string `koanf:"name" validate:"required"`
	// Migrate runs database migrations on startup.
	Migrate bool `koanf:"migrate"`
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

	AccessKey string `koanf:"access_key"`
	SecretKey string `koanf:"secret_key"`
	Region    string `koanf:"region"     validate:"required"`
	Bucket    string `koanf:"bucket"     validate:"required"`
	// UsePathStyle enables path-style addressing (bucket in the URL path),
	// required by MinIO/RustFS-like storage.
	UsePathStyle bool `koanf:"use_path_style"`
}

func (cfg *S3Config) ToAWS() (aws.Config, error) {
	var loadOpts = [](func(*config.LoadOptions) error){
		config.WithAppID(metainfo.AppName),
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

type SpeechConfig struct {
	HTTPClientConfig `koanf:",squash"`

	// Mock selects the mock speech client instead of a real speech
	// recognition backend, so no actual transcription is performed.
	Mock bool `koanf:"mock"`
}

type LLMConfig struct {
	HTTPClientConfig `koanf:",squash"`

	// Mock selects the mock summary client instead of a real LLM backend,
	// so no actual summarization is performed.
	Mock   bool   `koanf:"mock"`
	APIKey string `koanf:"api_key"`
	Model  string `koanf:"model"   validate:"required"`
}

type CacheConfig struct {
	Host string `koanf:"host" validate:"required,hostname_rfc1123|ip"`
	Port int    `koanf:"port" validate:"required,port"`
	User string `koanf:"user"`
	Pass string `koanf:"pass"`
	DB   int    `koanf:"db"   validate:"gte=0"`
}

func (cfg *CacheConfig) Address() string {
	return fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
}

type AuthConfig struct {
	JWTSecret string `koanf:"jwt_secret" validate:"required"`
	// AccessTokenTTL is the lifetime of a JWT access token.
	AccessTokenTTL time.Duration `koanf:"access_token_ttl" validate:"required"`
	// RefreshTokenTTL is the lifetime of a refresh token.
	RefreshTokenTTL time.Duration `koanf:"refresh_token_ttl" validate:"required"`
}

type UploadsConfig struct {
	// MaxSize is the maximum accepted audio upload size in bytes.
	MaxSize int64 `koanf:"max_size" validate:"required,gt=0"`
}

type JobConfig struct {
	// MaxAttempts is the number of job attempts before it is considered
	// failed; 0 falls back to the queue default (25).
	MaxAttempts int `koanf:"max_attempts" validate:"gte=0"`

	// Timeout is the maximum time a single job attempt is allowed to run
	// before River cancels its context and the attempt fails (subject to
	// retries); 0 falls back to the queue default (1 minute).
	Timeout time.Duration `koanf:"timeout" validate:"gte=0"`
}

type PeriodicJobConfig struct {
	JobConfig `koanf:",squash"`

	Interval time.Duration `koanf:"interval" validate:"required"`
	// RunOnStart runs the job once immediately on startup.
	RunOnStart bool `koanf:"run_on_start"`
}

// MeetingProcessConfig configures the background worker that processes
// uploaded meeting audio.
type MeetingProcessConfig struct {
	JobConfig `koanf:",squash"`
}

// OrphanCleanupConfig deletes uploaded files not linked to any meeting.
type OrphanCleanupConfig struct {
	PeriodicJobConfig `koanf:",squash"`

	// OlderThan is the minimum age of a file to be removed.
	OlderThan time.Duration `koanf:"older_than"`
}

type JobsConfig struct {
	OrphanCleanup  OrphanCleanupConfig  `koanf:"orphan_cleanup"`
	MeetingProcess MeetingProcessConfig `koanf:"meeting_process"`
}

type Config struct {
	HTTP     ListenConfig   `koanf:"http"`
	GRPC     ListenConfig   `koanf:"grpc"`
	Logging  LoggingConfig  `koanf:"logging"`
	Database DatabaseConfig `koanf:"database"`
	Cache    CacheConfig    `koanf:"cache"`
	S3       S3Config       `koanf:"s3"`
	Speech   SpeechConfig   `koanf:"speech"`
	LLM      LLMConfig      `koanf:"llm"`
	Auth     AuthConfig     `koanf:"auth"`
	Uploads  UploadsConfig  `koanf:"uploads"`
	Jobs     JobsConfig     `koanf:"jobs"`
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
		Logging: LoggingConfig{
			Env:   DefaultLoggingEnv,
			Level: DefaultLoggingLevel,
		},
		Cache: CacheConfig{
			DB: DefaultCacheDB,
		},
		S3: S3Config{
			Region: DefaultS3Region,
			Bucket: DefaultS3Bucket,
		},
		Speech: SpeechConfig{
			HTTPClientConfig: HTTPClientConfig{
				BaseURL: DefaultSpeechBaseURL,
			},
		},
		Auth: AuthConfig{
			AccessTokenTTL:  DefaultAccessTokenTTL,
			RefreshTokenTTL: DefaultRefreshTokenTTL,
		},
		Uploads: UploadsConfig{
			MaxSize: DefaultUploadMaxSize,
		},
		Jobs: JobsConfig{
			MeetingProcess: MeetingProcessConfig{
				JobConfig: JobConfig{
					MaxAttempts: DefaultJobMaxAttempts,
					Timeout:     DefaultMeetingProcessTimeout,
				},
			},
			OrphanCleanup: OrphanCleanupConfig{
				PeriodicJobConfig: PeriodicJobConfig{
					JobConfig: JobConfig{
						MaxAttempts: DefaultJobMaxAttempts,
					},
					Interval:   DefaultOrphanCleanupInterval,
					RunOnStart: true,
				},
				OlderThan: DefaultOrphanCleanupOlderThan,
			},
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

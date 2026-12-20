package module

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go/logging"
	"go.uber.org/fx"

	"github.com/nikimonax/go-smart-meets/internal/impl/object"
	"github.com/nikimonax/go-smart-meets/internal/server/config"
)

// depends on *config.Config
func ObjectStorageModule() fx.Option {
	return fx.Module(
		"object-storage",
		fx.Provide(
			provideS3Client,
			provideS3ObjectStorage,
		),
		fx.Invoke(
			registerBucketCheck,
		),
	)
}

func provideS3Client(
	cfg *config.Config,
	logger *slog.Logger,
) (*s3.Client, error) {
	awsCfg, err := cfg.S3.ToAWS()

	if err != nil {
		return nil, err
	}

	logger = logger.With(
		"module", "object",
		"package", "aws-sdk",
	)

	// verbose SDK request/response logging only makes sense on debug level
	var logMode aws.ClientLogMode

	if cfg.Logging.SlogLevel() <= slog.LevelDebug {
		logMode = aws.LogRequest | aws.LogResponse
	}

	return s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.UsePathStyle = cfg.S3.UsePathStyle
		o.Logger = logging.LoggerFunc(func(
			classification logging.Classification,
			format string, v ...interface{},
		) {
			msg := fmt.Sprintf(format, v...)
			switch classification {
			case logging.Warn:
				logger.Warn(msg)
			default:
				logger.Debug(msg)
			}
		})
		o.ClientLogMode = logMode
	}), nil
}

func provideS3ObjectStorage(cfg *config.Config, client *s3.Client) *object.S3ObjectStorage {
	return object.NewS3ObjectStorage(client, object.S3ObjectStorageConfig{
		Bucket: cfg.S3.Bucket,
	})
}

func registerBucketCheck(
	lc fx.Lifecycle,
	logger *slog.Logger,
	cfg *config.Config,
	storage *object.S3ObjectStorage,
) {
	lc.Append(fx.StartHook(func(ctx context.Context) error {
		if err := storage.EnsureBucketExists(ctx); err != nil {
			return err
		}

		logger.Info(
			"object storage connected",
			"module", "object",
			"url", cfg.S3.BaseURL,
		)

		return nil
	}))
}

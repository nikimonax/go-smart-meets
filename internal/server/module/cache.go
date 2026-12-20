package module

import (
	"context"
	"log/slog"

	"github.com/redis/go-redis/v9"
	"go.uber.org/fx"

	"github.com/nikimonax/go-smart-meets/internal/server/config"
	"github.com/nikimonax/go-smart-meets/internal/shared/metainfo"
)

func CacheModule() fx.Option {
	return fx.Module(
		"cache",
		fx.Provide(provideRedisClient),
		fx.Invoke(registerRedisClientLifecycle),
	)
}

func provideRedisClient(
	cfg *config.Config,
) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:       cfg.Cache.Address(),
		ClientName: metainfo.AppName,
		Username:   cfg.Cache.User,
		Password:   cfg.Cache.Pass,
		DB:         cfg.Cache.DB,
	})
}

func registerRedisClientLifecycle(
	lc fx.Lifecycle,
	logger *slog.Logger,
	cfg *config.Config,
	client *redis.Client,
) {
	lc.Append(fx.StartHook(func(ctx context.Context) error {
		if err := client.Ping(ctx).Err(); err != nil {
			return err
		}

		logger.Info(
			"cache connected",
			"module", "cache",
			"address", cfg.Cache.Address(),
		)

		return nil
	}))

	lc.Append(fx.StopHook(client.Close))
}

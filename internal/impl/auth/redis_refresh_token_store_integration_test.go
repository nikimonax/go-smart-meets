//go:build integration

// Integration tests for the refresh token store: they talk to a real
// Valkey (Redis-compatible) container.

package auth_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
	"testing"
	"time"

	"uuid"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/impl/auth"
)

var (
	redisOnce   sync.Once
	redisClient *redis.Client
	redisError  error
)

// newClient lazily starts a shared valkey container and hands out a client.
func newClient(t *testing.T) *redis.Client {
	t.Helper()

	testcontainers.SkipIfProviderIsNotHealthy(t)

	redisOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()

		container, err := testcontainers.GenericContainer(
			ctx,
			testcontainers.GenericContainerRequest{
				ContainerRequest: testcontainers.ContainerRequest{
					Image:        "valkey/valkey:9.2-alpine3.24",
					ExposedPorts: []string{"6379/tcp"},
					WaitingFor:   wait.ForListeningPort("6379/tcp"),
				},
				Started: true,
			},
		)
		if err != nil {
			redisError = fmt.Errorf("start valkey container: %w", err)
			return
		}

		host, err := container.Host(ctx)
		if err != nil {
			redisError = fmt.Errorf("valkey host: %w", err)
			return
		}

		port, err := container.MappedPort(ctx, "6379/tcp")
		if err != nil {
			redisError = fmt.Errorf("valkey port: %w", err)
			return
		}

		client := redis.NewClient(&redis.Options{
			Addr: fmt.Sprintf("%s:%s", host, port.Port()),
		})

		// the container reports the listening port before it accepts
		// queries
		for {
			if err := client.Ping(ctx).Err(); err == nil {
				break
			}

			if ctx.Err() != nil {
				redisError = fmt.Errorf("valkey ready: %w", ctx.Err())
				return
			}

			time.Sleep(500 * time.Millisecond)
		}

		redisClient = client
	})

	if redisError != nil {
		t.Fatalf("valkey setup failed: %v", redisError)
	}

	return redisClient
}

// rawKey reproduces the storage key for a token, so the tests can inspect
// or corrupt the stored values directly.
func rawKey(token string) string {
	digest := sha256.Sum256([]byte(token))

	return "refresh_token:" + hex.EncodeToString(digest[:])
}

func newToken() string {
	return "token-" + uuid.New().String()
}

func TestRedisRefreshTokenStore(t *testing.T) {
	ctx := context.Background()

	client := newClient(t)
	store := auth.NewRedisRefreshTokenStore(client)

	userID := domain.NewUserID()
	token := newToken()

	// a token that was never saved is not found
	_, err := store.Get(ctx, token)
	assert.ErrorIs(t, err, interfaces.ErrNotFound)

	require.NoError(t, store.Save(ctx, token, userID, time.Minute))

	got, err := store.Get(ctx, token)
	require.NoError(t, err)
	assert.Equal(t, userID, got, "Get returns the saved user")

	// Get does not consume the token
	got, err = store.Get(ctx, token)
	require.NoError(t, err)
	assert.Equal(t, userID, got)

	// another token is independent
	other := newToken()
	require.NoError(t, store.Save(ctx, other, domain.NewUserID(), time.Minute))
	require.NoError(t, store.Delete(ctx, other))

	got, err = store.Get(ctx, token)
	require.NoError(t, err)
	assert.Equal(t, userID, got)

	require.NoError(t, store.Delete(ctx, token))

	_, err = store.Get(ctx, token)
	assert.ErrorIs(t, err, interfaces.ErrNotFound)

	// deleting a missing token is a no-op
	require.NoError(t, store.Delete(ctx, token))
}

func TestRedisRefreshTokenStoreTake(t *testing.T) {
	ctx := context.Background()

	client := newClient(t)
	store := auth.NewRedisRefreshTokenStore(client)

	userID := domain.NewUserID()
	token := newToken()

	require.NoError(t, store.Save(ctx, token, userID, time.Minute))

	got, err := store.Take(ctx, token)
	require.NoError(t, err)
	assert.Equal(t, userID, got)

	// Take revokes the token: it is gone afterwards
	_, err = store.Get(ctx, token)
	assert.ErrorIs(t, err, interfaces.ErrNotFound)

	_, err = store.Take(ctx, token)
	assert.ErrorIs(t, err, interfaces.ErrNotFound)
}

func TestRedisRefreshTokenStoreTakeIsAtomic(t *testing.T) {
	ctx := context.Background()

	client := newClient(t)
	store := auth.NewRedisRefreshTokenStore(client)

	userID := domain.NewUserID()
	token := newToken()

	require.NoError(t, store.Save(ctx, token, userID, time.Minute))

	// two concurrent refreshes race for the same token: GETDEL makes
	// the read-and-revoke atomic, so exactly one of them wins
	const racers = 8

	results := make(chan error, racers)
	winners := make(chan domain.UserID, racers)

	var wg sync.WaitGroup

	for range racers {
		wg.Add(1)

		go func() {
			defer wg.Done()

			id, err := store.Take(ctx, token)
			if err != nil {
				results <- err
			} else {
				winners <- id
			}
		}()
	}

	wg.Wait()
	close(results)
	close(winners)

	assert.Len(t, winners, 1, "exactly one request receives the user ID")

	for id := range winners {
		assert.Equal(t, userID, id)
	}

	for err := range results {
		assert.ErrorIs(t, err, interfaces.ErrNotFound)
	}
}

func TestRedisRefreshTokenStoreTTL(t *testing.T) {
	ctx := context.Background()

	client := newClient(t)
	store := auth.NewRedisRefreshTokenStore(client)

	userID := domain.NewUserID()
	token := newToken()

	require.NoError(t, store.Save(ctx, token, userID, 500*time.Millisecond))

	got, err := store.Get(ctx, token)
	require.NoError(t, err)
	assert.Equal(t, userID, got)

	time.Sleep(700 * time.Millisecond)

	_, err = store.Get(ctx, token)
	assert.ErrorIs(t, err, interfaces.ErrNotFound)
}

func TestRedisRefreshTokenStoreCorruptedValue(t *testing.T) {
	ctx := context.Background()

	client := newClient(t)
	store := auth.NewRedisRefreshTokenStore(client)

	token := newToken()

	// the stored value is not a usable UUID: the store must not report
	// the token as missing, since that would mean it can be replayed
	require.NoError(t, client.Set(ctx, rawKey(token), "not-a-uuid", time.Minute).Err())

	_, err := store.Get(ctx, token)
	assert.NotErrorIs(t, err, interfaces.ErrNotFound)
}

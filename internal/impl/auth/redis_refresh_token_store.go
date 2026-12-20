package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
	"uuid"

	"github.com/redis/go-redis/v9"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

// RedisRefreshTokenStore stores refresh tokens in Valkey (Redis-compatible).
type RedisRefreshTokenStore struct {
	client *redis.Client

	keyPrefix string
}

func NewRedisRefreshTokenStore(client *redis.Client) *RedisRefreshTokenStore {
	return &RedisRefreshTokenStore{
		client:    client,
		keyPrefix: "refresh_token:",
	}
}

// key hashes the token before use as a key, so that a leaked storage dump
// does not expose usable refresh tokens.
func (store *RedisRefreshTokenStore) key(token string) string {
	digest := sha256.Sum256([]byte(token))

	return store.keyPrefix + hex.EncodeToString(digest[:])
}

// Save implements [interfaces.RefreshTokenStore].
func (store *RedisRefreshTokenStore) Save(
	ctx context.Context,
	token string,
	userID domain.UserID,
	ttl time.Duration,
) error {
	return store.client.Set(ctx, store.key(token), userID.String(), ttl).Err()
}

// Get implements [interfaces.RefreshTokenStore].
func (store *RedisRefreshTokenStore) Get(ctx context.Context, token string) (domain.UserID, error) {
	value, err := store.client.Get(ctx, store.key(token)).Result()

	if err != nil {
		if errors.Is(err, redis.Nil) {
			return domain.UserID{}, interfaces.ErrNotFound
		}

		return domain.UserID{}, err
	}

	id, err := uuid.Parse(value)

	if err != nil {
		return domain.UserID{}, err
	}

	return id, nil
}

// Take implements [interfaces.RefreshTokenStore]. GETDEL makes the
// read-and-revoke atomic, so a refresh token cannot be replayed by two
// concurrent requests: only one of them receives the user ID.
func (store *RedisRefreshTokenStore) Take(
	ctx context.Context,
	token string,
) (domain.UserID, error) {
	value, err := store.client.GetDel(ctx, store.key(token)).Result()

	if err != nil {
		if errors.Is(err, redis.Nil) {
			return domain.UserID{}, interfaces.ErrNotFound
		}

		return domain.UserID{}, err
	}

	id, err := uuid.Parse(value)

	if err != nil {
		return domain.UserID{}, err
	}

	return id, nil
}

// Delete implements [interfaces.RefreshTokenStore].
func (store *RedisRefreshTokenStore) Delete(ctx context.Context, token string) error {
	return store.client.Del(ctx, store.key(token)).Err()
}

var _ interfaces.RefreshTokenStore = (*RedisRefreshTokenStore)(nil)

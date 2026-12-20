package server_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nikimonax/go-smart-meets/internal/server"
	"github.com/nikimonax/go-smart-meets/internal/server/config"
)

// TestNewBuild checks that the fx application builds: the whole dependency
// graph resolves and all constructors and invocations run without errors.
//
// External services are not required here: database, cache and object storage
// clients connect lazily, i.e. only in start hooks.
func TestNewBuild(t *testing.T) {
	cfg := config.NewDefaultConfig()
	cfg.Database.Host = "localhost"
	cfg.Database.Port = 5432
	cfg.Database.Name = "postgres"
	cfg.Cache.Host = "localhost"
	cfg.Cache.Port = 6379
	cfg.S3.BaseURL = "http://localhost:9000"
	cfg.Whisper.BaseURL = "http://localhost:9003"
	cfg.LLM.BaseURL = "http://localhost:9004/v1"
	cfg.LLM.Model = "test-model"
	cfg.Auth.JWTSecret = "test-secret"

	require.NoError(t, cfg.Validate())

	app := server.New(cfg)

	require.NoError(t, app.Err(), "fx app build failed")
}

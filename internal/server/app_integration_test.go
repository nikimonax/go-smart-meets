//go:build integration

package server_test

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/compose"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/nikimonax/go-smart-meets/internal/server"
	"github.com/nikimonax/go-smart-meets/internal/server/config"
)

// TestAppStartStop is an integration test: it brings up the compose stack
// from the repository (postgres, valkey, rustfs) with testcontainers, starts
// the full application against it and stops it again.
//
// The test is skipped if docker is not running.
func TestAppStartStop(t *testing.T) {
	testcontainers.SkipIfProviderIsNotHealthy(t)

	// The stack is parameterized the same way docker-compose.yaml is from
	// .env, with the credentials matching the ones set in the config below.
	dockerCompose, err := compose.NewDockerComposeWith(
		compose.WithStackFiles("../../docker-compose.yaml"),
	)

	require.NoError(t, err, "compose stack creation failed")

	stack := dockerCompose.WithEnv(map[string]string{
		"DATABASE_PORT":          "5432",
		"DATABASE_USER":          "postgres",
		"DATABASE_PASS":          "postgres",
		"DATABASE_NAME":          "postgres",
		"RUSTFS_PORT":            "9000",
		"RUSTFS_CONSOLE_ADDRESS": "9001",
		"RUSTFS_ACCESS_KEY":      "rustfsadmin",
		"RUSTFS_SECRET_KEY":      "rustfsadmin",
		"VALKEY_PORT":            "6379",
		"VALKEY_ADMIN_PORT":      "9002",
		"VALKEY_PASSWORD":        "valkeyadmin",
	}).
		// valkey has its own healthcheck, covered by compose.Wait(true),
		// the other services are waited on manually
		WaitForService("postgres", wait.ForListeningPort("5432/tcp")).
		WaitForService("rustfs", wait.ForListeningPort("9000/tcp"))

	upCtx, upCancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer upCancel()

	err = stack.Up(upCtx, compose.Wait(true))

	require.NoError(t, err, "compose stack up failed")

	t.Cleanup(func() {
		downCtx, downCancel := context.WithTimeout(context.Background(), time.Minute)
		defer downCancel()

		_ = stack.Down(downCtx, compose.RemoveOrphans(true))
		_ = dockerCompose.Close()
	})

	cfg := config.NewDefaultConfig()
	cfg.Database.Host = serviceHost(t, stack, "postgres")
	cfg.Database.Port = servicePort(t, stack, "postgres", "5432/tcp")
	cfg.Database.User = "postgres"
	cfg.Database.Pass = "postgres"
	cfg.Database.Name = "postgres"
	cfg.Database.Migrate = true
	cfg.Cache.Host = serviceHost(t, stack, "valkey")
	cfg.Cache.Port = servicePort(t, stack, "valkey", "6379/tcp")
	cfg.Cache.Pass = "valkeyadmin"
	cfg.S3.BaseURL = fmt.Sprintf(
		"http://%s",
		serviceAddress(t, stack, "rustfs", "9000/tcp"),
	)
	cfg.S3.AccessKey = "rustfsadmin"
	cfg.S3.SecretKey = "rustfsadmin"
	cfg.S3.UsePathStyle = true
	cfg.Whisper.BaseURL = "http://localhost:9003"
	cfg.LLM.BaseURL = "http://localhost:9004/v1"
	cfg.LLM.Model = "test-model"
	cfg.Auth.JWTSecret = "test-secret"

	require.NoError(t, cfg.Validate())

	// use ephemeral ports so the test does not clash with a running server
	cfg.HTTP.Port = freePort(t)
	cfg.GRPC.Port = freePort(t)

	app := server.New(cfg)

	startCtx, startCancel := context.WithTimeout(context.Background(), time.Minute)
	defer startCancel()

	require.NoError(t, app.Start(startCtx), "fx app start failed")

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		_ = app.Stop(ctx)
	})

	// the http and grpc servers must be accepting connections now
	for _, addr := range []string{cfg.HTTP.Address(), cfg.GRPC.Address()} {
		assert.Eventually(
			t,
			func() bool { return reachable(addr) },
			2*time.Second, 100*time.Millisecond,
			"%s must be reachable after start", addr,
		)
	}

	stopCtx, stopCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer stopCancel()

	require.NoError(t, app.Stop(stopCtx), "fx app stop failed")

	// the listeners must be closed after stop
	for _, addr := range []string{cfg.HTTP.Address(), cfg.GRPC.Address()} {
		assert.Never(
			t,
			func() bool { return reachable(addr) },
			500*time.Millisecond, 100*time.Millisecond,
			"%s must not be reachable after stop", addr,
		)
	}
}

func freePort(t *testing.T) int {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	var lc net.ListenConfig

	ln, err := lc.Listen(ctx, "tcp", "localhost:0")
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()

	return ln.Addr().(*net.TCPAddr).Port
}

func reachable(addr string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	var dialer net.Dialer

	conn, err := dialer.DialContext(ctx, "tcp", addr)

	if err != nil {
		return false
	}

	_ = conn.Close()

	return true
}

func serviceHost(t *testing.T, stack compose.ComposeStack, service string) string {
	t.Helper()

	container, err := stack.ServiceContainer(context.Background(), service)
	require.NoError(t, err, "service %q container lookup failed", service)

	host, err := container.Host(context.Background())
	require.NoError(t, err, "service %q host lookup failed", service)

	return host
}

func servicePort(
	t *testing.T,
	stack compose.ComposeStack,
	service string,
	port string,
) int {
	t.Helper()

	return serviceAddress(t, stack, service, port).Port
}

func serviceAddress(
	t *testing.T,
	stack compose.ComposeStack,
	service string,
	port string,
) *net.TCPAddr {
	t.Helper()

	container, err := stack.ServiceContainer(context.Background(), service)
	require.NoError(t, err, "service %q container lookup failed", service)

	mapped, err := container.MappedPort(context.Background(), port)
	require.NoError(t, err, "service %q port %q mapping failed", service, port)

	host, err := container.Host(context.Background())
	require.NoError(t, err, "service %q host lookup failed", service)

	addr, err := net.ResolveTCPAddr("tcp", net.JoinHostPort(host, mapped.Port()))
	require.NoError(t, err, "service %q address resolve failed", service)

	return addr
}

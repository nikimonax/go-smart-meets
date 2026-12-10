package client

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/nikimonax/go-smart-meets/internal/client/config"
	"github.com/nikimonax/go-smart-meets/internal/impl/service"
)

type User interface {
	Register(ctx context.Context, username, password string) error
}

type Client struct {
	cfg  *config.Config
	conn *grpc.ClientConn
}

func (client *Client) User() User {
	return service.NewUserClient(client.conn)
}

func (client *Client) Close() error {
	return client.conn.Close()
}

func New(cfg *config.Config) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	var creds credentials.TransportCredentials

	if cfg.Server.TLS.Enabled {
		creds = credentials.NewTLS(cfg.Server.TLS.Build())
	} else {
		creds = insecure.NewCredentials()
	}

	conn, err := grpc.NewClient(
		cfg.Server.Address,
		grpc.WithTransportCredentials(creds),
	)

	if err != nil {
		return nil, err
	}

	return &Client{cfg: cfg, conn: conn}, nil
}

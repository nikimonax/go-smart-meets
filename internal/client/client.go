package client

import (
	"context"
	"io"
	"os/user"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/client/config"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	"github.com/nikimonax/go-smart-meets/internal/shared/metainfo"

	"github.com/nikimonax/go-smart-meets/internal/impl/service"
	"github.com/nikimonax/go-smart-meets/internal/impl/token"
)

type User interface {
	Register(
		ctx context.Context,
		username, password string,
	) (domain.UserID, error)

	Login(
		ctx context.Context,
		username, password string,
	) (dto.TokenPair, error)

	Logout(
		ctx context.Context,
		refreshToken string,
	) error
}

type Meeting interface {
	UploadAudio(
		ctx context.Context,
		audioContentType string,
		audioContentStream io.Reader,
		checksumSha256 *string,
	) (domain.MeetingID, error)

	Status(
		ctx context.Context,
		id domain.MeetingID,
	) (domain.MeetingStatus, error)

	Retry(
		ctx context.Context,
		id domain.MeetingID,
	) error

	Delete(
		ctx context.Context,
		id domain.MeetingID,
	) error

	List(
		ctx context.Context,
	) ([]*domain.MeetingInfo, error)

	GetAttachment(
		ctx context.Context,
		id domain.MeetingID,
		kind domain.AttachmentKind,
	) (domain.ObjectMetadata, io.ReadCloser, error)

	Find(
		ctx context.Context,
		id domain.MeetingID,
		kind domain.AttachmentKind,
		query string,
	) ([]dto.Match, error)

	Chat(
		ctx context.Context,
		id domain.MeetingID,
		question string,
	) (string, error)
}

type Tokens interface {
	Save(
		username string,
		access string,
		refresh string,
	) error

	Load() (service.Tokens, error)

	Delete() error
}

type Client struct {
	cfg    *config.Config
	conn   *grpc.ClientConn
	tokens Tokens
}

func (client *Client) User() User {
	return service.NewUserClient(client.conn)
}

func (client *Client) Tokens() Tokens {
	return client.tokens
}

func (client *Client) Meeting() Meeting {
	return service.NewMeetingClient(client.conn)
}

func (client *Client) Close() error {
	return client.conn.Close()
}

func New(cfg *config.Config) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	u, err := user.Current()

	if err != nil {
		return nil, err
	}

	tokens := token.NewKeyringStore(
		u.Username,
		metainfo.AppName,
	)

	var transportCreds credentials.TransportCredentials

	if cfg.Server.TLS.Enabled {
		transportCreds = credentials.NewTLS(cfg.Server.TLS.Build())
	} else {
		transportCreds = insecure.NewCredentials()
	}

	rpcCreds := service.NewTokenCredentials(tokens, cfg.Server.TLS.Enabled)

	refresh := func(
		ctx context.Context,
		cc grpc.ClientConnInterface,
		refreshToken string,
	) (dto.TokenPair, error) {
		return service.NewUserClient(cc).Refresh(ctx, refreshToken)
	}

	refreshing := service.NewRefreshInterceptor(
		tokens,
		refresh,
		cfg.Auth.ExpiryMargin,
	)

	conn, err := grpc.NewClient(
		cfg.Server.Address,
		grpc.WithTransportCredentials(transportCreds),
		grpc.WithPerRPCCredentials(rpcCreds),
		grpc.WithChainUnaryInterceptor(refreshing.Unary()),
		grpc.WithChainStreamInterceptor(refreshing.Stream()),
	)

	if err != nil {
		return nil, err
	}

	return &Client{cfg: cfg, conn: conn, tokens: tokens}, nil
}

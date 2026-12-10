package service

import (
	"context"

	"google.golang.org/grpc"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
	"github.com/nikimonax/go-smart-meets/internal/impl/service/generated"
)

type UserService struct {
	generated.UnimplementedUserServiceServer

	register *usecase.RegisterUserUseCase
}

// Register implements [generated.UserServiceServer].
func (service *UserService) Register(
	ctx context.Context,
	req *generated.RegisterRequest,
) (*generated.RegisterResponse, error) {
	res, err := service.register.Execute(ctx, dto.RegisterUser{
		Username: req.GetUsername(),
		Password: req.GetPassword(),
	})

	if err != nil {
		return nil, err
	}

	return generated.RegisterResponse_builder{
		UserId: res.UserID.String(),
	}.Build(), nil
}

func (service *UserService) AttachTo(registrar grpc.ServiceRegistrar) {
	generated.RegisterUserServiceServer(registrar, service)
}

var _ generated.UserServiceServer = (*UserService)(nil)

func NewUserService(
	register *usecase.RegisterUserUseCase,
) *UserService {

	return &UserService{
		register: register,
	}
}

type UserClient struct {
	service generated.UserServiceClient
}

func (client *UserClient) Register(ctx context.Context, username, password string) error {
	req := generated.RegisterRequest_builder{
		Username: username,
		Password: password,
	}.Build()

	_, err := client.service.Register(ctx, req)
	return err
}

func NewUserClient(cc grpc.ClientConnInterface) *UserClient {
	return &UserClient{service: generated.NewUserServiceClient(cc)}
}

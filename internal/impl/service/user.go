package service

import (
	"context"

	"google.golang.org/grpc"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
	userv1 "github.com/nikimonax/go-smart-meets/internal/impl/service/generated/user/v1"
)

type UserService struct {
	userv1.UnimplementedUserServiceServer

	register *usecase.RegisterUserUseCase
}

// Register implements [userv1.UserServiceServer].
func (service *UserService) Register(
	ctx context.Context,
	req *userv1.RegisterRequest,
) (*userv1.RegisterResponse, error) {
	res, err := service.register.Execute(ctx, dto.RegisterUser{
		Username: req.GetUsername(),
		Password: req.GetPassword(),
	})

	if err != nil {
		return nil, err
	}

	return userv1.RegisterResponse_builder{
		UserId: res.UserID.String(),
	}.Build(), nil
}

func (service *UserService) AttachTo(registrar grpc.ServiceRegistrar) {
	userv1.RegisterUserServiceServer(registrar, service)
}

var _ userv1.UserServiceServer = (*UserService)(nil)

func NewUserService(
	register *usecase.RegisterUserUseCase,
) *UserService {

	return &UserService{
		register: register,
	}
}

type UserClient struct {
	service userv1.UserServiceClient
}

func (client *UserClient) Register(ctx context.Context, username, password string) error {
	req := userv1.RegisterRequest_builder{
		Username: username,
		Password: password,
	}.Build()

	_, err := client.service.Register(ctx, req)
	return err
}

func NewUserClient(cc grpc.ClientConnInterface) *UserClient {
	return &UserClient{service: userv1.NewUserServiceClient(cc)}
}

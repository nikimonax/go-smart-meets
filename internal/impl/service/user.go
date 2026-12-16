package service

import (
	"context"
	"uuid"

	"google.golang.org/grpc"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	userv1 "github.com/nikimonax/go-smart-meets/internal/impl/service/generated/user/v1"
)

type UserService struct {
	userv1.UnimplementedUserServiceServer

	register *usecase.RegisterUserUseCase
	login    *usecase.LoginUserUseCase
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

// Login implements [userv1.UserServiceServer].
func (service *UserService) Login(
	ctx context.Context,
	req *userv1.LoginRequest,
) (*userv1.LoginResponse, error) {
	res, err := service.login.Execute(ctx, dto.LoginUser{
		Username: req.GetUsername(),
		Password: req.GetPassword(),
	})

	if err != nil {
		return nil, err
	}

	return userv1.LoginResponse_builder{
		AccessToken:  res.AccessToken,
		RefreshToken: res.RefreshToken,
	}.Build(), nil
}

func (service *UserService) AttachTo(registrar grpc.ServiceRegistrar) {
	userv1.RegisterUserServiceServer(registrar, service)
}

var _ userv1.UserServiceServer = (*UserService)(nil)

func NewUserService(
	register *usecase.RegisterUserUseCase,
	login *usecase.LoginUserUseCase,
) *UserService {

	return &UserService{
		register: register,
		login:    login,
	}
}

type UserClient struct {
	service userv1.UserServiceClient
}

func (client *UserClient) Register(
	ctx context.Context,
	username, password string,
) (domain.UserID, error) {
	req := userv1.RegisterRequest_builder{
		Username: username,
		Password: password,
	}.Build()

	resp, err := client.service.Register(ctx, req)

	if err != nil {
		return uuid.Nil(), err
	}

	return uuid.Parse(resp.GetUserId())
}

func (client *UserClient) Login(
	ctx context.Context,
	username, password string,
) (dto.TokenPair, error) {
	req := userv1.LoginRequest_builder{
		Username: username,
		Password: password,
	}.Build()

	resp, err := client.service.Login(ctx, req)

	if err != nil {
		return dto.TokenPair{}, err
	}

	return dto.TokenPair{
		AccessToken:  resp.GetAccessToken(),
		RefreshToken: resp.GetRefreshToken(),
	}, nil
}

func NewUserClient(cc grpc.ClientConnInterface) *UserClient {
	return &UserClient{service: userv1.NewUserServiceClient(cc)}
}

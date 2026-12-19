package service

import (
	"context"
	"errors"
	"uuid"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/usecase"
	"github.com/nikimonax/go-smart-meets/internal/domain"
	userv1 "github.com/nikimonax/go-smart-meets/internal/impl/service/generated/user/v1"
)

type UserService struct {
	userv1.UnimplementedUserServiceServer

	register *usecase.RegisterUserUseCase
	login    *usecase.LoginUserUseCase
	refresh  *usecase.RefreshUserUseCase
	logout   *usecase.LogoutUserUseCase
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

// Refresh implements [userv1.UserServiceServer].
func (service *UserService) Refresh(
	ctx context.Context,
	req *userv1.RefreshRequest,
) (*userv1.RefreshResponse, error) {
	res, err := service.refresh.Execute(ctx, req.GetRefreshToken())

	if err != nil {
		if errors.Is(err, usecase.ErrInvalidRefreshToken) {
			return nil, status.Error(codes.Unauthenticated, "invalid refresh token")
		}

		return nil, err
	}

	return userv1.RefreshResponse_builder{
		AccessToken:  res.AccessToken,
		RefreshToken: res.RefreshToken,
	}.Build(), nil
}

// Logout implements [userv1.UserServiceServer].
func (service *UserService) Logout(
	ctx context.Context,
	req *userv1.LogoutRequest,
) (*userv1.LogoutResponse, error) {
	if err := service.logout.Execute(ctx, req.GetRefreshToken()); err != nil {
		if errors.Is(err, usecase.ErrInvalidRefreshToken) {
			return nil, status.Error(codes.InvalidArgument, "missing refresh token")
		}

		return nil, err
	}

	return userv1.LogoutResponse_builder{}.Build(), nil
}

func (service *UserService) AttachTo(registrar grpc.ServiceRegistrar) {
	userv1.RegisterUserServiceServer(registrar, service)
}

var _ userv1.UserServiceServer = (*UserService)(nil)

func NewUserService(
	register *usecase.RegisterUserUseCase,
	login *usecase.LoginUserUseCase,
	refresh *usecase.RefreshUserUseCase,
	logout *usecase.LogoutUserUseCase,
) *UserService {

	return &UserService{
		register: register,
		login:    login,
		refresh:  refresh,
		logout:   logout,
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

func (client *UserClient) Refresh(
	ctx context.Context,
	refreshToken string,
) (dto.TokenPair, error) {
	req := userv1.RefreshRequest_builder{
		RefreshToken: refreshToken,
	}.Build()

	resp, err := client.service.Refresh(ctx, req)

	if err != nil {
		return dto.TokenPair{}, err
	}

	return dto.TokenPair{
		AccessToken:  resp.GetAccessToken(),
		RefreshToken: resp.GetRefreshToken(),
	}, nil
}

func (client *UserClient) Logout(
	ctx context.Context,
	refreshToken string,
) error {
	req := userv1.LogoutRequest_builder{
		RefreshToken: refreshToken,
	}.Build()

	_, err := client.service.Logout(ctx, req)

	return err
}

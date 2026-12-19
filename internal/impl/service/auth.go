package service

import (
	"context"
	"errors"

	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors"
	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/auth"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	userv1 "github.com/nikimonax/go-smart-meets/internal/impl/service/generated/user/v1"
)

var publicMethods = map[string]struct{}{
	userv1.UserService_Register_FullMethodName: {},
	userv1.UserService_Login_FullMethodName:    {},
	userv1.UserService_Refresh_FullMethodName:  {},
	userv1.UserService_Logout_FullMethodName:   {},
}

func MatchNotPublic(_ context.Context, callMeta interceptors.CallMeta) bool {
	_, public := publicMethods[callMeta.FullMethod()]

	return !public
}

func AuthInterceptor(issuer interfaces.TokenIssuer) auth.AuthFunc {
	return func(ctx context.Context) (context.Context, error) {
		token, err := auth.AuthFromMD(ctx, "bearer")

		if err != nil {
			return nil, err
		}

		userID, err := issuer.VerifyAccessToken(ctx, token)

		if err != nil {
			if errors.Is(err, interfaces.ErrExpiredToken) {
				return nil, status.Error(codes.Unauthenticated, "access token expired")
			}

			return nil, status.Error(codes.Unauthenticated, "invalid access token")
		}

		return WithUserID(ctx, userID), nil
	}
}

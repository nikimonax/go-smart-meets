package dto

import "github.com/nikimonax/go-smart-meets/internal/domain"

type RegisterUser struct {
	Username string
	Password string
}

type RegisterUserResult struct {
	UserID domain.UserID
}

type LoginUser struct {
	Username string
	Password string
}

type TokenPair struct {
	AccessToken  string
	RefreshToken string
}

type LoginUserResult struct {
	AccessToken  string
	RefreshToken string
}

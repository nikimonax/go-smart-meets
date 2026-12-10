package dto

import "github.com/nikimonax/go-smart-meets/internal/domain"

type RegisterUser struct {
	Username string
	Password string
}

type RegisterUserResult struct {
	UserID domain.UserID
}

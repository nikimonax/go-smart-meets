package security

import (
	"github.com/alexedwards/argon2id"
	passwordvalidator "github.com/wagslane/go-password-validator"

	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
)

type PasswordHashing interface {
	CalculateHash(password string) (string, error)
	Verify(password string, passwordHash string) (bool, error)
}

type Argon2dPasswordHashing struct {
	params *argon2id.Params
}

// CalculateHash implements [PasswordHashing].
func (hashing *Argon2dPasswordHashing) CalculateHash(password string) (string, error) {
	return argon2id.CreateHash(password, hashing.params)
}

// Verify implements [PasswordHashing].
func (*Argon2dPasswordHashing) Verify(password string, passwordHash string) (bool, error) {
	return argon2id.ComparePasswordAndHash(password, passwordHash)
}

var _ PasswordHashing = (*Argon2dPasswordHashing)(nil)

func NewArgon2dPasswordHashing(params *argon2id.Params) *Argon2dPasswordHashing {
	if params == nil {
		params = argon2id.DefaultParams
	}

	return &Argon2dPasswordHashing{params: params}
}

type PasswordValidation interface {
	CheckStrength(password string) error
}

type WagslanePasswordValidationParams struct {
	minEntropy float64
}

type WagslanePasswordValidation struct {
	params *WagslanePasswordValidationParams
}

// CheckStrength implements [PasswordValidation].
func (validator *WagslanePasswordValidation) CheckStrength(password string) error {
	return passwordvalidator.Validate(password, validator.params.minEntropy)
}

func NewWagslanePasswordValidation(
	params *WagslanePasswordValidationParams,
) *WagslanePasswordValidation {
	if params == nil {
		params = &WagslanePasswordValidationParams{minEntropy: 60}
	}

	return &WagslanePasswordValidation{params: params}
}

type PasswordSecurityImpl struct {
	PasswordHashing
	PasswordValidation
}

var _ interfaces.PasswordSecurity = (*PasswordSecurityImpl)(nil)

func NewPasswordSecurity(
	hashing PasswordHashing,
	validation PasswordValidation,
) *PasswordSecurityImpl {
	return &PasswordSecurityImpl{
		PasswordHashing:    hashing,
		PasswordValidation: validation,
	}
}

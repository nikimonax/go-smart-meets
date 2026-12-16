package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type JWTTokenIssuer struct {
	secret          []byte
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
}

func NewJWTTokenIssuer(
	secret string,
	accessTokenTTL time.Duration,
	refreshTokenTTL time.Duration,
) *JWTTokenIssuer {
	return &JWTTokenIssuer{
		secret:          []byte(secret),
		accessTokenTTL:  accessTokenTTL,
		refreshTokenTTL: refreshTokenTTL,
	}
}

// Issue implements [interfaces.TokenIssuer].
func (issuer *JWTTokenIssuer) Issue(
	ctx context.Context,
	userID domain.UserID,
) (dto.TokenPair, error) {
	now := time.Now()

	access, err := jwt.NewWithClaims(
		jwt.SigningMethodHS256,
		jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(issuer.accessTokenTTL)),
		},
	).SignedString(issuer.secret)

	if err != nil {
		return dto.TokenPair{}, err
	}

	refresh, err := issuer.newOpaqueToken()

	if err != nil {
		return dto.TokenPair{}, err
	}

	return dto.TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
	}, nil
}

// VerifyAccessToken implements [interfaces.TokenIssuer].
func (issuer *JWTTokenIssuer) VerifyAccessToken(
	ctx context.Context,
	token string,
) (domain.UserID, error) {
	claims := &jwt.RegisteredClaims{}

	parsed, err := jwt.ParseWithClaims(
		token,
		claims,
		func(token *jwt.Token) (any, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
			}

			return issuer.secret, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)

	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return domain.UserID{}, ErrExpiredToken
		}

		return domain.UserID{}, ErrInvalidToken
	}

	if !parsed.Valid {
		return domain.UserID{}, ErrInvalidToken
	}

	id, err := uuid.Parse(claims.Subject)

	if err != nil {
		return domain.UserID{}, ErrInvalidToken
	}

	return id, nil
}

// RefreshTokenTTL implements [interfaces.TokenIssuer].
func (issuer *JWTTokenIssuer) RefreshTokenTTL() time.Duration {
	return issuer.refreshTokenTTL
}

func (issuer *JWTTokenIssuer) newOpaqueToken() (string, error) {
	bytes := make([]byte, 32)

	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate refresh token: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

var _ interfaces.TokenIssuer = (*JWTTokenIssuer)(nil)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("expired token")
)

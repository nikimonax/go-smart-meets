package client

import (
	"encoding/json"
	"errors"

	"github.com/zalando/go-keyring"
)

const keyringService = "go-smart-meets"

// Tokens as issued by the server on login.
type Tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

// ErrNotLoggedIn is returned when no tokens are stored for the user.
var ErrNotLoggedIn = errors.New("not logged in")

// SaveTokens stores tokens in the OS keyring for the user.
func SaveTokens(username string, tokens Tokens) error {
	data, err := json.Marshal(tokens)

	if err != nil {
		return err
	}

	return keyring.Set(keyringService, username, string(data))
}

// LoadTokens returns tokens stored in the OS keyring for the user.
func LoadTokens(username string) (Tokens, error) {
	data, err := keyring.Get(keyringService, username)

	if errors.Is(err, keyring.ErrNotFound) {
		return Tokens{}, ErrNotLoggedIn
	}

	if err != nil {
		return Tokens{}, err
	}

	var tokens Tokens

	if err := json.Unmarshal([]byte(data), &tokens); err != nil {
		return Tokens{}, err
	}

	return tokens, nil
}

// DeleteTokens removes stored tokens for the user.
func DeleteTokens(username string) error {
	err := keyring.Delete(keyringService, username)

	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}

	return err
}

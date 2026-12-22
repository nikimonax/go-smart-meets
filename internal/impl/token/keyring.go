package token

import (
	"encoding/json/v2"
	"errors"

	"github.com/zalando/go-keyring"

	"github.com/nikimonax/go-smart-meets/internal/impl/service"
)

type KeyringStore struct {
	user    string
	service string
}

func NewKeyringStore(user, service string) *KeyringStore {
	return &KeyringStore{
		user:    user,
		service: service,
	}
}

func (store *KeyringStore) Save(username, access, refresh string) error {
	tokens := service.Tokens{
		Username:     username,
		AccessToken:  access,
		RefreshToken: refresh,
	}

	data, err := json.Marshal(tokens)

	if err != nil {
		return err
	}

	return keyring.Set(store.service, store.user, string(data))
}

func (store *KeyringStore) Load() (service.Tokens, error) {
	data, err := keyring.Get(store.service, store.user)

	if errors.Is(err, keyring.ErrNotFound) {
		return service.Tokens{}, service.ErrNotLoggedIn
	}

	if err != nil {
		return service.Tokens{}, err
	}

	var tokens service.Tokens

	if err := json.Unmarshal([]byte(data), &tokens); err != nil {
		return service.Tokens{}, err
	}

	return tokens, nil
}

func (store *KeyringStore) Delete() error {
	err := keyring.Delete(store.service, store.user)

	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}

	return err
}

var _ service.TokenStore = (*KeyringStore)(nil)

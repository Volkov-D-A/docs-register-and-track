package services

import (
	"errors"

	"github.com/zalando/go-keyring"
)

// CredentialService stores one credential per server and login in the OS vault.
type CredentialService struct {
	service string
}

func NewCredentialService(serverURL string) *CredentialService {
	return &CredentialService{service: "Docflow:" + serverURL}
}

func (s *CredentialService) Read(login string) (string, error) {
	password, err := keyring.Get(s.service, login)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return password, err
}

func (s *CredentialService) Save(login, password string) error {
	return keyring.Set(s.service, login, password)
}

func (s *CredentialService) Forget(login string) error {
	err := keyring.Delete(s.service, login)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

package services

import (
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
	"testing"
)

func TestCredentialServiceScopesAndForgetsPasswords(t *testing.T) {
	keyring.MockInit()
	first := NewCredentialService("https://one")
	second := NewCredentialService("https://two")
	require.NoError(t, first.Save("ivan", "secret"))
	for _, lookup := range []struct {
		s           *CredentialService
		login, want string
	}{
		{first, "ivan", "secret"}, {second, "ivan", ""}, {first, "anna", ""},
	} {
		got, err := lookup.s.Read(lookup.login)
		require.NoError(t, err)
		require.Equal(t, lookup.want, got)
	}
	require.NoError(t, first.Forget("ivan"))
	got, err := first.Read("ivan")
	require.NoError(t, err)
	require.Empty(t, got)
}
